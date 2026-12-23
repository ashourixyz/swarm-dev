package rules

import (
	"context"
	"os/exec"
)

// claudePlugin starts claude with no context, as plugin.go's Claude did before its reason.
func claudePlugin() {
	_ = exec.Command("claude", "plugin", "update", "swarm-dev")
}

// claudeAgents starts claude under its caller's context, as claude.go's ClaudeAgents did before its reason.
func claudeAgents(ctx context.Context) {
	_ = exec.CommandContext(ctx, "claude", "agents", "--json")
}
