package main

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// If _outcomes-join runs with the wrong number of arguments, runs on with SWARM_META, SWARM_ROWS or
// the reviewer list unset (where outcomes_join.py raises KeyError), or exits 0 there, this goes red.
// The join itself is internal/outcomesjoin's table and the differential run's
// (tests/diff_fixtures_outcomes_join.sh), against the Python it replaces.
func TestOutcomesJoinEntryEdges(t *testing.T) {
	dir := t.TempDir()
	args := []string{filepath.Join(dir, "findings.tsv"), filepath.Join(dir, "docs"), filepath.Join(dir, "events.tsv")}
	for _, n := range []int{0, 2, 4} {
		given := append(args[:min(n, len(args))], make([]string, max(0, n-len(args)))...)
		got := runFixture(t, handoff("", ""), "", append([]string{"_outcomes-join"}, given...)...)
		// Written out here, not taken from outcomesjoin.go, so a change there goes red.
		line := "swarm: _outcomes-join takes <findings> <board> <events>, and was given " + strconv.Itoa(n) + " argument(s)\n"
		if got.code != exitUsage || got.stdout != "" || got.stderr != line {
			t.Errorf("_outcomes-join with %d arguments: code %d, stdout %q, stderr %q; want %d, nothing, %q", n,
				got.code, got.stdout, got.stderr, exitUsage, line)
		}
	}
	for _, c := range []struct {
		unset, line string
	}{
		{"SWARM_META", "swarm: _outcomes-join: SWARM_META is not set\n"},
		{"SWARM_ROWS", "swarm: _outcomes-join: SWARM_ROWS is not set\n"},
		{"SWARM_FINDING_REVIEWERS", "swarm: _outcomes-join: SWARM_FINDING_REVIEWERS is not set; the findings readers need the reviewer list\n"},
	} {
		t.Run(c.unset, func(t *testing.T) {
			for _, k := range []string{"SWARM_META", "SWARM_ROWS", "SWARM_FINDING_REVIEWERS"} {
				t.Setenv(k, "")
			}
			if err := os.Unsetenv(c.unset); err != nil {
				t.Fatal(err)
			}
			got := runFixture(t, handoff("", ""), "", append([]string{"_outcomes-join"}, args...)...)
			if got.code != outcomesJoinFailed || got.stdout != "" || got.stderr != c.line {
				t.Errorf("_outcomes-join with %s unset: code %d, stdout %q, stderr %q; want %d, nothing, %q", c.unset,
					got.code, got.stdout, got.stderr, outcomesJoinFailed, c.line)
			}
			if strings.Count(got.stderr, "\n") != 1 {
				t.Errorf("_outcomes-join with %s unset printed %q, not one line", c.unset, got.stderr)
			}
		})
	}
}
