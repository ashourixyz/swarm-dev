package merge

import (
	"bytes"
	"context"
	"errors"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// ran is what a fake mode was called with.
type ran struct {
	name, repo string
	args       []string
}

// fakeMode is a mode that records its call in *calls, prints a line naming itself on stdout and a
// warning on stderr, and returns code and err.
func fakeMode(name string, calls *[]ran, code int, err error) Mode {
	return func(d Deps, repo string, args []string) (int, error) {
		*calls = append(*calls, ran{name: name, repo: repo, args: slices.Clone(args)})
		_, _ = io.WriteString(d.Stdout, name+" ran\n")
		_, _ = io.WriteString(d.Stderr, "warning: "+name+" warns\n")
		return code, err
	}
}

// printed is what one run left: its exit code, stdout and stderr.
type printed struct {
	code           int
	stdout, stderr string
}

// runReg runs args through reg with a stdout and a stderr of their own, and returns what it printed.
func runReg(reg map[string]Mode, args ...string) printed {
	var stdout, stderr bytes.Buffer
	code := runMode(reg, Deps{Stdout: &stdout, Stderr: &stderr}, args)
	return printed{code: code, stdout: stdout.String(), stderr: stderr.String()}
}

// If fixedWalk moved, fixed would walk back over a different number of board-only commits than the
// Python ci_gate's FIXED_WALK, 20, did, before the port: this goes red, so a change to the walk's
// length is made on purpose.
func TestFixedWalkIsTwenty(t *testing.T) {
	if fixedWalk != 20 {
		t.Errorf("fixedWalk is %d, want 20", fixedWalk)
	}
}

// If a mode's error stopped printing `error <text>` on its own line of stdout, or stopped exiting
// CI_ERROR, bash's callers would read a failed read as the mode's answer: this goes red. A mode
// that returns no error keeps its own code and output.
func TestModeErrorPrintsErrorAndExits3(t *testing.T) {
	var calls []ran
	reg := map[string]Mode{
		"base": fakeMode("base", &calls, 1, errors.New("gh api repos/o/r: HTTP 502")),
		"head": fakeMode("head", &calls, 2, nil),
	}
	got := runReg(reg, "base", "o/r", "abc")
	if want := (printed{3, "base ran\nerror gh api repos/o/r: HTTP 502\n", "warning: base warns\n"}); got != want {
		t.Errorf("a mode's error: %+v; want %+v", got, want)
	}
	got = runReg(reg, "head", "o/r", "abc")
	if want := (printed{2, "head ran\n", "warning: head warns\n"}); got != want {
		t.Errorf("a mode with no error: %+v; want %+v", got, want)
	}
	if want := []ran{{"base", "o/r", []string{"abc"}}, {"head", "o/r", []string{"abc"}}}; !slices.EqualFunc(calls, want, sameRun) {
		t.Errorf("the modes ran as %v; want %v", calls, want)
	}
}

// If a mode's stderr line landed on stdout, or were lost, main's warnings would read as part of its
// answer, or go unseen, as the Python ci_gate prints them to sys.stderr: this goes red. So does a run that
// hands a mode its stderr as stdout.
func TestModeStderrStaysOnStderr(t *testing.T) {
	var calls []ran
	got := runReg(map[string]Mode{mainMode: fakeMode(mainMode, &calls, 0, nil)}, "main", "o/r")
	if want := (printed{0, "main ran\n", "warning: main warns\n"}); got != want {
		t.Errorf("a mode that warns: %+v; want %+v", got, want)
	}
}

// If an error with no text printed a bare "error ", the line would say nothing of what failed:
// the Python ci_gate prints the exception's class name then. This goes red.
func TestErrorWithNoTextPrintsItsType(t *testing.T) {
	var calls []ran
	got := runReg(map[string]Mode{"base": fakeMode("base", &calls, 0, errors.New(""))}, "base", "o/r")
	if want := (printed{3, "base ran\nerror *errors.errorString\n", "warning: base warns\n"}); got != want {
		t.Errorf("an error with no text: %+v; want %+v", got, want)
	}
}

// If a name with no mode of its own stopped running main, as the Python ci_gate's last arm runs main_ci,
// or ran it without the repo and the arguments, merge's wait would stop: this goes red.
func TestUnknownNameRunsMain(t *testing.T) {
	var calls []ran
	reg := map[string]Mode{mainMode: fakeMode(mainMode, &calls, 4, nil), "base": fakeMode("base", &calls, 0, nil)}
	got := runReg(reg, "wait", "o/r", "abc", "main", "")
	if want := (printed{4, "main ran\n", "warning: main warns\n"}); got != want {
		t.Errorf("an unknown name with main registered: %+v; want %+v", got, want)
	}
	if want := []ran{{mainMode, "o/r", []string{"abc", "main", ""}}}; !slices.EqualFunc(calls, want, sameRun) {
		t.Errorf("an unknown name ran %v; want %v", calls, want)
	}
}

// If a name with neither its own mode nor main ran nothing and exited 0, or printed no error line on
// stdout, a call to a mode not yet ported would read as a pass: this goes red. So does a run with
// fewer than two arguments that runs a mode.
func TestNoModeExits3(t *testing.T) {
	var calls []ran
	got := runReg(map[string]Mode{"head": fakeMode("head", &calls, 0, nil)}, "base", "o/r", "abc")
	if want := (printed{3, "error ci_gate has no mode 'base', and no main mode to run in its place\n", ""}); got != want {
		t.Errorf("no mode and no main: %+v; want %+v", got, want)
	}
	reg := map[string]Mode{mainMode: fakeMode(mainMode, &calls, 0, nil)}
	for _, args := range [][]string{nil, {"head"}} {
		got := runReg(reg, args...)
		if want := (printed{3, "error ci_gate takes <mode> <owner/repo> [<arg>...]\n", ""}); got != want {
			t.Errorf("the arguments %q: %+v; want %+v", args, got, want)
		}
	}
	if len(calls) != 0 {
		t.Errorf("a run with no mode to run ran %v; want nothing", calls)
	}
}

// If registerMode stopped refusing a name the registry holds, a second file that claims a mode
// would silently replace the first: this goes red. It registers into a copy, so the real registry
// stays as the inits left it.
func TestRegisterModePanicsOnAHeldName(t *testing.T) {
	saved := modes
	modes = maps.Clone(saved)
	t.Cleanup(func() { modes = saved })
	const name = "test-held"
	registerMode(name, fakeMode(name, new([]ran), 0, nil))
	defer func() {
		got, _ := recover().(string)
		if want := "merge: two modes register the name " + name; got != want {
			t.Errorf("registerMode of a held name panicked with %q, want %q", got, want)
		}
	}()
	registerMode(name, fakeMode(name, new([]ran), 0, nil))
	t.Errorf("registerMode of the held name %s returned, want a panic", name)
}

// sameRun reports whether a and b are the same call.
func sameRun(a, b ran) bool {
	return a.name == b.name && a.repo == b.repo && slices.Equal(a.args, b.args)
}

// If CIGate's poll cache took its settings from the process's environment in place of Deps.Getenv, a
// caller that sets the cache up for one call through Getenv, as wait-pr's overlay does, would read gh
// on every poll and never learn the age it took: this goes red. The process's environment holds none
// of the three settings, so only Getenv can turn the cache on.
func TestCIGateTakesThePollCacheFromGetenv(t *testing.T) {
	for _, k := range []string{pollCacheVar, pollSecondsVar, pollAgeVar} {
		t.Setenv(k, "")
		if err := os.Unsetenv(k); err != nil {
			t.Fatal(err)
		}
	}
	dir := t.TempDir()
	age := filepath.Join(dir, "age")
	d := Deps{Store: store.Files{}, Pid: os.Getpid(), Sleep: func(time.Duration) { t.Fatal("paused with no lock held") },
		Getenv: wfcEnv(map[string]string{pollCacheVar: filepath.Join(dir, "poll-cache"), pollSecondsVar: "60", pollAgeVar: age})}
	answers := slices.Concat(hdGreen, exPR(false), []recorded{{args: hdRuns, result: answered(`{"total_count": 0, "workflow_runs": []}`)}})
	pages := func(h *seqHost) int {
		return len(slices.DeleteFunc(slices.Clone(h.calls), func(a []string) bool { return !slices.Equal(a[:2], []string{"api", "--paginate"}) }))
	}
	_, h1 := hdRun(t, d, answers, "main", "12", "1")
	_, h2 := hdRun(t, d, answers, "main", "12", "1")
	if pages(h1) == 0 || pages(h2) != 0 {
		t.Errorf("head read gh's pages %d times, then %d; want some, then none from the cache Getenv set up", pages(h1), pages(h2))
	}
	b, err := os.ReadFile(age)
	n, numErr := strconv.Atoi(strings.TrimSpace(string(b)))
	if err != nil || numErr != nil || n < 0 || n >= 60 {
		t.Errorf("the age note Getenv names holds %q, %v; want the age of the entry taken, under 60", b, err)
	}
}

// ctxMark is the key of the value TestEveryModeRunsGhUnderDepsContext puts in Deps.Context.
type ctxMark struct{}

// ctxMarkHost answers every gh call with a 404, and counts the calls and those whose context does not
// carry Deps.Context's mark. lastCut says whether the last call's context had ended.
type ctxMarkHost struct {
	calls, unmarked int
	lastCut         bool
}

func (h *ctxMarkHost) Run(ctx context.Context, _ ...string) iface.GhResult {
	h.calls++
	if ctx.Value(ctxMark{}) == nil {
		h.unmarked++
	}
	h.lastCut = ctx.Err() != nil
	return failed(1, "HTTP 404: Not Found\n")
}

// ctxMarkDeps is a run's Deps on host, under ctx with Deps.Context's mark: no cache, the real clock, no
// pause, and a StopContext no signal cancels.
func ctxMarkDeps(ctx context.Context, host iface.CodeHost) Deps {
	return Deps{Context: context.WithValue(ctx, ctxMark{}, true), Host: host, Store: store.Files{},
		Getenv: func(string) string { return "" }, Now: time.Now, Sleep: func(time.Duration) {}, Pid: 1,
		Stdout: io.Discard, Stderr: io.Discard, StopContext: func(p context.Context) (context.Context, context.CancelFunc) { return context.WithCancel(p) },
		IgnoreStops: func(f func()) { f() }}
}

// If a mode ran gh on a context of its own in place of one from Deps.Context, a caller's deadline or
// stop would not reach that read: this goes red. Each mode in the registry runs, so a mode added
// without a row here fails too. A 404 ends most modes at their first read, which shows the context
// each mode starts from; the reads past it take theirs from that one.
func TestEveryModeRunsGhUnderDepsContext(t *testing.T) {
	sha := strings.Repeat("4", 40)
	args := map[string][]string{
		"admin": {"main", sha, "squash"}, "age": {"abc1234"}, "base": {"abc1234"},
		"behind": {sha, "main", "board/", "0"}, "files": {"12", "2"}, "files-status": {"12", "2"},
		"fixed": {sha, "main", sha, "board/", "test"}, "gate": {"abc1234def"}, "head": {"abc1234def"},
		mainMode: {sha, "main", "7", "1", "600", "0", "0", "0", filepath.Join(t.TempDir(), "waits")},
		"merged": {sha, sha, sha}, "methods": {}, "poll": {"7", "abc1234def5678", "-", "-"},
		"pushed": {"main", sha, "0"}, "queue": {"main", "0"}, "queue-main": {sha, "main", "1", "0"},
		"queued": {"12", sha, "main", "1796466030", "600", "0"}, "required": {"main"},
		"requeue": {"12", sha, "main", "dequeued (failed_checks): test (failure) https://github.com/o/r/actions/runs/900/job/11", "board/"}, "stop": {"12"},
	}
	for name := range modes {
		a, ok := args[name]
		if !ok {
			t.Errorf("%s: no arguments here, so nothing checks its gh calls run under Deps.Context", name)
			continue
		}
		host := &ctxMarkHost{}
		CIGate(ctxMarkDeps(t.Context(), host), append([]string{name, "o/r"}, a...))
		if host.calls == 0 || host.unmarked != 0 {
			t.Errorf("%s ran gh %d times, %d of them on a context without Deps.Context's value; want some, all with it", name, host.calls, host.unmarked)
		}
	}
}

// If queued's stop, or the stop mode, ran on Deps.Context itself, a caller whose deadline had passed
// would leave the PR queued with auto-merge on, every mutation cut short; if it ran on a context of its
// own, the caller's values would not reach it: this goes red. With Deps.Context ended before the run,
// queued's wait makes its one read cut short and stops the PR; each stop's read, the last gh call,
// runs under Deps.Context's values, uncut.
func TestStopsRunPastDepsContext(t *testing.T) {
	ended, cancel := context.WithCancel(t.Context())
	cancel()
	for _, args := range [][]string{
		{"queued", "o/r", "12", strings.Repeat("4", 40), "main", "1796466030", "600", "0"},
		{"stop", "o/r", "12"},
	} {
		host := &ctxMarkHost{}
		code := CIGate(ctxMarkDeps(ended, host), args)
		if host.calls == 0 || host.unmarked != 0 || host.lastCut || (args[0] == "queued" && code != queuedStopped) {
			t.Errorf("%s under an ended Deps.Context exited %d after %d gh calls, %d without its value, the last cut short %v; "+
				"want some calls, each with its value, the stop's last uncut, and queued's exit %d", args[0], code, host.calls, host.unmarked, host.lastCut, queuedStopped)
		}
	}
}

// ctxCutHost answers every gh call with a 502, an Err a mode reads again on, and cuts a call short once
// its context has ended, as gh.Host does. It counts the calls.
type ctxCutHost struct{ calls int }

func (h *ctxCutHost) Run(ctx context.Context, _ ...string) iface.GhResult {
	h.calls++
	if ctx.Err() != nil {
		return iface.GhResult{Exit: -1, CutShort: true}
	}
	return failed(1, "HTTP 502: Bad Gateway\n")
}

// If a mode's sleep between reads ran on past Deps.Context's end, a caller whose deadline passed would
// wait out the whole sleep, 10 s here, before its next read noticed: this goes red at 2 s. queue reads
// again 10 s after a failed read; with the context ended at 1 s, the sleep ends then, and the read after
// it is cut short, which ends the run in error. The sleep is real, as the cut is a wall-clock bound.
func TestCIGateSleepEndsWithDepsContext(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	host := &ctxCutHost{}
	var stdout bytes.Buffer
	d := Deps{Context: ctx, Host: host, Getenv: func(string) string { return "" }, Sleep: time.Sleep, Stdout: &stdout, Stderr: io.Discard}
	start := time.Now()
	code := CIGate(d, []string{"queue", "o/r", "main", "10"})
	took := time.Since(start)
	if took >= 2*time.Second || code != ciError || host.calls != 2 || !strings.Contains(stdout.String(), "cut short") {
		t.Errorf("queue under a 1 s context returned after %s, exit %d, %d gh calls, printing %q; want under 2 s, exit %d, "+
			"the read after the sleep cut short", took, code, host.calls, stdout.String(), ciError)
	}
}
