package panes

import "testing"

// TestListed pins Listed to live()'s test in hooks/lead-stop.sh, a.get("agent_status") not in
// (None, "unknown"). Each want was recorded by running that expression in python3 over the case's
// JSON. If Listed folds a falsy status into unknown, as AgentState does, the "", 0 and false rows go
// red, and the lead-stop hook would let the lead stop while such an agent still runs. If it stops
// skipping a missing, null or unknown status, the first rows go red, and a pane herdr has lost would
// keep the lead from stopping.
func TestListed(t *testing.T) {
	cases := []struct {
		agent string
		want  bool
	}{
		{`{}`, false},
		{`{"agent_status":null}`, false},
		{`{"agent_status":"unknown"}`, false},
		{`{"name":"build-a-done"}`, false},
		{`{"agent_status":"working"}`, true},
		{`{"agent_status":"blocked"}`, true},
		{`{"agent_status":"idle"}`, true},
		{`{"agent_status":"done"}`, true},
		{`{"agent_status":""}`, true},
		{`{"agent_status":5}`, true},
		{`{"agent_status":0}`, true},
		{`{"agent_status":1.5}`, true},
		{`{"agent_status":false}`, true},
		{`{"agent_status":"Unknown"}`, true},
		{`{"agent_status":["unknown"]}`, true},
		// A retired name with a known status is live, where AgentState reads it Retired.
		{`{"name":"build-a-done","agent_status":"idle"}`, true},
		// A repeated key: json.loads keeps its last value, and so does pyjson.
		{`{"agent_status":"unknown","agent_status":"idle"}`, true},
		{`{"agent_status":"idle","agent_status":"unknown"}`, false},
		{`{"agent_status":"idle","agent_status":null}`, false},
	}
	for _, c := range cases {
		if got := Listed(agent(t, c.agent)); got != c.want {
			t.Errorf("Listed(%s) = %v; want %v", c.agent, got, c.want)
		}
	}
	// No agent: live() skips a pane herdr's list does not hold.
	if Listed(nil) {
		t.Error("Listed(nil) = true; want false")
	}
}
