package main

import (
	"testing"
)

// If a bad flag or date of flow exits with anything but 1 (bash's die; exitUsage is another entry's
// usage code), prints anything on stdout, keeps no die line, or says another line, this goes red.
// Each stop comes before flow sets any environment, so the test process's is left as it was. The line
// is written out here, not taken from internal/flow.
func TestFlowEntryStops(t *testing.T) {
	t.Setenv(reportBudgetEnv, reportBudgetOff) // the budget check has its own tests (report_budget_test.go)
	usage := "usage: swarm.sh flow [--since YYYY-MM-DD] [--until YYYY-MM-DD] [--epic <slug>] [--no-cache]"
	for _, args := range [][]string{
		{"--since", "2026-02-30"}, {"--until", "9999-12-31"}, {"--epic", "Bad_Epic"}, {"--since"}, {"--bogus"},
	} {
		got := runFixture(t, handoff(), "", append([]string{"flow"}, args...)...)
		if got.code != 1 || got.stdout != "" || got.stderr != "swarm: "+usage+"\n" || got.die != usage {
			t.Errorf("flow %q: code %d, stdout %q, stderr %q, kept %q; want 1, nothing, the usage line, and it kept",
				args, got.code, got.stdout, got.stderr, got.die)
		}
	}
}
