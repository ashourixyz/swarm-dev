package herdr

import (
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

var _ iface.Prompts = Runner{}

// AgentPrompt runs herdr agent prompt target text from PATH. With a timeout over 0, as prompt_once
// sends a prompt, it adds --wait --until working --until blocked --timeout <timeout in ms> and kills
// herdr once shellsMargin past timeout passes; with 0, as deliver_prompt's once form sends one, it
// adds nothing and kills herdr once panesWait passes.
func (r Runner) AgentPrompt(target, text string, timeout time.Duration) iface.HerdrCall {
	if timeout <= 0 {
		return panesRun(r, panesWait, "agent", "prompt", target, text)
	}
	return panesRun(r, timeout+shellsMargin, "agent", "prompt", target, text,
		"--wait", "--until", "working", "--until", "blocked", "--timeout", shellsMs(timeout))
}

// AgentGet runs herdr agent get target from PATH, as agent_info reads an agent, killing herdr once
// panesWait passes.
func (r Runner) AgentGet(target string) iface.HerdrCall {
	return panesRun(r, panesWait, "agent", "get", target)
}
