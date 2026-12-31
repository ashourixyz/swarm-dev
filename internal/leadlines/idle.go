package leadlines

import (
	"slices"

	"github.com/redscaresu/swarm-dev/internal/panes"
	"github.com/redscaresu/swarm-dev/internal/pyjson"
)

// NoAgent is true when list, a herdr agent list that was read, shows none of own, this project's
// panes, but for lead's pane. A list it cannot decode counts as an agent, so the caller never
// treats a list it could not read as idle.
func NoAgent(list []byte, own []string, lead string) bool {
	agents, err := panes.Agents(list)
	if err != nil {
		return false
	}
	for _, e := range agents {
		a, ok := e.(pyjson.Object)
		if !ok {
			return false
		}
		p, _ := a.Get(wantedPaneKey)
		if pane, ok := p.(string); !ok || (pane != lead && slices.Contains(own, pane)) {
			return false
		}
	}
	return true
}
