package next

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/graph"
)

// next plans a split epic's children in board order and never the split epic itself. An epic that depends
// on it sorts first, yet waits until the last child has left the board, and is then planned. If a split
// epic stops counting as open while a child is, or stays open after, a case goes red.
func TestSplitParentPlansChildrenThenItsDependent(t *testing.T) {
	epics := map[string]string{
		"after": frontItem("status: active", "depends_on: [big]"),
		"big":   frontItem("status: split", "depends_on: []"),
		"big-a": frontItem("status: active", "parent: big", "depends_on: []"),
		"big-b": frontItem("status: active", "parent: big", "depends_on: []"),
	}
	for _, c := range []struct {
		name  string
		board []string
		want  string
	}{
		{"both children left", []string{"big", "big-a", "big-b"}, "big-a"},
		{"one child left", []string{"big", "big-b"}, "big-b"},
		{"no child left", []string{"big"}, ""},
		{"a dependent, both children left", []string{"after", "big", "big-a", "big-b"}, "big-a"},
		{"a dependent, one child left", []string{"after", "big", "big-b"}, "big-b"},
		{"a dependent, no child left", []string{"after", "big"}, "after"},
	} {
		t.Run(c.name, func(t *testing.T) {
			root := t.TempDir()
			board := filepath.Join(root, "docs")
			for _, dir := range []string{"epics", "stories"} {
				if err := os.MkdirAll(filepath.Join(board, dir), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			for _, e := range c.board {
				if err := os.WriteFile(filepath.Join(board, "epics", e+".md"), []byte(epics[e]), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			d := ReadyDeps{
				Graph:  graph.Graph{Reader: frontmatter.Reader{Store: store.Files{}, Board: board, ProjectDir: root}, Repo: git.Repo{}},
				InRepo: true, AgentKinds: readyTestAgentKinds,
				// No story is on the board, or ever was.
				EpicBuilt:      func(string) (bool, error) { return false, nil },
				EpicHasStories: func(string) (bool, error) { return false, nil },
				EpicStories:    func(string) ([]string, error) { return nil, nil },
			}
			if got, err := d.PlannableEpic(); got != c.want || err != nil {
				t.Errorf("next plans %q, %v; want %q", got, err, c.want)
			}
		})
	}
}
