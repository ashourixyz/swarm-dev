package main

import (
	"path/filepath"
	"testing"
)

// If a stop of outcomes exits with anything but 1 (bash's die; exitUsage is another entry's usage
// code), prints a row, keeps no die line, or the no-agents stop names another path than the frame's
// agents log, this goes red. The lines are written out here, not taken from internal/outcomes.
func TestOutcomesEntryStops(t *testing.T) {
	t.Setenv(reportBudgetEnv, reportBudgetOff) // the budget check has its own tests (report_budget_test.go)
	dir := t.TempDir()
	agents := filepath.Join(dir, "agents.tsv")
	frame := append(handoff(), "SWARMDEV_AGENTS_LOG="+agents)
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
		got := runFixture(t, frame, "", append([]string{"outcomes"}, c.args...)...)
		if got.code != 1 || got.stdout != "" || got.stderr != "swarm: "+c.line+"\n" || got.die != c.line {
			t.Errorf("outcomes %q: code %d, stdout %q, stderr %q, kept %q; want 1, nothing, %q and the line kept",
				c.args, got.code, got.stdout, got.stderr, got.die, "swarm: "+c.line+"\n")
		}
	}
}
