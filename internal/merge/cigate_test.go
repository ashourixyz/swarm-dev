package merge

import (
	"bytes"
	"errors"
	"io"
	"maps"
	"slices"
	"testing"
)

// ran is what a fake mode was called with.
type ran struct {
	name, repo string
	args       []string
}

// fakeMode is a mode that records its call in *calls, prints a line naming itself, and returns code
// and err.
func fakeMode(name string, calls *[]ran, code int, err error) Mode {
	return func(_ Deps, repo string, args []string, out io.Writer) (int, error) {
		*calls = append(*calls, ran{name: name, repo: repo, args: slices.Clone(args)})
		_, _ = io.WriteString(out, name+" ran\n")
		return code, err
	}
}

// runReg runs args through reg and returns the exit code and what the run printed.
func runReg(reg map[string]Mode, args ...string) (int, string) {
	var out bytes.Buffer
	code := runMode(reg, Deps{}, args, &out)
	return code, out.String()
}

// If a mode's error stopped printing `error <text>` on its own line, or stopped exiting
// CI_ERROR, bash's callers would read a failed read as the mode's answer: this goes red. A mode
// that returns no error keeps its own code and output.
func TestModeErrorPrintsErrorAndExits3(t *testing.T) {
	var calls []ran
	reg := map[string]Mode{
		"base": fakeMode("base", &calls, 1, errors.New("gh api repos/o/r: HTTP 502")),
		"head": fakeMode("head", &calls, 2, nil),
	}
	code, out := runReg(reg, "base", "o/r", "abc")
	if want := "base ran\nerror gh api repos/o/r: HTTP 502\n"; code != 3 || out != want {
		t.Errorf("a mode's error: exit %d, printed %q; want 3, %q", code, out, want)
	}
	code, out = runReg(reg, "head", "o/r", "abc")
	if code != 2 || out != "head ran\n" {
		t.Errorf("a mode with no error: exit %d, printed %q; want 2, %q", code, out, "head ran\n")
	}
	if want := []ran{{"base", "o/r", []string{"abc"}}, {"head", "o/r", []string{"abc"}}}; !slices.EqualFunc(calls, want, sameRun) {
		t.Errorf("the modes ran as %v; want %v", calls, want)
	}
}

// If an error with no text printed a bare "error ", the line would say nothing of what failed:
// ci_gate.py prints the exception's class name then. This goes red.
func TestErrorWithNoTextPrintsItsType(t *testing.T) {
	var calls []ran
	reg := map[string]Mode{"base": fakeMode("base", &calls, 0, errors.New(""))}
	code, out := runReg(reg, "base", "o/r")
	if want := "base ran\nerror *errors.errorString\n"; code != 3 || out != want {
		t.Errorf("an error with no text: exit %d, printed %q; want 3, %q", code, out, want)
	}
}

// If a name with no mode of its own stopped running main, as ci_gate.py's last arm runs main_ci,
// or ran it without the repo and the arguments, merge's wait would stop: this goes red.
func TestUnknownNameRunsMain(t *testing.T) {
	var calls []ran
	reg := map[string]Mode{mainMode: fakeMode(mainMode, &calls, 4, nil), "base": fakeMode("base", &calls, 0, nil)}
	code, out := runReg(reg, "wait", "o/r", "abc", "main", "")
	if code != 4 || out != "main ran\n" {
		t.Errorf("an unknown name with main registered: exit %d, printed %q; want 4, %q", code, out, "main ran\n")
	}
	if want := []ran{{mainMode, "o/r", []string{"abc", "main", ""}}}; !slices.EqualFunc(calls, want, sameRun) {
		t.Errorf("an unknown name ran %v; want %v", calls, want)
	}
}

// If a name with neither its own mode nor main ran nothing and exited 0, or printed no error line,
// a call to a mode not yet ported would read as a pass: this goes red. So does a run with fewer
// than two arguments that runs a mode.
func TestNoModeExits3(t *testing.T) {
	var calls []ran
	code, out := runReg(map[string]Mode{"head": fakeMode("head", &calls, 0, nil)}, "base", "o/r", "abc")
	if want := "error ci_gate has no mode 'base', and no main mode to run in its place\n"; code != 3 || out != want {
		t.Errorf("no mode and no main: exit %d, printed %q; want 3, %q", code, out, want)
	}
	reg := map[string]Mode{mainMode: fakeMode(mainMode, &calls, 0, nil)}
	for _, args := range [][]string{nil, {"head"}} {
		code, out := runReg(reg, args...)
		if want := "error ci_gate takes <mode> <owner/repo> [<arg>...]\n"; code != 3 || out != want {
			t.Errorf("the arguments %q: exit %d, printed %q; want 3, %q", args, code, out, want)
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
