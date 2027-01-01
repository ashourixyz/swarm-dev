package herdr

import (
	"context"
	"os/exec"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

var _ iface.Versions = Runner{}

// HerdrVersion runs herdr --version from PATH, stdin closed, and gives what it printed on stdout,
// as require_herdr_version read it with stderr dropped. herdr is killed once bound passes.
func (r Runner) HerdrVersion(bound time.Duration) (string, error) {
	ctx, cancel := context.WithTimeout(r.parent(), bound)
	defer cancel()
	out, _, err := run(ctx, exec.CommandContext(ctx, "herdr", "--version"))
	return string(out), err
}

// ClaudeVersion runs claude --version from PATH, stdin closed, and gives what it printed on stdout,
// as require_claude read it with stderr dropped. claude is killed once bound passes. With no claude
// on PATH it runs nothing and gives iface.ErrNotOnPath, as require_claude's command -v found none.
func (r Runner) ClaudeVersion(bound time.Duration) (string, error) {
	if _, err := exec.LookPath("claude"); err != nil {
		return "", iface.ErrNotOnPath
	}
	ctx, cancel := context.WithTimeout(r.parent(), bound)
	defer cancel()
	out, _, err := run(ctx, exec.CommandContext(ctx, "claude", "--version"))
	return string(out), err
}

// ClaudeLogin runs claude auth status --json from PATH with env as its whole environment, stdin closed, and
// gives its stdout, stderr and exit apart. claude is killed once bound passes.
func (r Runner) ClaudeLogin(env []string, bound time.Duration) iface.HerdrCall {
	ctx, cancel := context.WithTimeout(r.parent(), bound)
	defer cancel()
	cmd := exec.CommandContext(ctx, "claude", "auth", "status", "--json")
	cmd.Env = append([]string{}, env...) // never nil, which exec takes for this process's own
	return waitsRun(ctx, r, bound, cmd)
}

// ClaudeAgentsWithin runs claude agents --json from PATH, stdin closed, and gives its stdout, stderr
// and exit apart, as require_listed read them. claude is killed once bound passes.
func (r Runner) ClaudeAgentsWithin(bound time.Duration) iface.HerdrCall {
	ctx, cancel := context.WithTimeout(r.parent(), bound)
	defer cancel()
	return waitsRun(ctx, r, bound, exec.CommandContext(ctx, "claude", "agents", "--json"))
}
