package main

import "github.com/redscaresu/swarm-dev/internal/panes"

// envOwn is this project's pane ids, as own_panes prints them.
const envOwn = "SWARM_OWN"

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
