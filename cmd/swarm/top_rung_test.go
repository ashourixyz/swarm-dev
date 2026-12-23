package main

import (
	"os"
	"path/filepath"
	"testing"
)

// topRungTestFrame is builderModelFrame under escalate_ladder ladder and min_model sonnet.
func topRungTestFrame(dir, log, max, ladder string) []string {
	return append(builderModelFrame(dir, log, max), "SWARMDEV_CFG_escalate_ladder="+ladder, "SWARMDEV_CFG_min_model=sonnet")
}

// If _top-rung exits other than 0 for a builder on or above the ladder's top, 1 below it, off the ladder,
// with no builder or with the ladder off (even with a bad AGENT_NAME_MAX, which it then never reads),
// prints, writes, or takes other than one argument, a row goes red.
func TestTopRungEntry(t *testing.T) {
	dir := t.TempDir()
	log := filepath.Join(dir, "agents.tsv")
	lines := "2026-12-16\tcode\tlo\tclaude\tsonnet\thigh\ts1\n2026-12-16\tcode\tat\tclaude\topus\thigh\ts2\n" +
		"2026-12-16\tcode\thi\tclaude\tfable\thigh\ts3\n2026-12-16\tcode\tun\tclaude\tgpt-9\thigh\ts4\n"
	if err := os.WriteFile(log, []byte(lines), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name, max, ladder string
		args              []string
		code              int
	}{
		{"below the top", "32", "sonnet,opus", []string{"lo"}, 1},
		{"at the top", "32", "sonnet,opus", []string{"at"}, 0},
		{"above the top", "32", "sonnet,opus", []string{"hi"}, 0},
		{"an unranked model", "32", "sonnet,opus", []string{"un"}, 1},
		{"no builder", "32", "sonnet,opus", []string{"none"}, 1},
		{"the ladder empty", "32", "", []string{"at"}, 1},
		{"the ladder empty, a bad AGENT_NAME_MAX", "x", "", []string{"at"}, 1},
		{"a bad AGENT_NAME_MAX", "x", "sonnet,opus", []string{"at"}, exitUsage},
		{"no slug", "32", "sonnet,opus", nil, exitUsage},
		{"two slugs", "32", "sonnet,opus", []string{"at", "hi"}, exitUsage},
	} {
		got := runFixture(t, topRungTestFrame(dir, log, c.max, c.ladder), "", append([]string{"_top-rung"}, c.args...)...)
		if got.code != c.code || got.stdout != "" || (c.code == exitUsage) != (got.stderr != "") || len(got.writes) != 0 {
			t.Errorf("_top-rung, %s: exit %d, stdout %q, stderr %q, writes %q; want exit %d", c.name, got.code, got.stdout, got.stderr, got.writes, c.code)
		}
	}
}
