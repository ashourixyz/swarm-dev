package panes

import (
	"reflect"
	"testing"
)

// waitingSessions is the lookup the WaitingLines tests use: a's session waits on a question, n's
// waits with no reason, b's is busy, and every other agent has none.
func waitingSessions(name string) (*Session, string) {
	switch name {
	case "a":
		return &Session{Word: "waiting"}, "Proceed?"
	case "n":
		return &Session{Word: "waiting"}, ""
	case "b":
		return &Session{Word: "busy"}, ""
	}
	return nil, ""
}

// waitingOwn is this project's panes in the WaitingLines tests.
var waitingOwn = map[string]bool{"w:1": true, "w:2": true, "w:3": true}

// TestWaitingLines pins watch's waiting-agents lines. If the session no longer outranks herdr, the
// first row goes red (a reads working) and so does the second (b reads waiting). If herdr's blocked no
// longer stands for an agent with no session, the codex row goes red. If the pane filter goes, the
// other-project row goes red; if the reason is dropped or printed for an empty one, the first or the
// no-reason row does.
func TestWaitingLines(t *testing.T) {
	cases := []struct {
		name, list string
		want       []string
	}{
		{"session waits, herdr working", `{"result":{"agents":[{"name":"a","pane_id":"w:1","agent_status":"working"}]}}`, []string{"a (Proceed?)"}},
		{"session busy, herdr blocked", `{"result":{"agents":[{"name":"b","pane_id":"w:2","agent_status":"blocked"}]}}`, nil},
		{"no reason", `{"result":{"agents":[{"name":"n","pane_id":"w:1","agent_status":"idle"}]}}`, []string{"n"}},
		{"codex blocked", `{"result":{"agents":[{"name":"c","pane_id":"w:3","agent_status":"blocked"}]}}`, []string{"c"}},
		{"other project", `{"result":{"agents":[{"name":"a","pane_id":"w:9","agent_status":"blocked"}]}}`, nil},
		{"no name", `{"result":{"agents":[{"name":"","pane_id":[1]},{"pane_id":"w:1","agent_status":"blocked"}]}}`, nil},
		{"name no string, working", `{"result":{"agents":[{"name":5,"pane_id":"w:1","agent_status":"working"}]}}`, nil},
		{"empty object", `{"result":{"agents":{}}}`, nil},
		{"two in order", `{"result":{"agents":[{"name":"c","pane_id":"w:3","agent_status":"blocked"},{"name":"a","pane_id":"w:1"}]}}`, []string{"c", "a (Proceed?)"}},
	}
	for _, c := range cases {
		got, err := WaitingLines([]byte(c.list), waitingOwn, waitingSessions)
		if err != nil || !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: WaitingLines = %q, %v; want %q, nil", c.name, got, err, c.want)
		}
	}
}

// TestWaitingLinesFail pins the lists where watch's inline program raised, so watch changed nothing.
// If any of these is read as no agents waiting, watch forgets the agents watch-seen records as
// waiting, and says them again on the next poll: its row goes red.
func TestWaitingLinesFail(t *testing.T) {
	for _, list := range []string{
		`not json`,
		`[]`,
		`{"result":[]}`,
		`{"result":{}}`,
		`{"result":{"agents":"ab"}}`,
		`{"result":{"agents":{"k":1}}}`,
		`{"result":{"agents":null}}`,
		`{"result":{"agents":["a"]}}`,
		`{"result":{"agents":[{"name":"a","pane_id":["w:1"]}]}}`,
		`{"result":{"agents":[{"name":5,"pane_id":"w:1","agent_status":"blocked"}]}}`,
		`{"result":{"agents":[{"name":"x\ud800","pane_id":"w:1","agent_status":"blocked"}]}}`,
	} {
		if got, err := WaitingLines([]byte(list), waitingOwn, waitingSessions); err == nil {
			t.Errorf("WaitingLines(%s) = %q, nil; want an error", list, got)
		}
	}
}
