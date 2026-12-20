package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// internal/fixmain's logs_test.go holds the rules against bash's recorded runs; these hold what the two
// entries hand them, and what each prints, logs and exits.

// The gh calls the two entries make for run 99 of o/r, joined with spaces.
const (
	fixNotesTestStatus  = "run view 99 --repo o/r --json status --jq .status"
	fixNotesTestLog     = "run view 99 --repo o/r --log-failed"
	fixNotesTestAttempt = "run view 99 --repo o/r --attempt 1 --log-failed"
)

// fixNotesTestFail is a failed job's log with one FAIL line among others, as gh prints it.
const fixNotesTestFail = "test\tRun tests\t2026-12-01T10:00:00.1Z ok   a\ntest\tRun tests\t2026-12-01T10:00:01.1Z FAIL tests/x_test.sh\n"

// fixNotesTestHost is gh: each answer by its args joined with spaces, and exit 1 for any other call. A call
// whose context has ended is cut short, as gh.Host's is. onRun, when set, runs at the start of each call.
type fixNotesTestHost struct {
	answers map[string]iface.GhResult
	onRun   func()
	calls   []string
}

func (h *fixNotesTestHost) Run(ctx context.Context, args ...string) iface.GhResult {
	key := strings.Join(args, " ")
	h.calls = append(h.calls, key)
	if h.onRun != nil {
		h.onRun()
	}
	if ctx.Err() != nil {
		return iface.GhResult{Exit: -1, CutShort: true}
	}
	if r, ok := h.answers[key]; ok {
		return r
	}
	return iface.GhResult{Exit: 1}
}

// fixNotesTestRun runs one of the two entries in a project of its own, with the settings' names unset
// unless env gives them, and gives its exit, stdout, stderr and events.tsv.
func fixNotesTestRun(t *testing.T, run func(*call, context.Context, iface.CodeHost) int, stop context.Context,
	host iface.CodeHost, env map[string]string, args ...string) (code int, out, errs, events string) {
	t.Helper()
	for _, name := range []string{"SWARM_MERGE_POLL", "SWARM_FIX_MAIN_LOG_SECONDS"} {
		t.Setenv(name, env[name])
	}
	var o, e bytes.Buffer
	dir := t.TempDir()
	c := &call{args: args, stdout: &o, stderr: &e, store: store.Files{}, frame: frame{project: dir, home: dir}}
	code = run(c, stop, host)
	data, err := os.ReadFile(filepath.Join(dir, ".swarm", "events.tsv"))
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return code, o.String(), e.String(), string(data)
}

// If _main-notes took its arguments in another order, logged the flake under anything but its target, or
// read the log of any attempt but the one that failed, this goes red.
func TestFixNotesMainPrintsAndLogs(t *testing.T) {
	h := &fixNotesTestHost{answers: map[string]iface.GhResult{fixNotesTestAttempt: {Stdout: []byte(fixNotesTestFail)}}}
	code, out, errs, events := fixNotesTestRun(t, fixNotesMain, context.Background(), h, nil,
		"o/r", "my-story", "ok\nwarning: lint was not waited on\nflaky 99 1 test (linux)")
	want := "warning: lint was not waited on\nflaky: test (linux) (FAIL tests/x_test.sh), green on rerun\n"
	if code != 0 || out != want || errs != "" {
		t.Errorf("exit %d, stdout %q, stderr %q; want exit 0, stdout %q", code, out, errs, want)
	}
	row := strings.Split(strings.TrimSuffix(events, "\n"), "\t")
	if len(row) != 5 || row[1] != "flake" || row[2] != "my-story" ||
		row[4] != "test (linux) https://github.com/o/r/actions/runs/99: FAIL tests/x_test.sh" {
		t.Errorf("events.tsv has %q; want one flake line for my-story with the run's URL and its FAIL line", events)
	}
	if got := strings.Join(h.calls, "\n"); got != fixNotesTestAttempt {
		t.Errorf("gh ran %q; want the failed attempt's log alone", got)
	}
}

// A plain ok prints, logs and reads nothing. A log wait that is no whole number exits 1, which stops the
// merge as bash's arithmetic error did, and a wrong number of arguments 2: each says so and reads nothing.
func TestFixNotesMainExits(t *testing.T) {
	cases := []struct {
		name, wait, errs string
		args             []string
		code             int
	}{
		{name: "a plain ok", args: []string{"o/r", "s", "ok"}},
		{name: "a bad wait", wait: "1.5", args: []string{"o/r", "s", "flaky 99 1 test"}, code: 1,
			errs: "swarm: _main-notes: the fix-main log wait \"1.5\" is not a whole number of seconds\n"},
		{name: "two arguments", args: []string{"o/r", "ok"}, code: 2,
			errs: "swarm: _main-notes takes <owner/repo> <target> <ok>, and was given 2 argument(s)\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := &fixNotesTestHost{}
			code, out, errs, events := fixNotesTestRun(t, fixNotesMain, context.Background(), h,
				map[string]string{"SWARM_FIX_MAIN_LOG_SECONDS": tc.wait}, tc.args...)
			if code != tc.code || out != "" || errs != tc.errs || events != "" || len(h.calls) != 0 {
				t.Errorf("exit %d, stdout %q, stderr %q, events %q, gh %q; want exit %d, stderr %q and nothing else",
					code, out, errs, events, h.calls, tc.code, tc.errs)
			}
		})
	}
}

