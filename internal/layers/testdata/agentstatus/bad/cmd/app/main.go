// Package main calls panes.AgentState with no session outside cmd/swarm's tidyPanes.
// TestAgentStatusFixtures names its lines, so keep them where they are.
package main

import (
	"example.com/m/internal/panes"
	p "example.com/m/internal/panes"
)

var s = &panes.Session{}

func main() {
	panes.AgentState("a", "n", nil)
	_ = p.AgentState("a", "n", (nil))
	_ = panes.AgentState("a", "n", s)
	f := panes.AgentState
	_ = f
}

// tidyPanes has the allowed caller's name, in a package that is not cmd/swarm.
func tidyPanes() { panes.AgentState("a", "n", nil) }
