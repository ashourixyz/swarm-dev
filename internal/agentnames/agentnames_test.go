package agentnames

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// dirReads is the real store, but a read of a folder gives a tab record line, as a reader that opened
// a folder's files would find one; a reader that skips folders never sees it.
type dirReads struct{ store.Files }

func (d dirReads) ReadFile(path string) ([]byte, error) {
	if info, err := os.Stat(path); err == nil && info.IsDir() {
		return []byte("w9:p9 inside\n"), nil
	}
	return d.Files.ReadFile(path)
}

// agentnamesState writes files, name to content, into a new state folder and gives its path.
func agentnamesState(t *testing.T, files map[string]string) string {
	t.Helper()
	state := t.TempDir()
	for name, data := range files {
		if err := os.WriteFile(filepath.Join(state, name), []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return state
}

// TestOwnPanes holds own_panes' reads: each tab record line in name order, repeats kept. A codex brief,
// a watch-seen .tmp file and a dot file name no pane, and a folder is skipped, never read: with the
// IsFile check dropped, dirReads' line w9:p9 shows up and the check goes red.
func TestOwnPanes(t *testing.T) {
	state := agentnamesState(t, map[string]string{
		"b-tab":            "w1:p2 builder-b\nw1:p3\n",
		"a-tab":            "w1:p1 builder-a\nw1:p2 builder-b\n",
		"codex-brief-x.md": "Review the diff.\nw1:p8 is named in prose here\n",
		"watch-seen.tmp":   "pr 12 abc123\n",
		".hidden":          "w1:p7 dot\n",
	})
	if err := os.Mkdir(filepath.Join(state, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	got := OwnPanes(dirReads{}, state)
	want := []string{"w1:p1", "w1:p2", "w1:p2", "w1:p3"}
	if !slices.Equal(got, want) {
		t.Errorf("OwnPanes = %q, want %q", got, want)
	}
	if got := OwnPanes(store.Files{}, filepath.Join(state, "missing")); len(got) != 0 {
		t.Errorf("OwnPanes of a missing folder = %q, want none", got)
	}
}

// agentnamesList is a herdr agent list: builder in this project's pane w1:p1 with no agent_status,
// other in another project's pane x:p1, and nulled with a null agent_status in w1:p2.
const agentnamesList = `{"result":{"agents":[` +
	`{"name":"builder","pane_id":"w1:p1","cwd":"/here"},` +
	`{"name":"other","pane_id":"x:p1","agent_status":"working","cwd":"/there"},` +
	`{"name":"nulled","pane_id":"w1:p2","agent_status":null}]}}`

// TestField holds list_field's rule: an agent in another project's pane is found only with Any, a
// missing or null agent_status reads unknown, a missing other field reads empty, and a list that is
// not JSON is an error, where bash printed nothing.
func TestField(t *testing.T) {
	own := []string{"w1:p1", "w1:p2"}
	rows := []struct {
		q    Query
		want string
	}{
		{Query{Name: "builder", Field: FieldPane}, "w1:p1"},
		{Query{Name: "builder", Field: FieldStatus}, "unknown"},
		{Query{Name: "nulled", Field: FieldStatus}, "unknown"},
		{Query{Name: "builder", Field: "session"}, ""},
		{Query{Name: "other", Field: FieldStatus}, ""},
		{Query{Name: "other", Field: FieldStatus, Any: true}, "working"},
		{Query{Name: "other", Field: "cwd", Any: true}, "/there"},
		{Query{Name: "gone", Field: FieldStatus, Any: true}, ""},
	}
	for _, r := range rows {
		got, err := Field([]byte(agentnamesList), own, r.q)
		if err != nil || got != r.want {
			t.Errorf("Field(%+v) = %q, %v; want %q", r.q, got, err, r.want)
		}
	}
	if got, err := Field([]byte("herdr: no server"), own, Query{Name: "builder", Field: FieldPane}); err == nil {
		t.Errorf("Field of text that is not JSON = %q, want an error", got)
	}
}

// TestNameClash holds name_clash's verdict: a start is refused only when the holder's full name
// differs from the start's and one of the two names runs past the limit. With the limit's condition
// dropped, the row where neither runs past it goes red.
func TestNameClash(t *testing.T) {
	long := "review-" + strings.Repeat("a", 30)  // 37 characters, cut to 32
	long2 := "review-" + strings.Repeat("a", 31) // shares long's first 32
	rows := []struct {
		s       Start
		holder  string
		refused bool
	}{
		{Start{Command: "agent", Name: long, Max: hookMax}, "", false},
		{Start{Command: "agent", Name: long, Max: hookMax}, long, false},
		{Start{Command: "agent", Name: long, PaneName: "full-pane", Max: hookMax}, "full-pane", false},
		{Start{Command: "agent", Name: "short-a", Max: hookMax}, "short-b", false},
		{Start{Command: "agent", Name: long, Max: hookMax}, long2, true},
		{Start{Command: "agent", Name: "short-a", Max: hookMax}, long2, true},
	}
	for _, r := range rows {
		got := NameClash(r.s, r.holder)
		if (got != "") != r.refused {
			t.Errorf("NameClash(%+v, %q) = %q, want refused %v", r.s, r.holder, got, r.refused)
		}
	}
	line := NameClash(Start{Command: "review-agent", Name: long, Max: hookMax}, long2)
	if want := "review-agent: " + long + " would run as " + Cut(long, hookMax) + ", its first 32 characters"; !strings.HasPrefix(line, want) {
		t.Errorf("NameClash's line = %q, want it to start %q", line, want)
	}
}

// TestHolder holds pane_name_of: the holder is the full name the tab records give the pane of this
// project's agent, read across every record file as one text; an agent in another project's pane, or a
// list herdr did not give, holds nothing.
func TestHolder(t *testing.T) {
	state := agentnamesState(t, map[string]string{
		"a-tab": "w1:p2 builder-b\n",
		"b-tab": "w1:p1\nw1:p1 review-full-name-past-the-limit extra\nw1:p1 review-full-name\n",
	})
	list := []byte(`{"result":{"agents":[{"name":"review-full","pane_id":"w1:p1"},{"name":"theirs","pane_id":"x:p1"}]}}`)
	if got := Holder(store.Files{}, state, list, "review-full", Conductors{}); got != "review-full-name" {
		t.Errorf("Holder(review-full) = %q, want review-full-name", got)
	}
	for _, name := range []string{"theirs", "gone"} {
		if got := Holder(store.Files{}, state, list, name, Conductors{}); got != "" {
			t.Errorf("Holder(%s) = %q, want none", name, got)
		}
	}
	if got := Holder(store.Files{}, state, nil, "review-full", Conductors{}); got != "" {
		t.Errorf("Holder with no list = %q, want none", got)
	}
}
