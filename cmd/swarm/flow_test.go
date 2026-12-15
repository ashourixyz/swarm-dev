package main

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// If a bad flag or date of flow exits with anything but 1 (bash's die; exitUsage is another entry's
// usage code), prints anything on stdout, misses the die file, or says another line, this goes red.
// Each stop comes before flow sets any environment, so the test process's is left as it was. The line
// is written out here, not taken from internal/flow.
func TestFlowEntryStops(t *testing.T) {
	t.Setenv(reportBudgetEnv, reportBudgetOff) // the budget check has its own tests (report_budget_test.go)
	dir := t.TempDir()
	usage := "usage: swarm.sh flow [--since YYYY-MM-DD] [--until YYYY-MM-DD] [--epic <slug>] [--no-cache]"
	for _, args := range [][]string{
		{"--since", "2026-02-30"}, {"--until", "9999-12-31"}, {"--epic", "Bad_Epic"}, {"--since"}, {"--bogus"},
	} {
		die := filepath.Join(dir, "die")
		got := runFixture(t, handoff(die, ""), "", append([]string{"flow"}, args...)...)
		if got.code != 1 || got.stdout != "" || got.stderr != "swarm: "+usage+"\n" || !slices.Equal(got.writes, []string{die}) {
			t.Errorf("flow %q: code %d, stdout %q, stderr %q, writes %q; want 1, nothing, the usage line and the die file",
				args, got.code, got.stdout, got.stderr, got.writes)
		}
		if data, err := os.ReadFile(die); err != nil || string(data) != usage+"\n" {
			t.Errorf("flow %q's die file: %q, %v; want %q", args, data, err, usage+"\n")
		}
		if err := os.Remove(die); err != nil {
			t.Fatal(err)
		}
	}
}
