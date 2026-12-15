package main

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// If a stop of outcomes exits with anything but 1 (bash's die; exitUsage is another entry's usage
// code), prints a row, misses the die file, or the no-agents stop names another path than the frame's
// agents log, this goes red. The lines are written out here, not taken from internal/outcomes.
func TestOutcomesEntryStops(t *testing.T) {
	t.Setenv(reportBudgetEnv, reportBudgetOff) // the budget check has its own tests (report_budget_test.go)
	dir := t.TempDir()
	agents := filepath.Join(dir, "agents.tsv")
	frame := func(die string) []string { return append(handoff(die, ""), "SWARMDEV_AGENTS_LOG="+agents) }
	usage := "usage: swarm.sh outcomes [--since YYYY-MM-DD]"
	for _, c := range []struct {
		args []string
		line string
	}{
		{[]string{"stray"}, usage},
		{[]string{"--since"}, usage},
		{[]string{"--since", "11/20/2026"}, usage},
		{nil, "no agents recorded yet in " + agents},
		{[]string{"--since", "2026-11-20"}, "no agents recorded yet in " + agents},
	} {
		die := filepath.Join(dir, "die")
		got := runFixture(t, frame(die), "", append([]string{"outcomes"}, c.args...)...)
		if got.code != 1 || got.stdout != "" || got.stderr != "swarm: "+c.line+"\n" || !slices.Equal(got.writes, []string{die}) {
			t.Errorf("outcomes %q: code %d, stdout %q, stderr %q, writes %q; want 1, nothing, %q and the die file",
				c.args, got.code, got.stdout, got.stderr, got.writes, "swarm: "+c.line+"\n")
		}
		if data, err := os.ReadFile(die); err != nil || string(data) != c.line+"\n" {
			t.Errorf("outcomes %q's die file: %q, %v; want %q", c.args, data, err, c.line+"\n")
		}
		if err := os.Remove(die); err != nil {
			t.Fatal(err)
		}
	}
}
