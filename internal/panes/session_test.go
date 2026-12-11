package panes

import (
	"encoding/json"
	"errors"
	"os"
	"testing"
)

// sessionData holds each case's herdr agent list and pane, and what bash's session_for_pane printed
// for them: the json expression's own stdout, before any $( ) trimmed it. It was recorded once, with
// python3 3.14.7, by running the function and the json() helper from bin/lib/agents.sh and
// bin/swarm.sh over a stub herdr that printed the list; the PR that added it shows the recorder.
const sessionData = "testdata/session.json"

// sessionCase is one recorded case.
type sessionCase struct {
	Name   string `json:"name"`
	List   string `json:"list"`
	Pane   string `json:"pane"`
	Stdout string `json:"stdout"`
}

// sessionPrinted is what the json expression printed for SessionForPane's answer: the id and a
// newline when found, a newline alone when next() gave its empty default, and nothing when it raised.
func sessionPrinted(id string, found bool, err error) string {
	switch {
	case err != nil:
		return ""
	case found:
		return id + "\n"
	}
	return "\n"
}

// TestSessionForPaneMatchesBash pins SessionForPane to session_for_pane's json expression, each want
// as the bash gave it. If a numeric pane_id matched a pane of the same digits, the "pane_id a number"
// row goes red. If an agent that is no object, or a bad agent_session, were skipped where Python
// raised, or a null value were read as none where Python printed None, its row goes red. Each of these
// would hand require_claude, flow or upgrade another session than bash did.
func TestSessionForPaneMatchesBash(t *testing.T) {
	raw, err := os.ReadFile(sessionData)
	if err != nil {
		t.Fatal(err)
	}
	var data struct {
		Cases []sessionCase `json:"cases"`
	}
	if err := json.Unmarshal(raw, &data); err != nil {
		t.Fatalf("%s: %v", sessionData, err)
	}
	if len(data.Cases) == 0 {
		t.Fatalf("%s holds no cases", sessionData)
	}
	for _, c := range data.Cases {
		id, found, err := SessionForPane([]byte(c.List), c.Pane)
		if got := sessionPrinted(id, found, err); got != c.Stdout {
			t.Errorf("%s: SessionForPane(%q, %q) = %q, %v, %v, printed as %q; bash printed %q",
				c.Name, c.List, c.Pane, id, found, err, got, c.Stdout)
		}
	}
}

// TestSessionForPaneAnswers checks the three answers apart, which the recorded output cannot do for a
// value that is an empty string: a match gives found and no error, a list with no such pane gives
// neither, and a list that is not JSON gives ErrWaitingList. If a failed read came back as a
// clean "none", a caller could not tell herdr's silence from an empty pane.
func TestSessionForPaneAnswers(t *testing.T) {
	list := []byte(`{"result":{"agents":[{"pane_id":"w:1","agent_session":{"value":""}},{"pane_id":"w:2","agent_session":{"value":"s2"}}]}}`)
	if id, found, err := SessionForPane(list, "w:2"); id != "s2" || !found || err != nil {
		t.Errorf("a match = %q, %v, %v; want s2, true, nil", id, found, err)
	}
	if id, found, err := SessionForPane(list, "w:1"); id != "" || !found || err != nil {
		t.Errorf("an empty value = %q, %v, %v; want \"\", true, nil", id, found, err)
	}
	if id, found, err := SessionForPane(list, "w:9"); id != "" || found || err != nil {
		t.Errorf("no such pane = %q, %v, %v; want \"\", false, nil", id, found, err)
	}
	if id, found, err := SessionForPane([]byte("herdr: not json"), "w:1"); id != "" || found || !errors.Is(err, ErrWaitingList) {
		t.Errorf("not JSON = %q, %v, %v; want \"\", false, ErrWaitingList", id, found, err)
	}
}

// TestSessionForPaneTakesThePaneAsGiven is where the Go leaves bash on purpose: bash pasted the pane
// into the Python program, so a pane holding a quote rewrote the comparison, and this one matched
// the first agent whatever its pane. The Go compares the pane as a string, so it matches none. If the
// pane were ever read as code or a pattern again, this goes red.
func TestSessionForPaneTakesThePaneAsGiven(t *testing.T) {
	list := []byte(`{"result":{"agents":[{"pane_id":"w:1","agent_session":{"value":"s1"}},{"pane_id":"w:1' or 'a'=='a","agent_session":{"value":"s-quote"}}]}}`)
	if id, found, err := SessionForPane(list, "w:9' or 'a'=='a"); id != "" || found || err != nil {
		t.Errorf("a pane with a quote = %q, %v, %v; want \"\", false, nil", id, found, err)
	}
	if id, found, err := SessionForPane(list, "w:1' or 'a'=='a"); id != "s-quote" || !found || err != nil {
		t.Errorf("the quoted pane itself = %q, %v, %v; want s-quote, true, nil", id, found, err)
	}
	if id, found, err := SessionForPane(list, `w\x3a1`); id != "" || found || err != nil {
		t.Errorf(`a pane with a backslash escape = %q, %v, %v; want "", false, nil`, id, found, err)
	}
}
