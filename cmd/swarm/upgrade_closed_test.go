package main

import (
	"os"
	"path/filepath"
	"testing"
)

// upgradeClosedScene writes a run's files: agents a (alive) and b (its session gone), and a tab record
// of m, a pane herdr no longer lists. It returns the entry's arguments, Claude Code's list given as
// claude ("-" for unread).
func upgradeClosedScene(t *testing.T, claude string) []string {
	t.Helper()
	d := t.TempDir()
	files := map[string]string{
		"agents.tsv": "2026-12-09\tcode\ta\tclaude\tsonnet\thigh\tsa\n2026-12-09\tcode\tb\tclaude\tsonnet\thigh\tsb\n" +
			"2026-12-09\tcode\tm\tclaude\tsonnet\thigh\tsm\n",
		"list":       "a\tw:a\tcode\told\nb\tw:b\tcode\told\n",
		"herdr.json": `{"result":{"agents":[{"name":"a","pane_id":"w:a"},{"name":"b","pane_id":"w:b"}]}}`,
		"state/e":    "w:a a\nw:b b\nw:m m\n",
	}
	if claude != upgradeClosedNone {
		files["claude.json"] = claude
		claude = filepath.Join(d, "claude.json")
	}
	for rel, text := range files {
		p := filepath.Join(d, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return []string{"_upgrade-closed", filepath.Join(d, "agents.tsv"), filepath.Join(d, "resume"), filepath.Join(d, "state"),
		filepath.Join(d, "list"), filepath.Join(d, "herdr.json"), claude, "", "w:lead", "conduct-backlog-x"}
}

// If _upgrade-closed dropped a column or a line end, read a - as a file, printed a gone session when
// Claude Code's list was unread or no list, or exited 0 for a list that is no list, a row goes red.
// Each run writes no file.
func TestUpgradeClosedPrintsTheClosed(t *testing.T) {
	for _, c := range []struct {
		name, claude, want string
		code               int
	}{
		{"b's session gone, m's pane closed", `[{"sessionId":"sa","status":"idle"}]`, "b\tcode\tw:b\tsb\nm\tcode\tw:m\tsm\n", 0},
		{"Claude Code's list unread", upgradeClosedNone, "m\tcode\tw:m\tsm\n", 0},
		{"Claude Code's list no list", `{}`, "m\tcode\tw:m\tsm\n", upgradeClosedUnread},
	} {
		got := runFixture(t, handoff("", ""), "", upgradeClosedScene(t, c.claude)...)
		if got.code != c.code || got.stdout != c.want || got.stderr != "" || len(got.writes) != 0 {
			t.Errorf("%s: code %d, stdout %q, stderr %q, writes %v; want %d and %q",
				c.name, got.code, got.stdout, got.stderr, got.writes, c.code, c.want)
		}
	}
}

// If _upgrade-closed took another number of arguments, or ran on a list it cannot read, a row goes red.
func TestUpgradeClosedRefuses(t *testing.T) {
	args := upgradeClosedScene(t, upgradeClosedNone)
	if got := runFixture(t, handoff("", ""), "", args[:4]...); got.code != exitUsage || got.stdout != "" {
		t.Errorf("three arguments: code %d, stdout %q; want %d and nothing", got.code, got.stdout, exitUsage)
	}
	args[4] += ".none"
	if got := runFixture(t, handoff("", ""), "", args...); got.code != 1 || got.stdout != "" || got.stderr == "" {
		t.Errorf("no list file: code %d, stdout %q, stderr %q; want 1, nothing and a line", got.code, got.stdout, got.stderr)
	}
}
