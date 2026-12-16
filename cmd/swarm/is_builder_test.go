package main

import (
	"os"
	"path/filepath"
	"testing"
)

// isBuilderFrame is a frame whose AGENTS_LOG is log and whose BUILDER_ROLES are bin/swarm.sh's.
func isBuilderFrame(dir, log string) []string {
	return []string{"PATH=/usr/bin", "SWARMDEV_HOME=" + dir, "SWARMDEV_PROJECT=" + dir, "SWARMDEV_BOARD=" + dir + "/docs",
		"SWARMDEV_DIE_FILE=", "SWARMDEV_FIELDS_FILE=", "SWARMDEV_AGENTS_LOG=" + log,
		"SWARMDEV_BUILDER_ROLES=code code-risky code-sonnet docs chore escalate verify"}
}

// If _is-builder exits other than bash's is_builder did (0 for a builder's newest line, 1 for a critic,
// a name with no line or no agents.tsv, 2 for a wrong argument count), prints anything on a good call
// or writes a file, this goes red.
func TestIsBuilderEntry(t *testing.T) {
	dir := t.TempDir()
	log := filepath.Join(dir, "agents.tsv")
	lines := "2026-12-15\tcritic\tb\tclaude\topus\thigh\ts1\n" +
		"2026-12-15\tcritic\tc\tclaude\topus\thigh\ts2\n" +
		"2026-12-16\tcode\tb\tclaude\topus\thigh\ts3\n"
	if err := os.WriteFile(log, []byte(lines), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		log, name string
		want      int
	}{
		{log, "b", 0},
		{log, "c", isBuilderNo},
		{log, "none", isBuilderNo},
		{filepath.Join(dir, "missing.tsv"), "b", isBuilderNo},
	} {
		got := runFixture(t, isBuilderFrame(dir, c.log), "", "_is-builder", c.name)
		if got.code != c.want || got.stdout != "" || got.stderr != "" || len(got.writes) != 0 {
			t.Errorf("_is-builder %s over %s: exit %d, stdout %q, stderr %q, writes %q; want exit %d and nothing else",
				c.name, c.log, got.code, got.stdout, got.stderr, got.writes, c.want)
		}
	}
	for _, args := range [][]string{{"_is-builder"}, {"_is-builder", "b", "c"}} {
		if got := runFixture(t, isBuilderFrame(dir, log), "", args...); got.code != exitUsage || got.stderr == "" {
			t.Errorf("%q: exit %d, stderr %q; want exit %d and one line", args, got.code, got.stderr, exitUsage)
		}
	}
}
