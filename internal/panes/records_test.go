package panes

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/pyjson"
)

// agent is herdr's entry for an agent, decoded from its JSON as a caller decodes herdr's list.
func agent(t *testing.T, text string) pyjson.Object {
	t.Helper()
	v, err := pyjson.Decode([]byte(text))
	a, ok := v.(pyjson.Object)
	if err != nil || !ok {
		t.Fatalf("%s is no JSON object: %v", text, err)
	}
	return a
}

// TestAgentState pins agent_state's order, each want as panes.py gives it. If the -done check moves
// before blocked or working, a retired agent that herdr sees on a prompt or in a turn reads retired,
// and tidy closes its pane: the first two rows go red. If a session no longer outranks herdr, the
// session rows go red.
func TestAgentState(t *testing.T) {
	busy, waiting, idle, gone := &Session{"busy"}, &Session{"waiting"}, &Session{"idle"}, &Session{"gone"}
	cases := []struct {
		agent, name string
		session     *Session
		state       string
		look        bool
	}{
		{`{"agent_status":"working"}`, "build-a-done", nil, Working, false},
		{`{"agent_status":"blocked"}`, "build-a-done2", nil, Waiting, true},
		{`{"agent_status":"idle"}`, "build-a-done", nil, Retired, false},
		{`{"agent_status":"done"}`, "build-a-done", nil, Retired, false},
		{`{}`, "build-a-done", nil, Retired, false},
		{`{"agent_status":"done"}`, "build-a", nil, "done", false},
		{`{"agent_status":""}`, "build-a", nil, Unknown, false},
		{`{"agent_status":5}`, "build-a", nil, notString, false},
		{`{"agent_status":"blocked"}`, "build-a", busy, Working, false},
		{`{"agent_status":"working"}`, "build-a-done", waiting, Waiting, true},
		{`{"agent_status":"working"}`, "build-a", idle, Idle, false},
		{`{"agent_status":"working"}`, "build-a", gone, "gone", true},
	}
	for _, c := range cases {
		state, look := AgentState(agent(t, c.agent), c.name, c.session)
		if state != c.state || look != c.look {
			t.Errorf("AgentState(%s, %q, %v) = %q, %v; want %q, %v", c.agent, c.name, c.session, state, look, c.state, c.look)
		}
	}
	// No agent is Empty, with or without a session; herdr's {} is an agent with no status.
	if state, look := AgentState(nil, "build-a", busy); state != Empty || !look {
		t.Errorf("AgentState(nil, ...) = %q, %v; want %q, true", state, look, Empty)
	}
	if a := agent(t, `{}`); a == nil {
		t.Errorf("pyjson decodes {} as a nil Object, which AgentState reads as no agent")
	}
}

// TestRetiredName pins re.search(r"-done\d*$", name). If the match took ASCII digits alone, or no
// last newline, the true rows past the second go red. If it took any trailing run, the false rows do.
func TestRetiredName(t *testing.T) {
	for name, want := range map[string]bool{
		"x-done": true, "x-done12": true, "x-done٣": true, "x-done\n": true, "x-done3\n": true,
		"x-done\n\n": false, "x-done²": false, "x-donex": false, "done": false, "x-done ": false, "": false,
	} {
		if got := retiredName(name); got != want {
			t.Errorf("retiredName(%q) = %v; want %v", name, got, want)
		}
	}
}

// failingRead is the real store, but its ReadFile fails.
type failingRead struct{ iface.Store }

// errUnreadable is failingRead's read error.
var errUnreadable = errors.New("unreadable")

func (failingRead) ReadFile(string) ([]byte, error) { return nil, errUnreadable }

// TestPaneRecords pins the reads that keep tidy from closing a pane it should not: a pane's first
// record wins, and a *.tmp file and a dot file are never read. If any of those goes, the first check
// goes red. A record file that cannot be read is an error, never a pane with no record.
func TestPaneRecords(t *testing.T) {
	state := t.TempDir()
	for name, data := range map[string]string{
		"t1": "w1:p1 a\nw1:p1 b\n", "t2": "w1:p1 c\nw1:p2\n", "a.tmp": "w1:p3 tmp\n", ".d": "w1:p4 dot\n",
	} {
		if err := os.WriteFile(filepath.Join(state, name), []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	keep := map[string]bool{"w1:p1": true, "w1:p2": true, "w1:p3": true, "w1:p4": true}
	got, err := PaneRecords(store.Files{}, state, keep)
	want := []Record{{"t1", "w1:p1", "a"}, {"t2", "w1:p2", noName}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("PaneRecords = %v, %v; want %v, nil", got, err, want)
	}
	if got, err := PaneRecords(failingRead{store.Files{}}, state, keep); !errors.Is(err, errUnreadable) {
		t.Errorf("PaneRecords over a failing read = %v, %v; want the read's error", got, err)
	}
}

// TestPaneWhere pins where a pane sits. If an entry with an empty id answered for a pane with no id,
// or a tab with no label lost its id, the rows go red.
func TestPaneWhere(t *testing.T) {
	l := Labels{
		Workspaces: HerdrLabels(`{"result":{"workspaces":[{"workspace_id":"w1","label":"lead"},{"workspace_id":"","label":"x"}]}}`, "workspaces", workspaceID),
		Tabs:       HerdrLabels(`{"result":{"tabs":[{"tab_id":"w1:t1","label":"build"},{"tab_id":"","label":"x"}]}}`, "tabs", tabID),
	}
	cases := []struct {
		pane    string
		entries []any
		ws, tab string
	}{
		{"w1:p1", []any{agent(t, `{"workspace_id":"w1","tab_id":"w1:t1"}`)}, "lead", "build"},
		{"w1:p1", []any{nil, agent(t, `{"tab_id":"w1:t3"}`)}, "lead", "t1 (w1:t3)"},
		{"w9:p1", []any{}, "-", "t1"},
		{":p1", []any{agent(t, `{"workspace_id":"","tab_id":""}`)}, "-", "t1"},
	}
	for _, c := range cases {
		ws, tab := l.PaneWhere(c.pane, c.entries, "t1")
		if ws != c.ws || tab != c.tab {
			t.Errorf("PaneWhere(%q, %v) = %q, %q; want %q, %q", c.pane, c.entries, ws, tab, c.ws, c.tab)
		}
	}
	if got := HerdrLabels(`{"result":{"tabs":[{"tab_id":"w1:t1","label":"a"},{"tab_id":["x"]}]}}`, "tabs", tabID); len(got) != 0 {
		t.Errorf("HerdrLabels with a list id = %v; want none, as panes.py's dict raises", got)
	}
}
