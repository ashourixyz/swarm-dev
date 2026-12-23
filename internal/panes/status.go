package panes

import "github.com/redscaresu/swarm-dev/internal/pyjson"

// Status is herdr's agent_status for the agent a, as herdr gave it, and whether a has one: herdrState,
// for a rules package outside internal/panes that reads herdr's own word. internal/leadlines' Wanted
// (prompt_wanted, bin/lib/lifecycle.sh) is its one caller: herdr's blocked, idle or done on one of
// this project's panes says whether to read the prompt lines at all, and the pane's text decides.
func Status(a pyjson.Object) (any, bool) { return herdrState(a) }
