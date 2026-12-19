package startretry

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// tabPaneHerdr answers herdr pane list with out, or fails with err, and counts its calls.
type tabPaneHerdr struct {
	iface.Workspaces
	out   string
	err   error
	calls int
}

func (h *tabPaneHerdr) PaneList(time.Duration) ([]byte, error) {
	h.calls++
	return []byte(h.out), h.err
}

// tabPaneList is herdr's pane list holding ids.
func tabPaneList(ids ...string) string {
	return `{"result":{"panes":[{"pane_id":"` + strings.Join(ids, `"},{"pane_id":"`) + `"}]}}`
}

// TestTabPane holds tab_pane's answers, each recorded from the bash (bin/lib/build.sh) on the same
// records and list. The last live record with the name wins, across <tab> then <tab>-<n> in name order.
func TestTabPane(t *testing.T) {
	cases := []struct {
		name  string
		files map[string]string
		list  string
		err   error
		want  string
	}{
		{"a tab with <tab>-<n> records", map[string]string{
			"t": "w:1 s\n", "t-2": "w:2 s\n", "t-10": "w:3 s\n", "t-x": "w:4 s\n", "other": "w:5 s\n"},
			tabPaneList("w:1", "w:2", "w:3", "w:4", "w:5"), nil, "w:2"},
		{"a dead pane", map[string]string{"t": "w:1 s\nw:9 s\n"}, tabPaneList("w:1"), nil, "w:1"},
		{"two records with the name", map[string]string{"t": "w:1 s\nw:2 other\nw:3 s extra\nw:4 s\n"},
			tabPaneList("w:1", "w:2", "w:3", "w:4"), nil, "w:4"},
		{"herdr failing", map[string]string{"t": "w:1 s\n"}, tabPaneList("w:1"), errors.New("exit status 1"), ""},
		{"a file with no last newline joins the next", map[string]string{"t": "w:1 s\nw:2", "t-1": " s\nw:3\ts\n"},
			tabPaneList("w:1", "w:2"), nil, "w:2"},
		{"a pane_id that is no string", map[string]string{"t": "w:1 s\n"},
			`{"result":{"panes":[{"pane_id":"w:1"},{"pane_id":2}]}}`, nil, ""},
		{"no record", nil, tabPaneList("w:1"), nil, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			state := t.TempDir()
			for n, data := range c.files {
				if err := os.WriteFile(filepath.Join(state, n), []byte(data), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			h := &tabPaneHerdr{out: c.list, err: c.err}
			if got := TabPane(store.Files{}, h, state, "t", "s"); got != c.want {
				t.Errorf("TabPane = %q, want %q", got, c.want)
			}
			if h.calls != 1 {
				t.Errorf("herdr pane list ran %d times, want 1", h.calls)
			}
		})
	}
}
