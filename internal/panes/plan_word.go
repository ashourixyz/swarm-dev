package panes

import "github.com/redscaresu/swarm-dev/internal/pyjson"

// PlanOther is PlanWord's word for a status that is truthy but no string, such as a number or a list.
// It is none of herdr's words, and holds no space, so it reads as one word.
const PlanOther = "?"

// PlanWord is herdr's status for the agent a as plan_lines' Python printed it into its live list
// (bin/lib/lifecycle.sh), and as list_field <name> agent_status prints it for the stuck: lines
// (cmd/swarm/lead_stuck.go): a.get("agent_status") or "unknown". A missing or falsy status ("", 0,
// false, null, an empty list or object) is Unknown, and a string is itself. Any other value is
// PlanOther, as neither reader acts on one: Python's str of it is never idle, done, working or unknown.
//
// AgentState cannot answer this: it reads herdr's blocked as Waiting and a -done name as Retired,
// where plan_lines takes herdr's word as given. A nil a has no status, and so is Unknown.
func PlanWord(a pyjson.Object) string {
	v, _ := herdrState(a)
	if !truthy(v) {
		return Unknown
	}
	if s, ok := v.(string); ok {
		return s
	}
	return PlanOther
}
