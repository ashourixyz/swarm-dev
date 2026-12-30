package main

import (
	"os"
	"path/filepath"
	"testing"
)

// builderStateFrame is a frame whose STATE_DIR is state, AGENT_NAME_MAX 32, with extra on top.
func builderStateFrame(dir, state string, extra ...string) []string {
	return append([]string{"SWARMDEV_HOME=" + dir, "SWARMDEV_PROJECT=" + dir,
		"SWARMDEV_BOARD=" + dir + "/docs",
		"SWARMDEV_STATE_DIR=" + state, "SWARMDEV_AGENT_NAME_MAX=32"}, extra...)
}

// TestBuilderStateListed holds builderStateListed over the list its caller read already: outside herdr
// none; inside, open for the builder in an own pane when the list was read, and unknown when it was not
// (empty). The slug is cut as agent_name cuts it, so Story-S matches story-s. With herdr read in place of
// the list, the open case goes red.
func TestBuilderStateListed(t *testing.T) {
	dir := t.TempDir()
	state := filepath.Join(dir, "state")
	if err := os.MkdirAll(state, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(state, "t-tab"), []byte("w1:p1 story-s\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	list := `{"result":{"agents":[{"name":"story-s","pane_id":"w1:p1"}]}}` + "\n"
	for _, c := range []struct {
		name, list string
		extra      []string
		want       string
	}{
		{"outside herdr", list, nil, "none"},
		{"the list read", list, []string{"HERDR_ENV=1"}, "open"},
		{"the list failed", "", []string{"HERDR_ENV=1"}, "unknown"},
	} {
		st := &recordingStore{}
		got, err := builderStateListed(&call{store: st, frame: readFrame(builderStateFrame(dir, state, c.extra...))}, c.list, "Story-S")
		if got != c.want || err != nil || len(st.paths) != 0 {
			t.Errorf("%s: %q, %v, writes %q; want %q", c.name, got, err, st.paths, c.want)
		}
	}
}
