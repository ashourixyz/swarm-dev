package agentnames

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// TestConductorsFull holds tab_conductor's map from a conductor's tab label to its full name: an epic's
// own tab, a numbered overflow no epic is named for (its number dropped), a numbered label that is an
// epic's own (kept), and the backlog's tab and its overflow.
func TestConductorsFull(t *testing.T) {
	board := t.TempDir()
	if err := os.MkdirAll(filepath.Join(board, "epics"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(board, "epics", "port-7.md"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	c := Conductors{Board: board, Backlog: "conduct-backlog-proj-abc123"}
	for label, want := range map[string]string{
		"port-agent-starts":             "conduct-port-agent-starts",
		"port-agent-starts-2":           "conduct-port-agent-starts",
		"port-7":                        "conduct-port-7",
		"port-x":                        "conduct-port-x",
		"conduct-backlog-proj-abc123":   "conduct-backlog-proj-abc123",
		"conduct-backlog-proj-abc123-2": "conduct-backlog-proj-abc123",
	} {
		if got := c.Full(store.Files{}, label); got != want {
			t.Errorf("Full(%s) = %q, want %q", label, got, want)
		}
	}
}

// TestHolderConductor holds a conductor's holder: its record line holds the word conductor, so Holder
// gives the full conduct-<epic> its tab's label names, never the word itself.
func TestHolderConductor(t *testing.T) {
	state := agentnamesState(t, map[string]string{
		"a-builder-tab":                        "w1:p1 builder-a\n",
		"port-agent-starts-with-a-long-name":   "w1:p2 conductor\n",
		"port-agent-starts-with-a-long-name-2": "w1:p3 conductor\n",
	})
	list := []byte(`{"result":{"agents":[{"name":"conduct-port-agent-starts-with-","pane_id":"w1:p3"}]}}`)
	got := Holder(store.Files{}, state, list, "conduct-port-agent-starts-with-", Conductors{Board: t.TempDir()})
	if got != "conduct-port-agent-starts-with-a-long-name" {
		t.Errorf("Holder(conductor) = %q, want conduct-port-agent-starts-with-a-long-name", got)
	}
}
