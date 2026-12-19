package main

import (
	"os"
	"path/filepath"
	"testing"
)

// builderStateFrame is a frame whose STATE_DIR is state, AGENT_NAME_MAX 32, with extra on top.
func builderStateFrame(dir, state string, extra ...string) []string {
	return append([]string{"SWARMDEV_HOME=" + dir, "SWARMDEV_PROJECT=" + dir,
		"SWARMDEV_BOARD=" + dir + "/docs", "SWARMDEV_DIE_FILE=", "SWARMDEV_FIELDS_FILE=",
		"SWARMDEV_STATE_DIR=" + state, "SWARMDEV_AGENT_NAME_MAX=32"}, extra...)
}

// TestBuilderStateEntry holds _builder-state's reads: outside herdr none; inside, under _next-reads,
// the list in SWARM_REPORT_AGENTS_FILE (open for the builder in an own pane) and unknown for the
// arm's failed list (an empty name). The slug is cut as agent_name cuts it, so Story-S matches
// story-s. With herdr read in place of the arm's list, the arm's open case goes red.
func TestBuilderStateEntry(t *testing.T) {
	dir := t.TempDir()
	state := filepath.Join(dir, "state")
	list := filepath.Join(dir, "agents.json")
	if err := os.MkdirAll(state, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(state, "t-tab"), []byte("w1:p1 story-s\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(list, []byte(`{"result":{"agents":[{"name":"story-s","pane_id":"w1:p1"}]}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	arm := nextArmsAgentsEnv + "="
	for _, c := range []struct {
		name  string
		extra []string
		want  string
	}{
		{"outside herdr", []string{arm + list}, "none\n"},
		{"the arm's list", []string{"HERDR_ENV=1", arm + list}, "open\n"},
		{"the arm's failed list", []string{"HERDR_ENV=1", arm}, "unknown\n"},
	} {
		got := runFixture(t, builderStateFrame(dir, state, c.extra...), "", "_builder-state", "Story-S")
		if got.code != 0 || got.stdout != c.want || got.stderr != "" || len(got.writes) != 0 {
			t.Errorf("%s: exit %d, stdout %q, stderr %q, writes %q; want exit 0 and %q", c.name, got.code, got.stdout,
				got.stderr, got.writes, c.want)
		}
	}
	for _, args := range [][]string{{"_builder-state"}, {"_builder-state", "a", "b"}} {
		if got := runFixture(t, builderStateFrame(dir, state), "", args...); got.code != exitUsage || got.stderr == "" {
			t.Errorf("%q: exit %d, stderr %q; want exit %d and one line", args, got.code, got.stderr, exitUsage)
		}
	}
}