// A signal that cuts the log read is no sign that the attempt had no FAIL line: if the entry still printed
// the flaky: line or logged the flake once its stop had ended, this goes red.
func TestFixNotesMainStops(t *testing.T) {
	stop, cancel := context.WithCancel(context.Background())
	h := &fixNotesTestHost{answers: map[string]iface.GhResult{fixNotesTestAttempt: {Exit: -1, CutShort: true}}, onRun: cancel}
	_, out, _, events := fixNotesTestRun(t, fixNotesMain, stop, h, nil, "o/r", "s", "warning: w\nflaky 99 1 test\nwarning: late")
	if out != "warning: w\n" || events != "" || len(h.calls) != 1 {
		t.Errorf("stdout %q, events %q, gh %q; want the warning before the signal alone, and one gh call", out, events, h.calls)
	}
}

// fixNotesTestHang is a gh that answers only once its context ends, cut short.
type fixNotesTestHang struct{}

func (fixNotesTestHang) Run(ctx context.Context, _ ...string) iface.GhResult {
	<-ctx.Done()
	return iface.GhResult{Exit: -1, CutShort: true}
}

// fixNotesTestLeft is the seconds a read has left, and a poll sleeps, when only the stop can end it early;
// fixNotesTestLimit is how soon after the stop the entry must be done, well under that.
const (
	fixNotesTestLeft  = "30"
	fixNotesTestLimit = 15 * time.Second
)

// gh runs in a group of its own, so only the stop can end a read, or the sleep between two, early: if
// either ran on to its own end, this goes red.
func TestFixNotesRunStopEndsReadsAndSleeps(t *testing.T) {
	sleeping := &fixNotesTestHost{answers: map[string]iface.GhResult{fixNotesTestStatus: {Stdout: []byte("in_progress\n")}}}
	for name, host := range map[string]iface.CodeHost{"a read": fixNotesTestHang{}, "a sleep": sleeping} {
		t.Run(name, func(t *testing.T) {
			stop, cancel := context.WithCancel(context.Background())
			time.AfterFunc(50*time.Millisecond, cancel)
			start := time.Now()
			fixNotesTestRun(t, fixNotesRun, stop, host, map[string]string{"SWARM_MERGE_POLL": fixNotesTestLeft}, "o/r", "99", fixNotesTestLeft)
			if took := time.Since(start); took > fixNotesTestLimit {
				t.Errorf("the entry ran %v, want it done within %v of its stop", took, fixNotesTestLimit)
			}
		})
	}
}

// run_fail_lines' caller tells its 0, 1 and 2 apart, and reads the lines from stdout: an exit turned round,
// an <end> already past that still started gh, an attempt not passed on, or a poll not read from its
// setting turns a row red.
func TestFixNotesRunExits(t *testing.T) {
	done := iface.GhResult{Stdout: []byte("completed\n")}
	log := iface.GhResult{Stdout: []byte(fixNotesTestFail)}
	both := map[string]iface.GhResult{fixNotesTestStatus: done, fixNotesTestLog: log}
	running := map[string]iface.GhResult{fixNotesTestStatus: {Stdout: []byte("in_progress\n")}}
	cases := []struct {
		name, poll string
		answers    map[string]iface.GhResult
		args       []string
		code       int
		out, errs  string
		calls      string
	}{
		{name: "a finished run", answers: both, args: []string{"o/r", "99", "60"}, out: "FAIL tests/x_test.sh\n",
			calls: fixNotesTestStatus + "\n" + fixNotesTestLog},
		{name: "an attempt", answers: map[string]iface.GhResult{fixNotesTestAttempt: log}, args: []string{"o/r", "99", "60", "1"},
			out: "FAIL tests/x_test.sh\n", calls: fixNotesTestAttempt},
		{name: "gh fails", args: []string{"o/r", "99", "60"}, code: 1, calls: fixNotesTestStatus},
		{name: "gh cut short", answers: map[string]iface.GhResult{fixNotesTestStatus: {Exit: -1, CutShort: true}},
			args: []string{"o/r", "99", "60"}, code: 2, calls: fixNotesTestStatus},
		{name: "no time left", answers: both, args: []string{"o/r", "99", "0"}, code: 2},
		{name: "past the end", answers: both, args: []string{"o/r", "99", "-5"}, code: 2},
		{name: "a bad poll", poll: "soon", answers: running, args: []string{"o/r", "99", "60"}, code: 2,
			errs: "swarm: _run-fail-lines: the merge poll \"soon\" is not a number of seconds\n", calls: fixNotesTestStatus},
		{name: "a bad end", answers: both, args: []string{"o/r", "99", "soon"}, code: 2,
			errs: "swarm: _run-fail-lines: <end> is no number of seconds: \"soon\"\n"},
		{name: "two arguments", answers: both, args: []string{"o/r", "99"}, code: 2,
			errs: "swarm: _run-fail-lines takes <owner/repo> <run id> <end> [attempt], and was given 2 argument(s)\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := &fixNotesTestHost{answers: tc.answers}
			code, out, errs, _ := fixNotesTestRun(t, fixNotesRun, context.Background(), h, map[string]string{"SWARM_MERGE_POLL": tc.poll}, tc.args...)
			if code != tc.code || out != tc.out || errs != tc.errs {
				t.Errorf("exit %d, stdout %q, stderr %q; want %d, %q, %q", code, out, errs, tc.code, tc.out, tc.errs)
			}
			if got := strings.Join(h.calls, "\n"); got != tc.calls {
				t.Errorf("gh ran %q; want %q", got, tc.calls)
			}
		})
	}
}
