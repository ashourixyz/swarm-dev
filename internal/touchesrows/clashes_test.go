package touchesrows

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// writeStory writes a story file of front-matter lines under dir.
func writeStory(t *testing.T, dir, slug string, lines ...string) {
	t.Helper()
	text := "---\n"
	for _, l := range lines {
		text += l + "\n"
	}
	if err := os.WriteFile(filepath.Join(dir, slug+".md"), []byte(text+"---\n\n# "+slug+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

// If Clashes stops listing a clashing story of me's own epic, stack_on_clash never stacks inside an
// epic; if it lists me's depends_on parent, a child its stacked_on: names, or a story that waits on
// me, a stacked story waits on its own parent; if it drops held, a held child reads as stackable.
// Each goes red here.
func TestClashesListsEveryEpicButLinkedStories(t *testing.T) {
	root := t.TempDir()
	stories, state := filepath.Join(root, "stories"), filepath.Join(root, "state")
	for _, d := range []string{stories, state} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	part := "touches: [lib/a.sh:shared part]"
	writeStory(t, stories, "me", "status: ready", "epic: e", part, "depends_on: [dep]")
	writeStory(t, stories, "same-epic", "status: review", "epic: e", part)
	writeStory(t, stories, "other-epic", "status: ready", "epic: f", part)
	writeStory(t, stories, "held", "status: blocked", "held_by: x", part)
	writeStory(t, stories, "nostatus", part)
	writeStory(t, stories, "dep", "status: review", part)
	writeStory(t, stories, "child", "status: ready", part, "depends_on: [me]")
	writeStory(t, stories, "stacked", "status: ready", part)
	writeStory(t, stories, "elsewhere", "status: review", "touches: [lib/a.sh:other]")
	writeStory(t, stories, "README", part)
	// stacked waits on me through its state file's stacked_on:, as build_story writes it.
	if err := os.WriteFile(filepath.Join(state, "stacked"), []byte("stacked_on: me\nstacked_on@base:\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	b := Board{Stories: stories, State: state, Project: root, Repos: root}
	rows, err := Clashes(store.Files{}, b, "me")
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, r := range rows {
		got = append(got, r.Slug+" "+r.Status)
	}
	want := []string{"held held", "nostatus -", "other-epic ready", "same-epic review"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Clashes = %v, want %v", got, want)
	}
	// Rows, the --strict check's rows, reads stacked_on: the same way, and still leaves out me's own epic.
	rows, err = Rows(store.Files{}, b, "me")
	if err != nil {
		t.Fatal(err)
	}
	got = nil
	for _, r := range rows {
		got = append(got, r.Slug)
	}
	if want := []string{"held", "nostatus", "other-epic"}; !reflect.DeepEqual(got, want) {
		t.Errorf("Rows = %v, want %v", got, want)
	}
	if _, err := Clashes(store.Files{}, b, "gone"); !errors.As(err, new(StoryMissing)) {
		t.Errorf("Clashes of a story not on the board: err = %v, want StoryMissing", err)
	}
}
