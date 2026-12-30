package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/sections"
)

// runRecord is what bin/lib/retro_report.py, the Python runner the entry replaced, printed for each case
// of runCases, run over this test binary's sections. It was recorded before that file was deleted, so
// nothing records it again.
const runRecord = "../../internal/sections/testdata/run.json"

// The test-only retro sections, which the entry runs by their markers.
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
