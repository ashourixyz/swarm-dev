package fixmain

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// logsTestFile holds what bash's functions gave for each case below.
const logsTestFile = "testdata/logs/recorded.json"

// logsTestFrom, when set, names the root of a tree whose bin/lib/merge.sh still has run_fail_lines,
// main_notes, red_names_only, ci_data and main_key: TestLogsRecord then runs them over each case and
// writes logsTestFile. The recorded rows came from bash 3.2 on macOS, under LC_ALL=en_US.UTF-8.
var logsTestFrom = flag.String("fixmain-logs-record", "", "record "+logsTestFile+" from this repo root's bin/lib/merge.sh")

const (
	logsTestRepo   = "Own/Repo"
	logsTestTarget = "my-story"
	logsTestHang   = -1 // an answer's exit for a gh that never ends
	logsTestESC    = "\x1b"
	logsTestDone   = "completed\n"
	logsTestStamp  = "2026-12-19T10:11:12.1234567Z "
	logsTestJob    = "test\tRun make test\t"
)

// logsTestAnswer is one gh call's answer.
type logsTestAnswer struct {
	out  string
	exit int
}

// logsTestCase is one call: fn is the bash function, args its arguments (its stdin for ci_data), gh
// the answers in call order, and wait and poll the seconds of the deadline and between reads.
type logsTestCase struct {
	name       string
	fn         string
	args       []string
	gh         []logsTestAnswer
	wait, poll int
}

// logsTestLine is one line of gh's --log-failed output, stamped.
func logsTestLine(text string) string { return logsTestJob + logsTestStamp + text + "\n" }

func logsTestOut(out string) logsTestAnswer { return logsTestAnswer{out: out} }

// logsTestMany is n FAIL lines, numbered from 1.
func logsTestMany(n int) string {
	var b strings.Builder
	for i := range n {
		b.WriteString(logsTestLine(fmt.Sprintf("FAIL: %d", i+1)))
	}
	return b.String()
}

