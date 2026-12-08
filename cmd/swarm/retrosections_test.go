package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/sections"
)

// recordRun makes TestRetroSectionsMatchRetroReport record run.json from bin/lib/retro_report.py, in
// place of checking the entry against it:
//
//	go test ./cmd/swarm/ -run TestRetroSectionsMatchRetroReport -record-run
var recordRun = flag.Bool("record-run", false, "record "+runRecord+" from bin/lib/retro_report.py")

// runRecord is what bin/lib/retro_report.py printed for each case of runCases, run over this test
// binary's sections.
const runRecord = "../../internal/sections/testdata/run.json"

// The test-only retro sections, which retro_report.py and the entry each run by their markers.
const (
	runPrints   = "a-prints"  // prints its arguments, and a line on stderr
	runExits    = "b-exits"   // prints, then exits runExitCode
	runNoneName = "c-unknown" // a marker with no section
	runPanics   = "d-panics"  // prints, then panics with runPanicValue
	runLast     = "e-prints"  // prints, after every failing section
)

const (
	runExitCode   = 3
	runPanicValue = "d-panics: boom"
)

func init() {
	for name, run := range map[string]func(sections.Input) int{
		runPrints: retroRunPrints, runExits: retroRunExits, runPanics: retroRunPanics, runLast: retroRunLast,
	} {
		sections.Register(sections.RetroRunner, name, sections.Section{Fixture: true, Run: run})
	}
}

func retroRunPrints(in sections.Input) int {
	_, _ = fmt.Fprintln(in.Stdout, "a got "+strings.Join(in.Args, " "))
	_, _ = fmt.Fprintln(in.Stderr, "a: a line on stderr")
	return 0
}

func retroRunExits(in sections.Input) int {
	_, _ = fmt.Fprintln(in.Stdout, "b ran")
	_, _ = fmt.Fprintln(in.Stderr, "b: failing")
	return runExitCode
}

func retroRunPanics(in sections.Input) int {
	_, _ = fmt.Fprintln(in.Stdout, "d ran")
	panic(runPanicValue)
}

func retroRunLast(in sections.Input) int {
	_, _ = fmt.Fprintln(in.Stdout, "e ran")
	return 0
}

// runArgs are the eight context arguments every case runs with.
var runArgs = []string{"v0.2.0", "2026-02-10", "/p", "/p/board", "/p/.swarm/events.tsv", "/p/.swarm/findings.tsv",
	"/p/memory", "/p/open"}

// runCases are the cases, by name, and the markers each runs over.
var runCases = []struct {
	name    string
	markers []string
}{
	{"all", []string{runPrints, runExits, runNoneName, runPanics, runLast}},
	{"pass", []string{runPrints, runLast}},
}

// runAnswer is one case's record. Stderr holds what came before the panic, if one came: the panic's
// own lines name this machine's paths, so the record keeps none of them.
type runAnswer struct {
	Exit   int    `json:"exit"`
	Stdout string `json:"stdout"`
	Stderr string `json:"stderr"`
	Panic  bool   `json:"panic"`
}

