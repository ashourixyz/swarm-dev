package main

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

// If _outcomes-rows runs with the wrong number of arguments, runs on with SWARM_ESCALATE_MODEL
// unset (where outcomes_rows.py raised KeyError), exits 0 on a missing agents.tsv, or prints a row
// there, this goes red. The rows themselves are internal/outcomesrows' tests and the differential
// run's (tests/diff_fixtures_outcomes_rows.sh), against the Python it replaces.
func TestOutcomesRowsEntryEdges(t *testing.T) {
	dir := t.TempDir()
	args := []string{filepath.Join(dir, "agents.tsv"), filepath.Join(dir, "events.tsv"), "0000-00-00",
		filepath.Join(dir, "projects"), "code", filepath.Join(dir, "sessions")}
	t.Setenv("SWARM_ESCALATE_MODEL", "fable")
	for _, n := range []int{0, 5, 7} {
		given := append(args[:min(n, len(args)):min(n, len(args))], make([]string, max(0, n-len(args)))...)
		got := runFixture(t, handoff("", ""), "", append([]string{"_outcomes-rows"}, given...)...)
		// Written out here, not taken from outcomesrows.go, so a change there goes red.
		line := "swarm: _outcomes-rows takes <agents> <events> <since> <projects> <roles> <archive>, and was given " +
			strconv.Itoa(n) + " argument(s)\n"
		if got.code != exitUsage || got.stdout != "" || got.stderr != line {
			t.Errorf("_outcomes-rows with %d arguments: code %d, stdout %q, stderr %q; want %d, nothing, %q", n,
				got.code, got.stdout, got.stderr, exitUsage, line)
		}
	}
	got := runFixture(t, handoff("", ""), "", append([]string{"_outcomes-rows"}, args...)...)
	if got.code != outcomesRowsFailed || got.stdout != "" || got.stderr == "" {
		t.Errorf("_outcomes-rows with no agents.tsv: code %d, stdout %q, stderr %q; want %d, nothing, a line", got.code,
			got.stdout, got.stderr, outcomesRowsFailed)
	}
	if err := os.WriteFile(args[0], []byte("2026-11-01\tcode\tx\tclaude\topus\thigh\t-\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Unsetenv("SWARM_ESCALATE_MODEL"); err != nil {
		t.Fatal(err)
	}
	got = runFixture(t, handoff("", ""), "", append([]string{"_outcomes-rows"}, args...)...)
	line := "swarm: _outcomes-rows: SWARM_ESCALATE_MODEL is not set\n"
	if got.code != outcomesRowsFailed || got.stdout != "" || got.stderr != line {
		t.Errorf("_outcomes-rows with SWARM_ESCALATE_MODEL unset: code %d, stdout %q, stderr %q; want %d, nothing, %q",
			got.code, got.stdout, got.stderr, outcomesRowsFailed, line)
	}
}
