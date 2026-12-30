package main

import (
	"github.com/redscaresu/swarm-dev/internal/panes"
	"github.com/redscaresu/swarm-dev/internal/sessions"
)

// waitingAgentsLines is panes.WaitingLines over herdr's agent list, this project's panes own and the
// text of claude agents --json, each agent's session the one agentsLog records for it: the lines
// the watch entry (watch.go) says.
func waitingAgentsLines(c *call, agentsLog string, list []byte, own map[string]bool, listing string) ([]string, error) {
	reader := sessions.Sessions{Store: c.store}
	lookup := func(name string) (*panes.Session, string) {
		st, ok := sessions.SessionState(reader.SessionID(agentsLog, name), listing)
		if !ok {
			return nil, ""
		}
		return &panes.Session{Word: st.Status}, st.Why
	}
	return panes.WaitingLines(list, own, lookup)
}
