package touchesrows

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// rowsBoard writes the clash check's board under a new folder: story me (epic e1, which depends on
// parent) and one story for each way another story is or is not a row, with state files for held
// (its held_by:) and statefirst (its status:). It gives the folders Rows reads.
func rowsBoard(t *testing.T) Board {
	t.Helper()
	d := t.TempDir()
	b := Board{Stories: d + "/board/stories", State: d + "/.swarm/board-state/stories", Project: d, Repos: d + "/repos"}
	write := func(path, text string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	story := func(slug string, lines ...string) {
		write(b.Stories+"/"+slug+".md", "---\n"+strings.Join(lines, "\n")+"\n---\n\n# "+slug+"\n")
	}
	story("me", "status: ready", "epic: e1", "depends_on: [parent]", "touches: [bin/a.sh:f, docs/port/names.tsv:row x, x.sh]")
	story("parent", "status: review", "epic: e2", "touches: [bin/a.sh:f]")
	story("child", "status: ready", "epic: e2", "depends_on: [me]", "touches: [bin/a.sh:f]")
	story("same", "status: ready", "epic: e1", "touches: [bin/a.sh:f]")
	story("held", "status: review", "epic: e2", "touches: [x.sh]")
	write(b.State+"/held", "held_by: other\n")
	story("rev", "status: review", "epic: e2", "touches: [bin/a.sh:f check, bin/a.sh:g]")
	story("rev-b", "status: ready", "epic: e2", "touches: [x.sh]")
	story("list", "status: ready", "epic: e2", "touches: [docs/port/names.tsv:row x]")
	story("noepic", "status: ready", "touches: [bin/a.sh:f one, bin/a.sh:f two, bin/a.sh:f one]")
	story("nostatus", "epic: e3", "touches: [x.sh]")
	story("statefirst", "status: ready", "epic: e2", "touches: [x.sh]")
	write(b.State+"/statefirst", "status: review\n")
	story("other", "status: ready", "epic: e2", "touches: [r: x.sh]")
	write(b.Stories+"/README.md", "# the board\n")
	return b
}

// The rows bash's touches_rows printed for me on this board, through touches_rows.py's main mode,
// recorded on 2026-12-06. me then touched bin/a.sh:f run, and touches bin/a.sh:f since the part rule
// compares whole parts (2026-12-07), so rev and noepic still clash with it; no row changed. If Rows stops leaving out a parent, a child or a story of me's own epic, a
// row for it appears. If it ignores held_by:, held reads review. If it stops reading status: from the
// state file first, statefirst reads ready. If it clashes on a list file, list appears. If it sorts by
// path, rev-b comes before rev. If it reads README.md as a story, or names an entry twice, or loses
// "none" or "-", the rows change. Each of those goes red here.
func TestRowsAsBashRecorded(t *testing.T) {
	want := []string{
		"held\te2\theld\tx.sh",
		"noepic\tnone\tready\tbin/a.sh:f one, bin/a.sh:f two",
		"nostatus\te3\t-\tx.sh",
		"rev\te2\treview\tbin/a.sh:f check",
		"rev-b\te2\tready\tx.sh",
		"statefirst\te2\treview\tx.sh",
	}
	rows, err := Rows(store.Files{}, rowsBoard(t), "me")
	if err != nil {
		t.Fatalf("Rows: %v", err)
	}
	got := make([]string, len(rows))
	for i, r := range rows {
		got[i] = strings.Join([]string{r.Slug, r.Epic, r.Status, strings.Join(r.Entries, ", ")}, "\t")
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("Rows for me:\n%s\nwant, as bash recorded:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// If Rows stops failing for a slug with no story file (Python's KeyError, exit 1), touches_overlap
// reads an empty board as no clash and lets the story start; this goes red.
func TestRowsNoSuchStory(t *testing.T) {
	_, err := Rows(store.Files{}, rowsBoard(t), "nosuch")
	var missing StoryMissing
	if !errors.As(err, &missing) || missing.Slug != "nosuch" {
		t.Errorf("Rows for a slug with no story: error %v, want StoryMissing for nosuch", err)
	}
}
