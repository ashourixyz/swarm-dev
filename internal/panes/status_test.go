package panes

import (
	"testing"

	"github.com/redscaresu/swarm-dev/internal/pyjson"
)

// TestStatus pins Status to herdr's agent_status as herdr gave it: a word, a null or a number as is,
// and no status as missing. If Status folded a missing or falsy status into Unknown, as AgentState
// does, Wanted would read an own pane with no status as unknown and skip the prompt lines it wants.
func TestStatus(t *testing.T) {
	cases := []struct {
		agent string
		want  any
		has   bool
	}{
		{`{}`, nil, false},
		{`{"agent_status":null}`, nil, true},
		{`{"agent_status":"idle"}`, "idle", true},
		{`{"agent_status":""}`, "", true},
		{`{"agent_status":0}`, int64(0), true},
	}
	for _, c := range cases {
		v, err := pyjson.Decode([]byte(c.agent))
		if err != nil {
			t.Fatal(err)
		}
		got, has := Status(v.(pyjson.Object))
		if got != c.want || has != c.has {
			t.Errorf("Status(%s) = %#v, %v; want %#v, %v", c.agent, got, has, c.want, c.has)
		}
	}
}
