package herdr

import (
	"context"
	"os/exec"
)

// ClaudeAgents runs claude agents --json from PATH, stdin closed, and gives what it printed on
// stdout, for watch's waiting lines, as bash's claude_agents reads it. claude is killed when ctx or
// r.Ctx ends, and ClaudeAgents returns then even when a child of claude holds its output open: the
// caller's deadline bounds it. The error is for a claude that could not start, that failed, or that a
// context's end cut short; on a failed exit the output is still what claude printed.
func (r Runner) ClaudeAgents(ctx context.Context) ([]byte, error) {
	ctx, cancel := sleepJoin(r, ctx)
	defer cancel()
	out, _, err := run(ctx, exec.CommandContext(ctx, "claude", "agents", "--json"))
	return out, err
}
