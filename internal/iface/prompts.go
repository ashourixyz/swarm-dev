package iface

import "time"

// Prompts sends an agent a prompt and reads its state, as deliver_prompt does in bin/lib/agents.sh.
// It sits in its own file, so AgentRunner in iface.go is unchanged. herdr.Runner is its one
// implementation (internal/adapter/herdr).
type Prompts interface {
	// AgentPrompt runs herdr agent prompt target text. With a timeout over 0 it adds --wait --until
	// working --until blocked --timeout <timeout in ms> and kills herdr only once a fixed margin past
	// timeout passes, so herdr's own timeout ends it first. With 0 (deliver_prompt's once form) it
	// adds nothing and kills herdr once a short fixed bound passes.
	AgentPrompt(target, text string, timeout time.Duration) HerdrCall
	// AgentGet runs herdr agent get target, killing herdr once a short fixed bound passes.
	AgentGet(target string) HerdrCall
}
