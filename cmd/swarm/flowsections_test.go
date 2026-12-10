package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/sections"
)

// flowSectionsRecord is what bin/lib/flow_report.py, the Python runner the entry replaces, printed for
// each case of flowSectionsCases, run over this test binary's flow sections with a marker each. The
// tree's path in its lines is flowSectionsTreeMark.
const flowSectionsRecord = "../../internal/sections/testdata/flow_run.json"

// flowSectionsTreeMark stands for the temp tree's path in the record.
const flowSectionsTreeMark = "<tree>"

// The test-only flow sections, which the entry runs by their markers or by name.
const (
	flowSectionsPrints  = "fs-a-prints" // prints its name and arguments, and a line on stderr
	flowSectionsFails   = "fs-b-fails"  // prints, then fails through Fail
	flowSectionsExits   = "fs-c-exits"  // prints, then exits flowSectionsExitCode
	flowSectionsLast    = "fs-d-prints" // prints
	flowSectionsMissing = "fs-nope"     // no section and no marker
	flowSectionsComma   = flowSectionsPrints + "," + flowSectionsLast
)

const flowSectionsExitCode = 3

// flowSectionsMarkers are the markers every case's tree holds.
var flowSectionsMarkers = []string{flowSectionsPrints, flowSectionsFails, flowSectionsExits, flowSectionsLast}

func init() {
	for name, run := range map[string]func(sections.Input) int{
		flowSectionsPrints: flowSectionsRunPrints, flowSectionsFails: flowSectionsRunFails,
		flowSectionsExits: flowSectionsRunExits, flowSectionsLast: flowSectionsRunLast,
	} {
		sections.Register(sections.FlowRunner, name, sections.Section{Fixture: true, Run: run})
	}
}

func flowSectionsRunPrints(in sections.Input) int {
	_, _ = fmt.Fprintln(in.Stdout, in.Name+" got "+strings.Join(in.Args, " "))
	_, _ = fmt.Fprintln(in.Stderr, in.Name+": a line on stderr")
	return 0
}

func flowSectionsRunFails(in sections.Input) int {
	_, _ = fmt.Fprintln(in.Stdout, "b ran")
	return in.Fail("b broke")
}

func flowSectionsRunExits(in sections.Input) int {
	_, _ = fmt.Fprintln(in.Stdout, "c ran")
	_, _ = fmt.Fprintln(in.Stderr, "c: failing")
	return flowSectionsExitCode
}

func flowSectionsRunLast(in sections.Input) int {
	_, _ = fmt.Fprintln(in.Stdout, "d ran")
	return 0
}

// flowSectionsCases are the cases, by name, the names each gives after the context, and the names it
// gives that have no section.
var flowSectionsCases = []struct {
	name    string
	given   []string
	missing []string
}{
	{"none given", nil, nil},
	{"two print", []string{flowSectionsLast, flowSectionsPrints}, nil},
	{"fails through Fail", []string{flowSectionsFails, flowSectionsLast}, nil},
	{"exits 3", []string{flowSectionsExits, flowSectionsLast}, nil},
	{"given twice", []string{flowSectionsPrints, flowSectionsPrints}, nil},
	{"report given", []string{"report", flowSectionsLast, "report", flowSectionsPrints}, nil},
	{"missing", []string{flowSectionsPrints, flowSectionsMissing, flowSectionsComma, flowSectionsLast},
		[]string{flowSectionsMissing, flowSectionsComma}},
}

// flowSectionsAnswer is one case's record. A case with a missing name records no stderr: Python's
// traceback for it names a bin/lib file the Go does not read.
type flowSectionsAnswer struct {
	Exit   int    `json:"exit"`
	Stdout string `json:"stdout"`
	Stderr string `json:"stderr"`
}

