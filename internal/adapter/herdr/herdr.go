// Package herdr is the one implementation of iface.AgentRunner. It runs the herdr program found on
// PATH, so the tests' stub herdr keeps working. It also runs ps and lsof from PATH, reads /proc for
// the files a process holds open, and dials herdr's unix socket for its event stream.
package herdr

import (
	"context"
	"os/exec"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// Runner runs the agents through herdr.
type Runner struct{}

var _ iface.AgentRunner = Runner{}

// Version runs herdr --version from PATH, stdin closed, and gives what it printed on stdout and
// stderr. herdr is killed once bound passes, and its output is read for at most bound after that. The
// error is for a herdr that could not start, that failed, or that bound cut short.
func (Runner) Version(bound time.Duration) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), bound)
	defer cancel()
	cmd := exec.CommandContext(ctx, "herdr", "--version")
	cmd.WaitDelay = bound
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// Agents runs herdr agent list from PATH, stdin closed, and gives what it printed on stdout. herdr is
// killed once bound passes, and its output is read for at most bound after that. The error is for a
// herdr that could not start, that failed, or that bound cut short.
func (Runner) Agents(bound time.Duration) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), bound)
	defer cancel()
	cmd := exec.CommandContext(ctx, "herdr", "agent", "list")
	cmd.WaitDelay = bound
	return cmd.Output()
}
