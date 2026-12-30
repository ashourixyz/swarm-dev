package main

import (
	"os"
	"path/filepath"
	"testing"
)

// roleTestFrame is a frame over dir's board with AGENT_KINDS, AGENT_NAME_MAX and the two settings
// _role reads, escalate_after given as after.
func roleTestFrame(dir, after string) []string {
	return []string{"PATH=/usr/bin", "SWARMDEV_HOME=" + dir, "SWARMDEV_PROJECT=" + dir, "SWARMDEV_BOARD=" + dir + "/docs",
		"SWARMDEV_AGENTS_LOG=" + dir + "/agents.tsv",
		"SWARMDEV_AGENT_KINDS=code docs chore", "SWARMDEV_AGENT_NAME_MAX=32",
		"SWARMDEV_CFG_escalate_after=" + after, "SWARMDEV_CFG_sonnet_share=0"}
}

// If _role printed other than the _role arm and story_role did (the role and exit 0; a refusal as a
// die on stderr, or with --reason bare on stdout, and exit 1), read a setting that is not a whole
// number as 0, took a wrong argument count, lost sonnet_share on the way to an easy story's role, or
// sampled a story that is easy: false, this goes red.
func TestRoleEntry(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "docs", "stories"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "docs", "stories", "e.md"), []byte("---\nattempts: 2\n---\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ easy, share, want string }{{"true", "1", "code-sonnet\n"}, {"true", "0", "code\n"}, {"false", "1", "code\n"}} {
		if err := os.WriteFile(filepath.Join(dir, "docs", "stories", "z.md"), []byte("---\nkind: code\neasy: "+c.easy+"\n---\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		got := runFixture(t, append(roleTestFrame(dir, "2"), "SWARMDEV_CFG_sonnet_share="+c.share), "", "_role", "z")
		if got.code != 0 || got.stdout != c.want || got.stderr != "" {
			t.Errorf("easy: %s with sonnet_share %s: exit %d, stdout %q, stderr %q; want 0, %q", c.easy, c.share, got.code, got.stdout, got.stderr, c.want)
		}
	}
	gone := "no story " + dir + "/docs/stories/gone.md"
	for _, c := range []struct {
		after          string
		args           []string
		code           int
		stdout, stderr string
	}{
		{"2", []string{"_role", "e"}, 0, "escalate\n", ""},
		{"0", []string{"_role", "--reason", "e"}, 0, "code\n", ""},
		{"2", []string{"_role", "gone"}, 1, "", "swarm: " + gone + "\n"},
		{"2", []string{"_role", "--reason", "gone"}, 1, gone + "\n", ""},
		{"x", []string{"_role", "e"}, 1, "", "swarm: _role: escalate_after is \"x\", not a whole number\n"},
	} {
		got := runFixture(t, roleTestFrame(dir, c.after), "", c.args...)
		if got.code != c.code || got.stdout != c.stdout || got.stderr != c.stderr || len(got.writes) != 0 {
			t.Errorf("%q with escalate_after %s: exit %d, stdout %q, stderr %q, writes %q; want exit %d, stdout %q, stderr %q",
				c.args, c.after, got.code, got.stdout, got.stderr, got.writes, c.code, c.stdout, c.stderr)
		}
	}
	for _, args := range [][]string{{"_role"}, {"_role", "--reason"}, {"_role", "a", "b"}} {
		if got := runFixture(t, roleTestFrame(dir, "2"), "", args...); got.code != exitUsage || got.stderr == "" {
			t.Errorf("%q: exit %d, stderr %q; want exit %d and one line", args, got.code, got.stderr, exitUsage)
		}
	}
}
