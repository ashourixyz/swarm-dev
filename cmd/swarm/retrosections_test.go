package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/sections"
)

// runRecord is what bin/lib/retro_report.py, the Python runner sections.Run replaced, printed for each case
// of runCases, run over this test binary's sections. It was recorded before that file was deleted, so
// nothing records it again.
const runRecord = "../../internal/sections/testdata/run.json"

// The test-only retro sections, which sections.Run runs by their markers' names.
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

// If sections.Run stops matching retro_report.py over the same sections (a failing section stops
// the run, the names run out of order, a marker with no section or a failing exit prints another
// error line, a panic is not recovered so the sections after it do not run, or the panic's value or
// stack is dropped), this goes red. With every section passing it must exit 0.
func TestRetroSectionsRunMatchesRetroReport(t *testing.T) {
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
			t.Fatalf("%s has no case %s", runRecord, tc.name)
		}
		var out, errs bytes.Buffer
		code := sections.Run(sections.RetroRunner, tc.markers, sections.Input{Args: runArgs, Stdout: &out, Stderr: &errs})
		if code != want.Exit || out.String() != want.Stdout {
			t.Errorf("%s: exit %d, stdout:\n%s\nwant exit %d, stdout:\n%s", tc.name, code, out.String(), want.Exit, want.Stdout)
		}
		before, panicked, found := cutPanic(errs.String())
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