// markerTree makes a plugin root holding an empty marker bin/sections/retro/<name> for each of
// markers, and returns it.
func markerTree(t *testing.T, markers []string) string {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, "bin", "sections", "retro")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, m := range markers {
		if err := os.WriteFile(filepath.Join(dir, m), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// cutPanic splits stderr at the panic's first line, and reports whether it holds one.
func cutPanic(stderr string) (before, panicked string, found bool) {
	before, rest, found := strings.Cut(stderr, "panic: ")
	return before, "panic: " + rest, found
}

// recordRetroRun runs retro_report.py over each case and writes runRecord.
func recordRetroRun(t *testing.T) {
	answers := map[string]runAnswer{}
	for _, tc := range runCases {
		code, out, stderr := runRetro(t, retroTree(t, nil, tc.markers...), nil, runArgs...)
		before, panicked, found := cutPanic(stderr)
		if found && !strings.HasPrefix(panicked, "panic: "+runPanicValue+"\n\ngoroutine ") {
			t.Fatalf("%s: retro_report.py's stderr after the panic's line is not the runtime's panic:\n%s", tc.name, panicked)
		}
		answers[tc.name] = runAnswer{Exit: code, Stdout: out, Stderr: before, Panic: found}
		t.Logf("%s: retro_report.py exit %d\nstdout:\n%s\nstderr:\n%s", tc.name, code, out, stderr)
	}
	var b strings.Builder
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(answers); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(runRecord, []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
}

// If the entry's Run stops matching retro_report.py over the same sections (a failing section stops
// the run, the names run out of order, a marker with no section or a failing exit prints another
// error line, a panic is not recovered so the sections after it do not run, or the panic's value or
// stack is dropped), this goes red. With every section passing it must exit 0.
func TestRetroSectionsMatchRetroReport(t *testing.T) {
	if *recordRun {
		recordRetroRun(t)
		return
	}
	data, err := os.ReadFile(runRecord)
	if err != nil {
		t.Fatal(err)
	}
	var answers map[string]runAnswer
	if err := json.Unmarshal(data, &answers); err != nil {
		t.Fatalf("%s: %v", runRecord, err)
	}
	for _, tc := range runCases {
		want, ok := answers[tc.name]
		if !ok {
			t.Fatalf("%s has no case %s: record it with -record-run", runRecord, tc.name)
		}
		env := []string{"SWARMDEV_HOME=" + markerTree(t, tc.markers), "SWARMDEV_PROJECT=/p"}
		code, out, stderr := runMain(t, env, "", append([]string{"_retro-sections"}, runArgs...)...)
		if code != want.Exit || out != want.Stdout {
			t.Errorf("%s: exit %d, stdout:\n%s\nwant exit %d, stdout:\n%s", tc.name, code, out, want.Exit, want.Stdout)
		}
		before, panicked, found := cutPanic(stderr)
		if found != want.Panic || before != want.Stderr {
			t.Errorf("%s: stderr before any panic %q (a panic: %v), want %q (a panic: %v)", tc.name, before, found, want.Stderr, want.Panic)
		}
		// The recovered panic's stack is this process's, so it names the section that panicked.
		if want.Panic && (!strings.HasPrefix(panicked, "panic: "+runPanicValue+"\n\ngoroutine ") ||
			!strings.Contains(panicked, ".retroRunPanics(")) {
			t.Errorf("%s: the panic's stderr is not its value, a blank line and a goroutine stack through retroRunPanics:\n%s", tc.name, panicked)
		}
	}
	if want := answers["pass"].Exit; want != 0 {
		t.Errorf("%s records exit %d for the case where every section passes, want 0", runRecord, want)
	}
}

// If the entry stops refusing a wrong number of arguments or a frame with no plugin root, it would
// run sections with a short context or read markers relative to the cwd: this goes red.
func TestRetroSectionsRefusesBadCalls(t *testing.T) {
	keys := "<tag> <day> <project> <board> <events> <findings> <memory> <findings_open>"
	cases := []struct {
		env  []string
		args []string
		want string
	}{
		{[]string{"SWARMDEV_HOME=/plugin", "SWARMDEV_PROJECT=/p"}, runArgs[1:],
			"swarm: _retro-sections takes " + keys + ", and was given 7 argument(s)\n"},
		{[]string{"SWARMDEV_PROJECT=/p"}, runArgs,
			"swarm: _retro-sections: the frame names no plugin root (SWARMDEV_HOME), so there are no markers to read\n"},
	}
	for _, tc := range cases {
		code, out, stderr := runMain(t, tc.env, "", append([]string{"_retro-sections"}, tc.args...)...)
		if code != exitUsage || out != "" || stderr != tc.want {
			t.Errorf("%q: code %d, stdout %q, stderr %q; want %d, nothing, %q", tc.args, code, out, stderr, exitUsage, tc.want)
		}
	}
}