var logsTestCases = []logsTestCase{
	{name: "in progress, then completed", fn: "run_fail_lines", args: []string{"77"}, wait: 60,
		gh: []logsTestAnswer{logsTestOut("queued\n"), logsTestOut("in_progress\n"), logsTestOut(logsTestDone),
			logsTestOut(logsTestLine("ok: a") + logsTestLine("FAIL: b"))}},
	{name: "no FAIL line", fn: "run_fail_lines", args: []string{"77"}, wait: 60,
		gh: []logsTestAnswer{logsTestOut(logsTestDone), logsTestOut(logsTestLine("ok: a"))}},
	{name: "gh fails on the status", fn: "run_fail_lines", args: []string{"77"}, wait: 60,
		gh: []logsTestAnswer{{out: logsTestDone, exit: 1}}},
	{name: "gh fails on the log", fn: "run_fail_lines", args: []string{"77"}, wait: 60,
		gh: []logsTestAnswer{logsTestOut(logsTestDone), {out: logsTestLine("FAIL: a"), exit: 1}}},
	{name: "still in progress at the deadline", fn: "run_fail_lines", args: []string{"77"}, wait: 2, poll: 4,
		gh: []logsTestAnswer{logsTestOut("in_progress\n")}},
	{name: "the status read hangs", fn: "run_fail_lines", args: []string{"77"}, wait: 2,
		gh: []logsTestAnswer{{exit: logsTestHang}}},
	{name: "the log read hangs", fn: "run_fail_lines", args: []string{"77", "1"}, wait: 2,
		gh: []logsTestAnswer{{exit: logsTestHang}}},
	{name: "no time left", fn: "run_fail_lines", args: []string{"77", "1"}, wait: 0},
	{name: "an earlier attempt is read at once", fn: "run_fail_lines", args: []string{"77", "2"}, wait: 60,
		gh: []logsTestAnswer{logsTestOut(logsTestLine("FAIL: a"))}},
	{name: "colour and timestamps off", fn: "run_fail_lines", args: []string{"77", "1"}, wait: 60,
		gh: []logsTestAnswer{logsTestOut(
			logsTestLine(logsTestESC+"[1;31mFAIL"+logsTestESC+"[0m: red"+logsTestESC+"[K") +
				logsTestJob + logsTestESC + "[31m" + logsTestStamp + "FAIL: colour before the stamp\n" +
				logsTestLine("FAIL at "+logsTestStamp+"kept"))}},
	{name: "the text is the third tab field on", fn: "run_fail_lines", args: []string{"77", "1"}, wait: 60,
		gh: []logsTestAnswer{logsTestOut("FAIL job\tstep\tok\n" + logsTestLine("FAIL:\ta\tb") + "FAIL: no tab\n" + "one\tFAIL tab\n\n")}},
	{name: "FAIL as a word only", fn: "run_fail_lines", args: []string{"77", "1"}, wait: 60,
		gh: []logsTestAnswer{logsTestOut(logsTestLine("FAILED a") + logsTestLine("xFAIL b") + logsTestLine("FAIL_c") +
			logsTestLine("FAIL2 d") + logsTestLine("fail e") + logsTestLine("éFAIL f") + logsTestLine("xFAIL then FAIL g") +
			logsTestLine("--- FAIL: h") + logsTestLine("[FAIL]") + logsTestLine("ends in FAIL"))}},
	{name: "a warning and a flaky line", fn: "main_notes", wait: 60,
		args: []string{"ok\nwarning: li\x07nt (failure) https://ci.example/1 is red on main\nflaky 555 1 te\tst; CI (linux)"},
		gh:   []logsTestAnswer{logsTestOut(logsTestLine("FAIL: a\x08") + logsTestLine("ok") + logsTestLine("FAIL: b"))}},
	{name: "a flaky line whose log cannot be read", fn: "main_notes", wait: 60, args: []string{"ok\nflaky 555 1 test\nflaky 556 2 lint"},
		gh: []logsTestAnswer{{exit: 1}, logsTestOut(logsTestLine("ok"))}},
	{name: "one deadline for every flaky line", fn: "main_notes", wait: 2, args: []string{"ok\nflaky 555 1 test\nflaky 556 2 lint"},
		gh: []logsTestAnswer{{exit: logsTestHang}}},
	{name: "a flaky line's first 20 FAIL lines", fn: "main_notes", wait: 60, args: []string{"ok\nflaky  555  1  test "},
		gh: []logsTestAnswer{logsTestOut(logsTestMany(21))}},
	{name: "a long warning and a long FAIL line", fn: "main_notes", wait: 60,
		args: []string{"ok\nwarning: " + strings.Repeat("w", 400) + "\nflaky 555 1 test"},
		gh:   []logsTestAnswer{logsTestOut(logsTestLine("FAIL: " + strings.Repeat("f", 400)))}},
	{name: "an ok with no note", fn: "main_notes", wait: 60, args: []string{"ok"}},
	{name: "control characters off", fn: "ci_data", args: []string{"a\x01\tb\x1b[31mc\rd\x7fe\nf\x0bg\n\n"}},
	{name: "a long line", fn: "ci_data", args: []string{strings.Repeat("x", 301) + "\n" + strings.Repeat("\x01y", 300) + "\nz"}},
	{name: "a long line of two-byte letters", fn: "ci_data", args: []string{strings.Repeat("é", 301)}},
	{name: "each URL off, a name's own (linux) kept", fn: "red_names_only",
		args: []string{"test (linux) (failure) https://github.com/o/r/actions/runs/1; lint (timed_out) ; ci (error) None  "}},
	{name: "no conclusion word", fn: "red_names_only", args: []string{"test (linux) https://x.example/1; b (failed) u\t\v"}},
	{name: "a mixed-case repo", fn: "main_key", args: []string{"Release/V1"}},
}

// logsTestRecorded is what one case gave: its stdout, its exit, each gh call's arguments, and each
// event's command, target and outcome, tab-separated.
type logsTestRecorded struct {
	Name   string   `json:"name"`
	Out    string   `json:"out"`
	Exit   int      `json:"exit"`
	Calls  []string `json:"calls"`
	Events []string `json:"events"`
}

