package main

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/upgraderound"
)

// upgradeRoundTestCall is a call on the disk whose board is board.
func upgradeRoundTestCall(board string) *call {
	env := []string{"SWARMDEV_HOME=/plugin", "SWARMDEV_PROJECT=" + filepath.Dir(board), "SWARMDEV_BOARD=" + board,
		"SWARMDEV_BUILDER_ROLES=code docs verify"}
	return &call{frame: readFrame(env), store: store.Files{}}
}

// upgradeRoundTestWrite writes each file under board, its folders made.
func upgradeRoundTestWrite(t *testing.T, board string, files map[string]string) {
	t.Helper()
	for name, text := range files {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(board, name)), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(board, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

// If the round's read dropped a story, kept the README, gave a story with no epic none, read the
// epic with its line end, or the table came out of the board's order, the round's table would give an
// agent the wrong epic: this goes red.
func TestUpgradeRoundStoriesTable(t *testing.T) {
	board := filepath.Join(t.TempDir(), "docs")
	upgradeRoundTestWrite(t, board, map[string]string{
		"stories/b1.md":     "---\nkind: code\nepic: e\n---\n\n# b1\n",
		"stories/a0.md":     "---\nkind: code\n---\n\n# a0\n",
		"stories/README.md": "# stories\nepic: no\n",
	})
	stories, err := upgradeRoundRead(upgradeRoundTestCall(board))
	if err != nil {
		t.Fatal(err)
	}
	want := []upgraderound.Row{{Slug: "a0", Builder: "a0", Review: "review-a0", Epic: "backlog"},
		{Slug: "b1", Builder: "b1", Review: "review-b1", Epic: "e"}}
	if got := upgraderound.Rows(stories); !reflect.DeepEqual(got, want) {
		t.Errorf("rows %+v; want %+v", got, want)
	}
}

// If the gone check's board missed an epic that has a file, kept the README as an epic, took a board
// with no epics folder as unreadable, read an epics path that is no folder as holding none, or ran
// with no stories folder (so every agent read as gone), the round would skip an agent whose work is
// on the board: this goes red.
func TestUpgradeRoundGone(t *testing.T) {
	board := filepath.Join(t.TempDir(), "docs")
	upgradeRoundTestWrite(t, board, map[string]string{
		"stories/b1.md": "---\nepic: e\n---\n", "stories/README.md": "x",
		"epics/e.md": "---\n---\n", "epics/README.md": "x",
	})
	got, err := upgradeRoundBoardOf(upgradeRoundTestCall(board), "conduct-backlog-p-1")
	want := upgraderound.Board{Backlog: "conduct-backlog-p-1", BuilderRoles: []string{"code", "docs", "verify"}, Epics: []string{"e"}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("board %+v, %v; want %+v and no error", got, err, want)
	}
	if err := os.RemoveAll(filepath.Join(board, "epics")); err != nil {
		t.Fatal(err)
	}
	if got, err := upgradeRoundBoardOf(upgradeRoundTestCall(board), "conduct-backlog-p-1"); err != nil || len(got.Epics) != 0 {
		t.Errorf("no epics folder: board %+v, %v; want no epics and no error", got, err)
	}
	if err := os.WriteFile(filepath.Join(board, "epics"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := upgradeRoundBoardOf(upgradeRoundTestCall(board), "conduct-backlog-p-1"); err == nil {
		t.Error("an epics path that is no folder read with no error; want one")
	}
	// No epics folder, so only the missing stories folder can give the error.
	if err := os.Remove(filepath.Join(board, "epics")); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(board, "stories")); err != nil {
		t.Fatal(err)
	}
	if _, err := upgradeRoundBoardOf(upgradeRoundTestCall(board), "conduct-backlog-p-1"); err == nil {
		t.Error("no stories folder read with no error; want one")
	}
}
