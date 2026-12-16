package herdrwait

import "testing"

// AgentWaitStatus reads herdr agent wait's reply as bash's json read of
// d['result']['agent']['agent_status'] does: the status, or an error where that read fails.
func TestAgentWaitStatus(t *testing.T) {
	for _, c := range []struct {
		name, reply, want string
		fails             bool
	}{
		{name: "idle", reply: `{"id":"x","result":{"agent":{"pane_id":"w:7","agent_status":"idle"}}}` + "\n", want: Idle},
		{name: "blocked", reply: `{"result":{"agent":{"agent_status":"blocked"}}}`, want: Blocked},
		{name: "a status that is no string", reply: `{"result":{"agent":{"agent_status":null}}}`, want: ""},
		{name: "no status", reply: `{"result":{"agent":{}}}`, fails: true},
		{name: "no agent", reply: `{"result":{}}`, fails: true},
		{name: "not JSON", reply: `timeout`, fails: true},
		{name: "empty", reply: ``, fails: true},
		// agent.get reads agent_not_found as gone; herdr agent wait's reply has no result then, and
		// bash's read fails.
		{name: "an error reply", reply: `{"error":{"code":"agent_not_found","message":"no pane"}}`, fails: true},
		{name: "an error beside a result", reply: `{"error":{"code":"x"},"result":{"agent":{"agent_status":"idle"}}}`, fails: true},
	} {
		got, err := AgentWaitStatus([]byte(c.reply))
		if c.fails {
			if err == nil {
				t.Errorf("%s: AgentWaitStatus = %q, want an error", c.name, got)
			}
			continue
		}
		if err != nil || got != c.want {
			t.Errorf("%s: AgentWaitStatus = %q, %v; want %q", c.name, got, err, c.want)
		}
	}
}
