package graph

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
)

// TestHoldsUp: an item holds up the open stories and epics that name it, and an epic its own open
// stories. If a finished dependent is counted, a dependent of a dependent is walked to, a slug is
// matched by prefix, or an HLD is given the dependents of an epic of its name, its case goes red.
func TestHoldsUp(t *testing.T) {
	root := t.TempDir()
	board := filepath.Join(root, "docs")
	files := map[string]string{".swarm/board-state/stories/stacked": "stacked_on: own-open\n"}
	for name, front := range map[string]string{
		"stories/item":         "status: ready\nkind: lead",
		"stories/dep-one":      "status: blocked\ndepends_on: [item]",
		"stories/dep-two":      "status: later\ndepends_on: [other, item] # both",
		"stories/dep-done":     "status: done\ndepends_on: [item]",
		"stories/dep-indirect": "status: blocked\ndepends_on: [dep-one]",
		"stories/dep-prefix":   "status: blocked\ndepends_on: [item-more]",
		"stories/own-open":     "status: ready\nepic: ep",
		"stories/own-done":     "status: done\nepic: ep",
		"stories/stacked":      "status: review",
		"epics/ep":             "status: active\ndepends_on: [item]",
		"epics/after-ep":       "status: later\ndepends_on: [ep]",
		"epics/child":          "status: later\nparent: ep\ndepends_on: [ep]",
		"hld/ep":               "status: draft",
	} {
		files["docs/"+name+itemSuffix] = "---\n" + front + "\n---\n"
	}
	for name, text := range files {
		p := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	g := Graph{Reader: frontmatter.Reader{Store: store.Files{}, Board: board, ProjectDir: root}, Repo: git.Repo{}}
	for _, c := range []struct {
		name, file string
		want       []string
	}{
		{"two open stories and an epic, the done one left out", "stories/item.md", []string{"dep-one", "dep-two", "ep"}},
		{"nothing depends on it", "stories/dep-prefix.md", nil},
		{"an epic's own open story and the epic after it, not its child", "epics/ep.md", []string{"own-open", "after-ep"}},
		{"a story stacked on it", "stories/own-open.md", []string{"stacked"}},
		{"an HLD of an epic's name", "hld/ep.md", nil},
	} {
		got, err := g.HoldsUp(board + "/" + c.file)
		if err != nil || !slices.Equal(got, c.want) {
			t.Errorf("%s: HoldsUp(%s) = %q, %v; want %q", c.name, c.file, got, err, c.want)
		}
	}
	if got, err := g.HoldsUp(""); err != nil || got != nil {
		t.Errorf("HoldsUp of no file = %q, %v; want none", got, err)
	}
}
