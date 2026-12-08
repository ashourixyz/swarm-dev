package panes

import "github.com/redscaresu/swarm-dev/internal/pyjson"

// UnhashableStatus reports whether herdr's status for the agent a is a list or an object that is not
// empty. panes.py's agent_state passed such a status on as the state, and a caller that then looked
// the state up in a dict raised TypeError: tidy_panes.py did, for an agent whose name is not retired,
// and so tidy closed nothing. AgentState gives "" for it, as for a number, which a dict takes, so a
// caller that must fail where the Python did asks this. An empty list or object is falsy, so
// agent_state read it as Unknown. A nil a has no status.
func UnhashableStatus(a pyjson.Object) bool {
	v, _ := herdrState(a)
	switch x := v.(type) {
	case []any:
		return len(x) > 0
	case pyjson.Object:
		return len(x) > 0
	}
	return false
}