// logsTestDriver runs one case's function, cut from merge.sh, with gh the stub and record_event a
// line in events. main_notes gets its target in MERGE_TARGET, as merge_pr sets it.
const logsTestDriver = `set -euo pipefail
root="$1"; export FX="$2"; fn="$3"; shift 3
src="${root}/bin/lib/merge.sh"
eval "$(grep -E '^(FIX_MAIN_LINES|FIX_MAIN_LINE_CHARS|CI_CONCLUSIONS|FIX_MAIN_LOG_SECONDS|MERGE_POLL)=|^(red_names_only|ci_data|main_key)\(\) ' "${src}")"
eval "$(sed -n -e '/^run_fail_lines() {/,/^}/p' -e '/^main_notes() {/,/^}/p' -e '/^within() {/,/^}/p' "${src}")"
record_event() { printf '%s\t%s\t%s\n' "$@" >> "${FX}/events"; }
MERGE_TARGET=` + logsTestTarget + `
case "${fn}" in
  run_fail_lines) rc=0; run_fail_lines "` + logsTestRepo + `" "$1" "$((SECONDS + SWARM_FIX_MAIN_LOG_SECONDS))" "${2:-}" || rc=$?; exit "${rc}" ;;
  main_notes) main_notes "` + logsTestRepo + `" "$1" ;;
  ci_data) ci_data <<< "$1" ;;
  main_key) main_key "` + logsTestRepo + `" "$1" ;;
  *) "${fn}" "$1" ;;
esac
`

// logsTestGh is the stub gh: it logs its arguments and gives the answer its call's number names.
const logsTestGh = `#!/usr/bin/env bash
echo "$*" >> "${FX}/calls"
n="$(wc -l < "${FX}/calls" | tr -d ' ')"
rc="$(cat "${FX}/${n}.exit" 2>/dev/null)" || exit 99
[[ "${rc}" != ` + "-1" + ` ]] || exec sleep 30
cat "${FX}/${n}.out"
exit "${rc}"
`

func logsTestWrite(t *testing.T, path, text string, mode os.FileMode) {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), mode); err != nil {
		t.Fatal(err)
	}
}

// logsTestLines is the file's lines, none when there is no file.
func logsTestLines(path string) []string {
	b, _ := os.ReadFile(path)
	if len(b) == 0 {
		return nil
	}
	return strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
}

func logsTestBash(t *testing.T, root string, c logsTestCase) logsTestRecorded {
	t.Helper()
	fx := t.TempDir()
	logsTestWrite(t, filepath.Join(fx, "gh"), logsTestGh, 0o755)
	for i, a := range c.gh {
		logsTestWrite(t, filepath.Join(fx, fmt.Sprintf("%d.out", i+1)), a.out, 0o644)
		logsTestWrite(t, filepath.Join(fx, fmt.Sprintf("%d.exit", i+1)), strconv.Itoa(a.exit), 0o644)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "bash", append([]string{"-c", logsTestDriver, "bash", root, fx, c.fn}, c.args...)...)
	cmd.Env = append(os.Environ(), "LC_ALL=en_US.UTF-8", "PATH="+fx+":"+os.Getenv("PATH"),
		"SWARM_MERGE_POLL="+strconv.Itoa(c.poll), "SWARM_FIX_MAIN_LOG_SECONDS="+strconv.Itoa(c.wait))
	var out, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &stderr
	var exit *exec.ExitError
	if err := cmd.Run(); err != nil && !errors.As(err, &exit) {
		t.Fatal(err)
	}
	if stderr.Len() > 0 {
		t.Fatalf("%s: bash wrote %q on stderr", c.name, stderr.String())
	}
	return logsTestRecorded{Name: c.name, Out: out.String(), Exit: cmd.ProcessState.ExitCode(),
		Calls: logsTestLines(filepath.Join(fx, "calls")), Events: logsTestLines(filepath.Join(fx, "events"))}
}

