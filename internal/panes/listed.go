package panes

import "github.com/redscaresu/swarm-dev/internal/pyjson"

// Listed is v0.40.0's lead-stop hook's test in live() of whether herdr lists the agent a with a known
// status: a.get("agent_status") not in (None, "unknown") (hooks/lead-stop.sh). It is false for no
// agent, for a status that is missing or null, and for "unknown". Every other value is true, an empty
// string, false, 0 and a number included, as live() counts them live.
//
// AgentState cannot answer this. With no session it folds every falsy status into Unknown, and it
// reads a -done name with an unknown status as Retired, where live() skips an unknown status and
// counts a retired agent's known one live.
func Listed(a pyjson.Object) bool {
	if a == nil {
		return false
	}
	v, ok := herdrState(a)
	if !ok || v == nil {
		return false
	}
	s, isString := v.(string)
	return !isString || s != Unknown // herdr's word for no status is AgentState's Unknown
}
