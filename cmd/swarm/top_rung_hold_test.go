package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// _top-rung-hold takes <slug> <findings> <round>, as the arm's ${1:?slug}, ${2:?findings} and ${3:?round}
// did: any other count, or one empty, exits exitUsage with one line and writes nothing. If the entry took
// the wrong count, or let an empty one through to the hold, a row goes red.
func TestTopRungHoldUsage(t *testing.T) {
	for _, args := range [][]string{nil, {"s1", "f.md"}, {"s1", "f.md", "2", "x"}, {"", "f.md", "2"}, {"s1", "", "2"}, {"s1", "f.md", ""}} {
		got := runFixture(t, handoff("", ""), "", append([]string{topRungHoldName}, args...)...)
		if got.code != exitUsage || !strings.Contains(got.stderr, topRungHoldUsage) || got.stdout != "" || len(got.writes) != 0 {
			t.Errorf("_top-rung-hold %q: code %d, stdout %q, stderr %q, writes %v; want %d and the usage line only",
				args, got.code, got.stdout, got.stderr, got.writes, exitUsage)
		}
	}
}

// Over the frame: a story held already is refused with the already die and exit 1, its step lock freed;
// a frame AGENT_NAME_MAX that is no whole number dies before any lock is taken. If the entry exited 0 on
// a die, kept the lock, or took it with a bad frame, a row goes red.
func TestTopRungHoldEntry(t *testing.T) {
	for _, c := range []struct{ name, max, die string }{
		{"held already", "32", "swarm: tell: s1 was not told: it is held for the lead already (escalated_from:); the lead decides it\n"},
		{"a bad AGENT_NAME_MAX", "x", "swarm: _top-rung-hold: the frame's AGENT_NAME_MAX is \"x\", not a whole number\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.MkdirAll(filepath.Join(dir, "docs", "stories"), 0o755); err != nil {
				t.Fatal(err)
			}
			story := "---\nstatus: ready\nkind: lead\nescalated_from: code\n---\n"
			if err := os.WriteFile(filepath.Join(dir, "docs", "stories", "s1.md"), []byte(story), 0o644); err != nil {
				t.Fatal(err)
			}
			got := runFixture(t, builderModelFrame(dir, filepath.Join(dir, "agents.tsv"), c.max), "", topRungHoldName, "s1", "f.md", "2")
			if got.code != topRungHoldFailed || got.stderr != c.die || got.stdout != "" {
				t.Errorf("exit %d, stdout %q, stderr %q; want %d and %q", got.code, got.stdout, got.stderr, topRungHoldFailed, c.die)
			}
			if _, err := os.Stat(filepath.Join(dir, ".swarm", "locks")); c.max == "x" && err == nil {
				t.Error("a lock folder was made under a bad frame; want none")
			}
			if _, err := os.Stat(filepath.Join(dir, ".swarm", "locks", "step-up-s1")); err == nil {
				t.Error("the step lock is still there; want it freed")
			}
		})
	}
}
