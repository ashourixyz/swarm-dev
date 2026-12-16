package herdrwait

import (
	"fmt"

	"github.com/redscaresu/swarm-dev/internal/pyjson"
)

// AgentWaitStatus is the agent status in reply, what herdr agent wait printed, so internal/waitagent
// reads it through agentStatus, the one place here that may. A reply that is not JSON, that carries an
// error, or that has no result.agent.agent_status is an error, as bash's json read of it fails; a
// status that is not a string is "".
func AgentWaitStatus(reply []byte) (string, error) {
	v, err := pyjson.Decode(reply)
	if err != nil {
		return "", err
	}
	code, err := errorCode(v)
	if err != nil {
		return "", err
	}
	if code != "" {
		return "", fmt.Errorf("herdr agent wait answered with error %q", code)
	}
	return agentStatus(v)
}
