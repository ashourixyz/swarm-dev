package main

import (
	"os"
	"path/filepath"
	"testing"
)

// builderModelFrame is a frame whose AGENTS_LOG is log and whose AGENT_NAME_MAX is max.
func builderModelFrame(dir, log, max string) []string {
	return []string{"PATH=/usr/bin", "SWARMDEV_HOME=" + dir, "SWARMDEV_PROJECT=" + dir, "SWARMDEV_BOARD=" + dir + "/docs",
		"SWARMDEV_DIE_FILE=", "SWARMDEV_FIELDS_FILE=", "SWARMDEV_AGENTS_LOG=" + log, "SWARMDEV_AGENT_NAME_MAX=" + max}
}

// If _builder-model prints other than builder_model's model and a newline (an empty line for none or a
// log it cannot read), exits other than 0, 2 for a wrong argument count or a bad AGENT_NAME_MAX, or
// writes a file, this goes red.
func TestBuilderModelEntry(t *testing.T) {
	dir := t.TempDir()
	log := filepath.Join(dir, "agents.tsv")
	lines := "2026-12-15\tcode\tb\tclaude\tsonnet\thigh\ts1\n2026-12-16\tcode\tb\tclaude\topus\thigh\ts2\n" +
		"2026-12-16\tcritic\tc\tclaude\thaiku\thigh\ts3\n"
	if err := os.WriteFile(log, []byte(lines), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ log, slug, want string }{
		{log, "b", "opus\n"},
		{log, "B", "opus\n"},
		{log, "none", "\n"},
		{filepath.Join(dir, "missing.tsv"), "b", "\n"},
	} {
		got := runFixture(t, builderModelFrame(dir, c.log, "32"), "", "_builder-model", c.slug)
		if got.code != 0 || got.stdout != c.want || got.stderr != "" || len(got.writes) != 0 {
			t.Errorf("_builder-model %s over %s: exit %d, stdout %q, stderr %q, writes %q; want exit 0 and %q",
				c.slug, c.log, got.code, got.stdout, got.stderr, got.writes, c.want)
		}
	}
	for _, c := range []struct {
		max  string
		args []string
	}{{"32", nil}, {"32", []string{"b", "c"}}, {"x", []string{"b"}}, {"-1", []string{"b"}}} {
		got := runFixture(t, builderModelFrame(dir, log, c.max), "", append([]string{"_builder-model"}, c.args...)...)
		if got.code != exitUsage || got.stdout != "" || got.stderr == "" {
			t.Errorf("_builder-model %q with AGENT_NAME_MAX %q: exit %d, stdout %q, stderr %q; want exit %d and one line",
				c.args, c.max, got.code, got.stdout, got.stderr, exitUsage)
		}
	}
	// A limit of 1 cuts the name b to its one byte, which the line for c, not b, lacks.
	if got := runFixture(t, builderModelFrame(dir, log, "1"), "", "_builder-model", "bb"); got.stdout != "opus\n" {
		t.Errorf("_builder-model bb with AGENT_NAME_MAX 1: stdout %q, want the model of b", got.stdout)
	}
}
