package layers

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// If a board README and the template a project copies part ways, a project gets other rules than this
// repo's board: this goes red. So it does when the epics README's front matter block loses stage:, which
// leaves a staged HLD's epics with no documented field, or the retros README's loses covers: or done:,
// which make a file there a retro and not a note.
func TestBoardReadmesMatchTheirTemplates(t *testing.T) {
	root, _ := moduleRoot(t)
	for _, tc := range []struct {
		kind   string
		fields []string
	}{
		{"stories", nil}, {"epics", []string{"stage:"}}, {"hld", nil}, {"retros", []string{"covers:", "done:"}},
	} {
		board, template := "board/"+tc.kind+"/README.md", "templates/docs/"+tc.kind+"/README.md"
		got, err := os.ReadFile(filepath.Join(root, board))
		if err != nil {
			t.Fatal(err)
		}
		want, err := os.ReadFile(filepath.Join(root, template))
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != string(want) {
			t.Errorf("%s and %s differ; change both", board, template)
		}
		_, rest, _ := strings.Cut(string(got), "\n```\n")
		block, _, _ := strings.Cut(rest, "\n```\n")
		for _, f := range tc.fields {
			if !strings.Contains("\n"+block, "\n"+f) {
				t.Errorf("%s: its front matter block has no %s line", board, f)
			}
		}
	}
}
