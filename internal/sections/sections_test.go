package sections

import (
	"bytes"
	"maps"
	"strings"
	"testing"
)

// If Register stops refusing a name its runner already holds, a second file that claims a name
// silently replaces the first file's section: this goes red. It registers into a copy of the real
// table, so the real one stays as the inits left it.
func TestRegisterPanicsOnAHeldName(t *testing.T) {
	saved := table
	table = maps.Clone(saved)
	table[FlowRunner] = maps.Clone(saved[FlowRunner])
	t.Cleanup(func() { table = saved })
	if _, ok := Lookup(FlowRunner, fixtureName); !ok {
		t.Fatalf("the flow runner does not hold %s, so this test checks nothing", fixtureName)
	}
	Register("retro", fixtureName, Section{Run: func(Input) int { return 0 }}) // another runner may hold it
	defer func() {
		got, _ := recover().(string)
		if want := "sections: two sections register the name fixture for the runner flow"; got != want {
			t.Errorf("Register of a held name panicked with %q, want %q", got, want)
		}
	}()
	Register(FlowRunner, fixtureName, Section{Run: func(Input) int { return 0 }})
	t.Errorf("Register of the held name %s returned, want a panic", fixtureName)
}

// runFixture runs the flow fixture with epic and no environment, and returns its code and streams.
func runFixture(args []string) (int, string, string) {
	var out, errOut bytes.Buffer
	code := flowFixture(Input{Args: args, Getenv: func(string) string { return "" }, Stdout: &out, Stderr: &errOut})
	return code, out.String(), errOut.String()
}

// If the fixture stops exiting with n for an epic exit-<n>, exits for a value outside 1 to 255, or
// runs on the wrong number of arguments, this goes red.
func TestFlowFixtureExit(t *testing.T) {
	args := func(epic string) []string {
		a := make([]string, len(FlowKeys))
		a[2] = epic
		return a
	}
	for epic, want := range map[string]int{"e1": 0, "exit-3": 3, "exit-255": 255, "exit-0": 0, "exit-256": 0, "exit-x": 0} {
		if code, out, _ := runFixture(args(epic)); code != want || !strings.Contains(out, "\nepic = "+epic+"\n") {
			t.Errorf("epic %q: code %d, want %d; output:\n%s", epic, code, want, out)
		}
	}
	code, out, errOut := runFixture(args("e1")[1:])
	want := "fixture: a flow section takes the 12 context arguments " + strings.Join(FlowKeys, " ") + ", and was given 11\n"
	if code != 2 || out != "" || errOut != want {
		t.Errorf("11 arguments: code %d, stdout %q, stderr %q; want 2, nothing, %q", code, out, errOut, want)
	}
}
