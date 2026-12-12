package panes

import "testing"

// TestPlanWord pins PlanWord to plan_lines' a.get("agent_status") or "unknown". Each want for a
// string was recorded by running that expression in python3 over the case's JSON. If PlanWord folded
// blocked into WAITING, or a -done name into retired, as AgentState does, those rows go red, and a
// plan agent herdr shows idle or done would get no plan-missing: line. If it stopped folding a falsy
// status into unknown, the "", 0, false and null rows go red. If it passed a number on as a word, the
// number rows go red.
func TestPlanWord(t *testing.T) {
	cases := []struct {
		agent string
		want  string
	}{
		{`{}`, "unknown"},
		{`{"agent_status":null}`, "unknown"},
		{`{"agent_status":""}`, "unknown"},
		{`{"agent_status":0}`, "unknown"},
		{`{"agent_status":false}`, "unknown"},
		{`{"agent_status":[]}`, "unknown"},
		{`{"agent_status":"working"}`, "working"},
		{`{"agent_status":"idle"}`, "idle"},
		{`{"agent_status":"done"}`, "done"},
		{`{"agent_status":"blocked"}`, "blocked"},
		{`{"name":"critic-e-done","agent_status":"idle"}`, "idle"},
		{`{"agent_status":"idle now"}`, "idle now"},
		{`{"agent_status":5}`, PlanOther},
		{`{"agent_status":1.5}`, PlanOther},
		{`{"agent_status":true}`, PlanOther},
		{`{"agent_status":["idle"]}`, PlanOther},
		{`{"agent_status":{"a":"idle"}}`, PlanOther},
		{`{"agent_status":"idle","agent_status":"done"}`, "done"},
	}
	for _, c := range cases {
		if got := PlanWord(agent(t, c.agent)); got != c.want {
			t.Errorf("PlanWord(%s) = %q; want %q", c.agent, got, c.want)
		}
	}
	if got := PlanWord(nil); got != Unknown {
		t.Errorf("PlanWord(nil) = %q; want %q", got, Unknown)
	}
}
