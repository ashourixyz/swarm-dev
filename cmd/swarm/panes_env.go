package main

import "github.com/redscaresu/swarm-dev/internal/panes"

// The prefixes bash puts on a pane entry's call, as it puts them on the Python's today. This file
// alone names them: each pane entry reads them through the functions below. So a port keeps bash's
// prefixes and adds no file to their swarm-names.tsv rows, and the PR that deletes a Python file takes
// that file off them.
const (
	envOwn      = "SWARM_OWN"      // this project's pane ids, as own_panes prints them
	envSessions = "SWARM_SESSIONS" // the session list, the text of `claude agents --json`
	envTabs     = "SWARM_TABS"     // herdr's tab list, as read
)

// lookupEnv is os.LookupEnv's shape. An entry passes os.LookupEnv, and a test its own.
type lookupEnv func(name string) (string, bool)

// ownPanes is SWARM_OWN's pane ids as a set, split as str.split splits them. ok is false when
// SWARM_OWN is unset, where the Python's os.environ["SWARM_OWN"] raises.
func ownPanes(lookup lookupEnv) (own map[string]bool, ok bool) {
	v, ok := lookup(envOwn)
	if !ok {
		return nil, false
	}
	own = map[string]bool{}
	for _, p := range panes.Fields(v) {
		own[p] = true
	}
	return own, true
}

// sessionList is SWARM_SESSIONS as bash set it. ok is false when it is unset, where the Python's
// os.environ["SWARM_SESSIONS"] raises.
func sessionList(lookup lookupEnv) (string, bool) {
	return lookup(envSessions)
}

// tabList is SWARM_TABS, or "" when it is unset, as os.environ.get("SWARM_TABS", "") reads it.
func tabList(lookup lookupEnv) string {
	v, _ := lookup(envTabs)
	return v
}