func TestLogsRecord(t *testing.T) {
	if *logsTestFrom == "" {
		t.Skip("set -fixmain-logs-record <repo root> to record " + logsTestFile)
	}
	var rec []logsTestRecorded
	for _, c := range logsTestCases {
		rec = append(rec, logsTestBash(t, *logsTestFrom, c))
	}
	out, err := json.MarshalIndent(rec, "", " ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(logsTestFile), 0o755); err != nil {
		t.Fatal(err)
	}
	logsTestWrite(t, logsTestFile, string(out)+"\n", 0o644)
}

// logsTestHost is a code host and a clock: it gives gh's answers in order, and a gh that hangs is cut
// short at its context's deadline, which the clock then stands at.
type logsTestHost struct {
	t       *testing.T
	answers []logsTestAnswer
	calls   []string
	now     time.Time
	end     time.Time // the deadline no call may be bounded past
	slept   []time.Duration
}

func (h *logsTestHost) Run(ctx context.Context, args ...string) iface.GhResult {
	at, ok := ctx.Deadline()
	// The context runs on the real clock, so its time left is what the call was given, less a moment: 30 s
	// of one, for a loaded machine.
	left := time.Until(at)
	if want := h.end.Sub(h.now); !ok || left > want || left < want-30*time.Second {
		h.t.Errorf("gh %v is bounded by %v (a deadline: %v); want the %v left", args, left, ok, want)
	}
	h.calls = append(h.calls, strings.Join(args, " "))
	if len(h.calls) > len(h.answers) {
		h.t.Fatalf("gh call %d, %v, has no answer", len(h.calls), args)
	}
	a := h.answers[len(h.calls)-1]
	if a.exit == logsTestHang {
		h.now = h.end
		return iface.GhResult{Exit: -1, CutShort: true}
	}
	return iface.GhResult{Stdout: []byte(a.out), Exit: a.exit}
}

func (h *logsTestHost) sleep(d time.Duration) {
	h.slept = append(h.slept, d)
	h.now = h.now.Add(d)
}

// logsTestLogs is a Logs over a fake host whose deadline is wait seconds off.
func logsTestLogs(t *testing.T, answers []logsTestAnswer, wait int) (Logs, *logsTestHost) {
	now := time.Unix(1_700_000_000, 0)
	h := &logsTestHost{t: t, answers: answers, now: now, end: now.Add(time.Duration(wait) * time.Second)}
	return Logs{Host: h, Now: func() time.Time { return h.now }, Sleep: h.sleep}, h
}

// logsTestExit is the exit run_fail_lines has where RunFailLines gives err.
func logsTestExit(t *testing.T, err error) int {
	t.Helper()
	switch {
	case err == nil:
		return 0
	case errors.Is(err, ErrLogUnread):
		return 1
	case errors.Is(err, ErrLogDeadline):
		return 2
	}
	t.Fatalf("RunFailLines: %v", err)
	return 0
}

// logsTestGo is what the Go gives for c, as logsTestBash records it.
func logsTestGo(t *testing.T, c logsTestCase) logsTestRecorded {
	t.Helper()
	l, h := logsTestLogs(t, c.gh, c.wait)
	got := logsTestRecorded{Name: c.name}
	var out bytes.Buffer
	l.Stdout, l.Poll, l.Wait = &out, strconv.Itoa(c.poll), strconv.Itoa(c.wait)
	l.Record = func(command, target, outcome string) {
		got.Events = append(got.Events, command+"\t"+target+"\t"+outcome)
	}
	switch c.fn {
	case "run_fail_lines":
		attempt := ""
		if len(c.args) > 1 {
			attempt = c.args[1]
		}
		lines, err := l.RunFailLines(logsTestRepo, c.args[0], h.end, attempt)
		got.Exit = logsTestExit(t, err)
		for _, line := range lines {
			out.WriteString(line + "\n")
		}
	case "main_notes":
		if err := l.MainNotes(logsTestRepo, logsTestTarget, c.args[0]); err != nil {
			t.Fatalf("MainNotes: %v", err)
		}
	case "ci_data":
		out.WriteString(CIData(c.args[0]))
	case "red_names_only":
		out.WriteString(RedNamesOnly(c.args[0]))
	case "main_key":
		out.WriteString(MainKey(logsTestRepo, c.args[0]))
	}
	got.Out, got.Calls = out.String(), h.calls
	return got
}

