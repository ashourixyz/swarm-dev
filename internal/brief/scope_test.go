package brief

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// scopeTestLong is c written n times.
func scopeTestLong(n int, c string) string { return strings.Repeat(c, n) }

// scopeTestBoard writes testdata/checklist/record.sh's project under a temp folder and gives its Input:
// epic e, with decisions above and in its Done when; story s of epic e, with a decision in plain text,
// in a fence, in a code span, after an unpaired backtick, in its Done when and after it; story plain,
// with no epic and no decision; story cut, whose one decision is over 1,500 bytes with a 3-byte
// character across byte 1,500; story many of epic big, whose decisions take past 2,000 bytes across
// both files; and story orphan, whose epic file is gone.
// The bash's answers were recorded before the port by record.sh, since deleted. Its text and header are at
// git show v0.49.1:internal/brief/testdata/checklist/record.sh
func scopeTestBoard(t *testing.T) Input {
	t.Helper()
	p := t.TempDir() + "/proj"
	b := p + "/docs"
	lines := func(l ...string) string { return strings.Join(l, "\n") + "\n" }
	files := map[string]string{
		"epics/e.md": lines("---", "status: active", "---", "", "# e", "", "Scope (user, 2026-12-01): only the reader.", "",
			"**Done when:**", "- the epic holds (user, 2026-12-02)"),
		"stories/s.md": lines("---", "status: review", "epic: e", "---", "", "# s", "", "Keep the cap (user, 2026-12-03).", "```",
			"not one (user, 2026-12-04)", "  ```", "span `(user, 2026-12-05)` only", "odd ` tick (user, 2026-12-06)", "",
			"**Done when:**", "- it holds (user, 2026-12-07)", "", "**From review:**", "- after it (user, 2026-12-08)"),
		"stories/plain.md": lines("---", "status: review", "---", "", "# plain", "", "**Done when:**", "- it holds"),
		"stories/cut.md": lines("---", "status: review", "---", "", "# cut", "",
			"(user, 2026-12-09) "+scopeTestLong(1480, "a")+scopeTestLong(10, "€")),
		"epics/big.md": lines("---", "status: active", "---", "", "# big", "", "(user, 2026-12-10) "+scopeTestLong(900, "b"),
			"(user, 2026-12-11) "+scopeTestLong(50, "c"), "(user, 2026-12-12) "+scopeTestLong(900, "d")),
		"stories/many.md": lines("---", "status: review", "epic: big", "---", "", "# many", "",
			"(user, 2026-12-13) "+scopeTestLong(900, "e"), "(user, 2026-12-14) "+scopeTestLong(1100, "f")),
		"stories/orphan.md": lines("---", "status: review", "epic: gone", "---", "", "# orphan", "", "x (user, 2026-12-15)"),
	}
	for name, text := range files {
		f := filepath.Join(b, name)
		if err := os.MkdirAll(filepath.Dir(f), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(f, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return Input{Store: store.Files{}, Project: p, Board: b}
}

// TestChecklist runs `_rule review-checklist` on each of record.sh's cases and checks it prints what bash's
// review_checklist printed. It goes red when a decision in a fence, a code span or the story's Done when
// is counted (epic), when one in the epic's Done when or after an unpaired backtick is not (epic), when
// the cut at 1,500 bytes splits a character (cut), when the decisions past 2,000 bytes are not left out
// with the line naming both files (many), or when a story with no epic, or whose epic is gone, reads one
// (plain, orphan).
func TestChecklist(t *testing.T) {
	in := scopeTestBoard(t)
	r, ok := Lookup(scopeChecklistName)
	if !ok || r.Arity != 1 {
		t.Fatalf("the table holds %s: %v, taking %d arguments", scopeChecklistName, ok, r.Arity)
	}
	for _, c := range []struct{ name, story string }{
		{"none", ""}, {"plain", "plain"}, {"epic", "s"}, {"cut", "cut"}, {"many", "many"}, {"orphan", "orphan"},
	} {
		t.Run(c.name, func(t *testing.T) {
			want, err := os.ReadFile("testdata/checklist/" + c.name + ".txt")
			if err != nil {
				t.Fatal(err)
			}
			story := ""
			if c.story != "" {
				story = in.Board + "/stories/" + c.story + ".md"
			}
			out, warn := r.Text(in, []string{story})
			if out != string(want) || warn != "" {
				t.Errorf("_rule %s %s:\ngot  %q\nwant %q\nwarn %q", scopeChecklistName, c.story, out, want, warn)
			}
		})
	}
}

// TestChecklistMissingStory checks a story file that is not there gives the generic lines alone, as a
// SWARM_STORY whose file is gone did in bash.
func TestChecklistMissingStory(t *testing.T) {
	in := scopeTestBoard(t)
	out, warn := Checklist(in, in.Board+"/stories/nope.md")
	if out != scopeChecklist || warn != "" {
		t.Errorf("got %q, warn %q; want the generic lines alone", out, warn)
	}
}

// TestScope checks `_rule scope` prints SCOPE_RULE's words, which codex's story prompt and the review
// agent's brief both carry.
func TestScope(t *testing.T) {
	r, ok := Lookup(scopeName)
	if !ok || r.Arity != 0 {
		t.Fatalf("the table holds %s: %v, taking %d arguments", scopeName, ok, r.Arity)
	}
	out, warn := r.Text(Input{}, nil)
	want := "A point that only a change to a file outside the touches can fix is out of scope, not a finding. A gap in the PR's own code is a finding, even where the touches and Done when do not name it.\n"
	if out != want || warn != "" {
		t.Errorf("got %q, warn %q; want %q", out, warn, want)
	}
}
