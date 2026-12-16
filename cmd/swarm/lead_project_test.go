package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// If _lead-project stops printing the project on its own line with exit 0, prints anything or exits 0
// for a session that is no lead's, writes a file, or takes the wrong number of arguments: this goes
// red. It runs with no frame, as the hook's wrapper runs it.
func TestLeadProject(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_CEILING_DIRECTORIES", root)
	t.Setenv("GIT_DIR", "")
	if err := os.Unsetenv("GIT_DIR"); err != nil {
		t.Fatal(err)
	}
	proj := root + "/proj"
	if err := os.MkdirAll(proj+"/.claude/swarm", 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(proj+"/.claude/swarm/config", nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if got := runFixture(t, nil, "", "_lead-project", proj+"/.claude", "", "", ""); got.code != 0 || got.stdout != proj+"\n" ||
		got.stderr != "" || len(got.writes) != 0 {
		t.Errorf("_lead-project in the lead's session: code %d, stdout %q, stderr %q, writes %q; want 0 and %q", got.code, got.stdout, got.stderr, got.writes, proj+"\n")
	}
	for _, args := range [][]string{{proj, "builder-a", "", ""}, {proj, "", "builder-a", ""}, {root, "", "", ""}} {
		if got := runFixture(t, nil, "", append([]string{"_lead-project"}, args...)...); got.code != 1 || got.stdout != "" || got.stderr != "" {
			t.Errorf("_lead-project %q: code %d, stdout %q, stderr %q; want 1 and nothing", args, got.code, got.stdout, got.stderr)
		}
	}
	for _, args := range [][]string{nil, {proj, "", ""}, {proj, "", "", "", ""}} {
		got := runFixture(t, nil, "", append([]string{"_lead-project"}, args...)...)
		if got.code != exitUsage || !strings.Contains(got.stderr, leadProjectUsage) || got.stdout != "" {
			t.Errorf("_lead-project %q: code %d, stdout %q, stderr %q; want %d and the usage line", args, got.code, got.stdout, got.stderr, exitUsage)
		}
	}
}
