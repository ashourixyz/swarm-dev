package merge

import (
	"bytes"
	"errors"
	"io"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"testing"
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

// pyFixedWalk finds FIXED_WALK's assignment in ci_gate.py.
var pyFixedWalk = regexp.MustCompile(`(?m)^FIXED_WALK = ([0-9]+)\b`)

// If fixedWalk and ci_gate.py's FIXED_WALK drifted apart, the Go port of fixed steps would walk back
// over a different number of board-only commits than the Python does: this goes red. It goes red too
// when both move to a new value together, so a change to the walk's length is made on purpose.
func TestFixedWalkMatchesPython(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "bin", "lib", "ci_gate.py"))
	if err != nil {
		t.Fatal(err)
	}
	m := pyFixedWalk.FindSubmatch(b)
	if m == nil {
		t.Fatal("ci_gate.py has no FIXED_WALK = <number> line")
	}
	py, err := strconv.Atoi(string(m[1]))
	if err != nil {
		t.Fatal(err)
	}
	if fixedWalk != py {
		t.Errorf("fixedWalk is %d, ci_gate.py's FIXED_WALK is %d", fixedWalk, py)
	}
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
// answer, or go unseen, as ci_gate.py prints them to sys.stderr: this goes red. So does a run that
// hands a mode its stderr as stdout.
func TestModeStderrStaysOnStderr(t *testing.T) {
	var calls []ran
	got := runReg(map[string]Mode{mainMode: fakeMode(mainMode, &calls, 0, nil)}, "main", "o/r")
	if want := (printed{0, "main ran\n", "warning: main warns\n"}); got != want {
		t.Errorf("a mode that warns: %+v; want %+v", got, want)
	}
}

// If an error with no text printed a bare "error ", the line would say nothing of what failed:
// ci_gate.py prints the exception's class name then. This goes red.
func TestErrorWithNoTextPrintsItsType(t *testing.T) {
	var calls []ran
	got := runReg(map[string]Mode{"base": fakeMode("base", &calls, 0, errors.New(""))}, "base", "o/r")
	if want := (printed{3, "base ran\nerror *errors.errorString\n", "warning: base warns\n"}); got != want {
		t.Errorf("an error with no text: %+v; want %+v", got, want)
	}
}

// If a name with no mode of its own stopped running main, as ci_gate.py's last arm runs main_ci,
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
