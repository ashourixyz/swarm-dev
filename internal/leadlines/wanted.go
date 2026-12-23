package leadlines

import (
	"slices"

	"github.com/redscaresu/swarm-dev/internal/panes"
	"github.com/redscaresu/swarm-dev/internal/pyjson"
)

// wantedPaneKey is the key herdr's agent list gives an agent's pane under.
const wantedPaneKey = "pane_id"

// wantedWords are herdr's statuses that may mean an agent waits on a prompt.
var wantedWords = []string{"blocked", "idle", "done"}

// Wanted is prompt_wanted (bin/lib/lifecycle.sh): true when one of own, this project's panes
// (own_panes), is in list, the poll's herdr agent list, with no status or blocked, idle or done. A
// status that is null or not a string says nothing. With no own pane it is false.
// prompt_wanted's awk scanned the list's text; this decodes it, so a list that is not herdr's JSON
// gives true, as a record the awk could not place counted: it never skips a candidate.
func Wanted(list []byte, own []string) bool {
	if len(own) == 0 {
		return false
	}
	agents, err := panes.Agents(list)
	if err != nil {
		return true
	}
	for _, e := range agents {
		a, ok := e.(pyjson.Object)
		if !ok {
			continue
		}
		p, _ := a.Get(wantedPaneKey)
		pane, ok := p.(string)
		if !ok || !slices.Contains(own, pane) {
			continue
		}
		v, has := panes.Status(a)
		if !has {
			return true
		}
		if s, ok := v.(string); ok && slices.Contains(wantedWords, s) {
			return true
		}
	}
	return false
}
