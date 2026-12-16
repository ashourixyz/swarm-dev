package reset

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
)

// resetProject is a temp project, its board in docs/, holding story s1 with the front matter given and
// the state lines given, its escalated block, and the events.tsv given. It gives Deps over it, whose
// lock always takes.
func resetProject(t *testing.T, fm, state []string, events string) (Deps, string) {
	t.Helper()
	dir := t.TempDir()
	write := func(rel, text string) {
		path := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("docs/stories/s1.md", "---\n"+strings.Join(append(fm, ""), "\n")+"---\n\n# s1\n")
	if len(state) > 0 {
		write(".swarm/board-state/stories/s1", strings.Join(append(state, ""), "\n"))
	}
	write(".swarm/escalated/s1", "the escalated block\n")
	write(".swarm/events.tsv", events)
	lock := func(string, time.Duration) (func() error, error) { return func() error { return nil }, nil }
	r := frontmatter.Reader{Store: store.Files{}, Board: filepath.Join(dir, "docs"), ProjectDir: dir}
	return Deps{Writer: frontmatter.Writer{Reader: r, Lock: lock, CheckKeys: true}, EventsLog: filepath.Join(dir, ".swarm/events.tsv")}, dir
}

// resetState is s1's state file now, "" when there is none.
func resetState(t *testing.T, dir string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, ".swarm/board-state/stories/s1"))
	if os.IsNotExist(err) {
		return ""
	}
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// resetBlock reports whether s1's escalated block is still there.
func resetBlock(t *testing.T, dir string) bool {
	t.Helper()
	_, err := os.Stat(filepath.Join(dir, ".swarm/escalated/s1"))
	return err == nil
}

const resetEarlier = "2026-12-01T10:00:00Z\treset\ts1\t-\tok (first scope)\n"

// Each case is one reset_story path. If a held reset dropped attempts:, if a held story's earlier reset
// refused it, if kind went back while the lead's own kind stood or stayed lead while it said lead, if
// NoKindLine left a kind: line, or if the block stayed, a case goes red on its line or its state.
func TestReset(t *testing.T) {
	for _, tc := range []struct {
		name, events, line, state string
		fm, st                    []string
	}{
		{name: "attempts alone", fm: []string{"status: ready"}, st: []string{"attempts: 2", "attempts@base:"},
			line: "reset: s1 (kind: none, so code; no attempts:)"},
		{name: "escalated from docs", fm: []string{"status: ready", "kind: docs"},
			st:   []string{"kind: lead", "kind@base: docs", "escalated_from: docs", "escalated_from@base:", "attempts: 3", "attempts@base:"},
			line: "reset: s1 (kind: docs; no attempts:)"},
		{name: "escalated with no kind line", fm: []string{"status: ready"},
			st:   []string{"kind: lead", "kind@base:", "escalated_from: " + NoKindLine, "escalated_from@base:"},
			line: "reset: s1 (kind: none, so code; no attempts:)"},
		{name: "kind the lead re-scoped stays", fm: []string{"status: ready"},
			st:    []string{"kind: docs", "kind@base:", "escalated_from: code", "escalated_from@base:"},
			line:  "reset: s1 (kind: docs; no attempts:)",
			state: "kind: docs\nkind@base:\n"},
		{name: "held keeps attempts after an earlier reset", fm: []string{"status: ready"}, events: resetEarlier,
			st:    []string{"attempts: 2", "attempts@base:", "held_for: top-rung", "held_for@base:"},
			line:  "reset: s1 (kind: none, so code; the top-rung hold is lifted, attempts: as it was)",
			state: "attempts: 2\nattempts@base:\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d, dir := resetProject(t, tc.fm, tc.st, tc.events)
			line, err := Reset(d, "s1", "re-scoped")
			if err != nil {
				t.Fatalf("Reset: %v", err)
			}
			if line != tc.line {
				t.Errorf("line = %q, want %q", line, tc.line)
			}
			if got := resetState(t, dir); got != tc.state {
				t.Errorf("state file = %q, want %q", got, tc.state)
			}
			if resetBlock(t, dir) {
				t.Error("the escalated block is still there")
			}
		})
	}
}

// A held reset is not the story's one reset: it keeps attempts:. If Reset cleared attempts: for a held
// story, this goes red.
func TestResetHeldKeepsAttempts(t *testing.T) {
	d, dir := resetProject(t, []string{"status: ready"}, []string{"attempts: 2", "attempts@base:", "held_for: paused", "held_for@base:"}, "")
	if _, err := Reset(d, "s1", "lifted"); err != nil {
		t.Fatalf("Reset: %v", err)
	}
	if got := resetState(t, dir); !strings.Contains(got, "attempts: 2\n") {
		t.Errorf("state file = %q, want attempts: 2 kept", got)
	}
}

// A story not held is reset at most once: an ok reset line for it refuses a second, and nothing is
// written. A failed reset line does not count. If Reset allowed the second, this goes red.
func TestResetRefusesSecond(t *testing.T) {
	events := "2026-11-30T10:00:00Z\treset\ts1\t-\tfailed (no story)\n" + resetEarlier
	d, dir := resetProject(t, []string{"status: ready"}, []string{"attempts: 1", "attempts@base:"}, events)
	_, err := Reset(d, "s1", "again")
	want := "reset: s1 was reset already, at 2026-12-01T10:00:00Z (events.tsv); a story is reset at most once, so drop it: swarm.sh drop s1 <reason>"
	if err == nil || err.Error() != want {
		t.Fatalf("Reset err = %v, want %q", err, want)
	}
	if got := resetState(t, dir); got != "attempts: 1\nattempts@base:\n" {
		t.Errorf("state file = %q, want it as it was", got)
	}
	if !resetBlock(t, dir) {
		t.Error("the escalated block went on a refused reset")
	}
}

// Each refusal gives bash's die text and writes nothing.
func TestResetRefuses(t *testing.T) {
	for _, tc := range []struct {
		name, slug, reason, want string
		st                       []string
	}{
		{"no slug", "", "why", "reset: <slug> is missing: swarm.sh reset <slug> <reason>", []string{"attempts: 1"}},
		{"blank reason", "s1", " \t", "reset: <reason> is missing: swarm.sh reset s1 <reason>", []string{"attempts: 1"}},
		{"bad slug", "S1", "why", "reset: bad slug 'S1'", []string{"attempts: 1"}},
		{"nothing to reset", "s1", "why", "reset: s1 has neither attempts: nor escalated_from:, so there is nothing to reset", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d, dir := resetProject(t, []string{"status: ready"}, tc.st, "")
			before := resetState(t, dir)
			_, err := Reset(d, tc.slug, tc.reason)
			if err == nil || err.Error() != tc.want {
				t.Fatalf("Reset err = %v, want %q", err, tc.want)
			}
			if got := resetState(t, dir); got != before {
				t.Errorf("state file = %q, want %q", got, before)
			}
		})
	}
	d, dir := resetProject(t, []string{"status: ready"}, nil, "")
	if _, err := Reset(d, "s2", "why"); err == nil || err.Error() != "reset: no story "+filepath.Join(dir, "docs/stories/s2.md") {
		t.Errorf("Reset of a missing story err = %v", err)
	}
}