// flowSectionsTree makes a plugin root holding an empty marker bin/sections/flow/<name> for each of
// flowSectionsMarkers, and returns it.
func flowSectionsTree(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, "bin", "sections", sections.FlowRunner)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, m := range flowSectionsMarkers {
		if err := os.WriteFile(filepath.Join(dir, m), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// flowSectionsWant is a case's recorded stdout with each missing name's error line, Python's
// FileNotFoundError, replaced by the Go's own.
func flowSectionsWant(stdout string, missing []string) string {
	lines := strings.SplitAfter(stdout, "\n")
	for i, l := range lines {
		for _, m := range missing {
			if strings.HasPrefix(l, "error: "+m+": ") {
				lines[i] = "error: " + m + ": no flow section " + m + "\n"
			}
		}
	}
	return strings.Join(lines, "")
}

// If the entry stops matching flow_report.py over the same sections (a section that failed through
// Fail gets a second error line, a failing section leaves the run passing, given names run sorted or
// once each, report runs, a missing name stops the run or prints no error line under its heading, or
// a name is split on a comma), this goes red.
func TestFlowSectionsMatchFlowReport(t *testing.T) {
	data, err := os.ReadFile(flowSectionsRecord)
	if err != nil {
		t.Fatal(err)
	}
	var answers map[string]flowSectionsAnswer
	if err := json.Unmarshal(data, &answers); err != nil {
		t.Fatalf("%s: %v", flowSectionsRecord, err)
	}
	for _, tc := range flowSectionsCases {
		want, ok := answers[tc.name]
		if !ok {
			t.Fatalf("%s has no case %s", flowSectionsRecord, tc.name)
		}
		env := []string{"SWARMDEV_HOME=" + flowSectionsTree(t), "SWARMDEV_PROJECT=/p"}
		args := append(append([]string{"_flow-sections"}, flowArgs("e1")...), tc.given...)
		code, out, stderr := runMain(t, env, "", args...)
		if wantOut := flowSectionsWant(want.Stdout, tc.missing); code != want.Exit || out != wantOut {
			t.Errorf("%s: exit %d, stdout:\n%s\nwant exit %d, stdout:\n%s", tc.name, code, out, want.Exit, wantOut)
		}
		if tc.missing == nil && stderr != want.Stderr {
			t.Errorf("%s: stderr %q, want %q", tc.name, stderr, want.Stderr)
		}
	}
	for name, exit := range map[string]int{"two print": 0, "fails through Fail": 1, "missing": 1} {
		if answers[name].Exit != exit {
			t.Errorf("%s records exit %d for the case %s, want %d", flowSectionsRecord, answers[name].Exit, name, exit)
		}
	}
}

// If the entry's sections stop handing gh's spent hourly limit on through SWARM_GH_STATE, the second
// section calls gh again and this goes red.
func TestFlowSectionsGHLimit(t *testing.T) {
	env, calls := ghLimitEnv(t)
	env = append(env, "SWARMDEV_HOME="+flowSectionsTree(t), "SWARMDEV_PROJECT=/p")
	args := append(append([]string{"_flow-sections"}, flowArgs("gh")...), "fixture", "fixture")
	code, out, stderr := runMain(t, env, "", args...)
	first, second, _ := strings.Cut(out, "\n\n")
	spent := "gh error = gh api rate_limit: " + flowSpent
	notTried := "gh error = gh api rate_limit: not tried: " + flowSpent
	if code != 0 || !strings.HasSuffix(first, "\n"+spent) || !strings.HasSuffix(second, "\n"+notTried+"\n") {
		t.Errorf("exit %d, stdout:\n%s\nstderr:\n%s\nwant exit 0, the first fixture to end %q and the second %q",
			code, out, stderr, spent, notTried)
	}
	if got := ghCalls(t, calls); got != "[api][rate_limit]\n" {
		t.Errorf("the stub logged\n%s\nwant one [api][rate_limit]", got)
	}
}

// If the entry stops refusing too few arguments or a frame with no plugin root, it would run sections
// with a short context or read markers relative to the cwd: this goes red.
func TestFlowSectionsRefusesBadCalls(t *testing.T) {
	keys := "<since> <until> <epic> <agents> <events> <findings> <features> <roles> <projects> <archive> <lead> <own>"
	cases := []struct {
		env  []string
		args []string
		want string
	}{
		{[]string{"SWARMDEV_HOME=/plugin", "SWARMDEV_PROJECT=/p"}, flowArgs("e1")[1:],
			"swarm: _flow-sections takes " + keys + " [name...], and was given 11 argument(s)\n"},
		{[]string{"SWARMDEV_PROJECT=/p"}, flowArgs("e1"),
			"swarm: _flow-sections: the frame names no plugin root (SWARMDEV_HOME), so there are no markers to read\n"},
	}
	for _, tc := range cases {
		code, out, stderr := runMain(t, tc.env, "", append([]string{"_flow-sections"}, tc.args...)...)
		if code != exitUsage || out != "" || stderr != tc.want {
			t.Errorf("%q: code %d, stdout %q, stderr %q; want %d, nothing, %q", tc.args, code, out, stderr, exitUsage, tc.want)
		}
	}
}