// If a rule of the five functions moved (when the log is read and of which attempt, what a gh failure
// or the deadline gives, what is taken off a line, which lines hold FAIL, what a warning or flaky line
// prints and logs, or how CI output, red checks or a key are written), its case would differ from the
// bash's. A trailing newline does not count: CIData, RedNamesOnly and MainKey give what $( ) gives.
func TestLogsAsBash(t *testing.T) {
	data, err := os.ReadFile(logsTestFile)
	if err != nil {
		t.Fatal(err)
	}
	var rec []logsTestRecorded
	if err := json.Unmarshal(data, &rec); err != nil {
		t.Fatal(err)
	}
	if len(rec) != len(logsTestCases) {
		t.Fatalf("%s holds %d cases; want %d: record it again", logsTestFile, len(rec), len(logsTestCases))
	}
	for i, c := range logsTestCases {
		t.Run(c.name, func(t *testing.T) {
			got, want := logsTestGo(t, c), rec[i]
			if got.Name != want.Name {
				t.Fatalf("case %d is recorded as %q: record it again", i, want.Name)
			}
			if g, w := strings.TrimRight(got.Out, "\n"), strings.TrimRight(want.Out, "\n"); g != w {
				t.Errorf("gave %q; want bash's %q", g, w)
			}
			if got.Exit != want.Exit {
				t.Errorf("ended as exit %d; want bash's %d", got.Exit, want.Exit)
			}
			if !slices.Equal(got.Calls, want.Calls) {
				t.Errorf("ran gh %q; want bash's %q", got.Calls, want.Calls)
			}
			if !slices.Equal(got.Events, want.Events) {
				t.Errorf("recorded %q; want bash's %q", got.Events, want.Events)
			}
		})
	}
}

// If the poll setting were scaled, or an empty one were not MERGE_POLL times the scale, the sleeps
// between two status reads would differ; and a bad one would sleep at all.
func TestLogsPoll(t *testing.T) {
	t.Setenv("SWARM_SLEEP_SCALE", "0.1")
	for _, c := range []struct {
		poll string
		want []time.Duration
		bad  bool
	}{
		{poll: "", want: []time.Duration{2 * time.Second}},
		{poll: "0.5", want: []time.Duration{500 * time.Millisecond}},
		{poll: "soon", bad: true},
		{poll: "-1", bad: true},
		{poll: "1m5", bad: true},
	} {
		l, h := logsTestLogs(t, []logsTestAnswer{logsTestOut("queued\n"), logsTestOut(logsTestDone), {}}, 60)
		l.Poll = c.poll
		_, err := l.RunFailLines(logsTestRepo, "77", h.end, "")
		if (err != nil) != c.bad || !slices.Equal(h.slept, c.want) {
			t.Errorf("with poll %q, slept %v, err %v; want %v, an error: %v", c.poll, h.slept, err, c.want, c.bad)
		}
	}
}

// If an empty wait were not FIX_MAIN_LOG_SECONDS, the fake host would see another bound; and a bad
// wait would print notes under no deadline.
func TestLogsWait(t *testing.T) {
	const ok = "ok\nflaky 555 1 test"
	l, _ := logsTestLogs(t, []logsTestAnswer{logsTestOut("")}, 600)
	var out bytes.Buffer
	l.Stdout, l.Record = &out, func(string, string, string) {}
	if err := l.MainNotes(logsTestRepo, logsTestTarget, ok); err != nil || out.Len() == 0 {
		t.Errorf("MainNotes with no wait printed %q, err %v; want the flaky line", out.String(), err)
	}
	for _, bad := range []string{"1.5", "010", "-1", "soon", strings.Repeat("9", 30)} {
		out.Reset()
		l.Wait = bad
		if err := l.MainNotes(logsTestRepo, logsTestTarget, ok); err == nil || out.Len() > 0 {
			t.Errorf("MainNotes with wait %q printed %q, err %v; want nothing and an error", bad, out.String(), err)
		}
	}
}
