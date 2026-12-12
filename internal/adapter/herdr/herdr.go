// Package herdr is the one implementation of iface.AgentRunner. It runs the herdr program found on
// PATH, so the tests' stub herdr keeps working. It also runs ps and lsof from PATH, reads /proc for
// the files a process holds open, and dials herdr's unix socket for its event stream.
package herdr

import (
	"context"
	"os/exec"
	"syscall"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// Runner runs the agents through herdr. With Group, Agents starts herdr in a process group of its own
// and its bound kills that whole group, as bash's within does, so nothing herdr started (a stub's
// sleep) runs on past it.
type Runner struct {
	Group bool
}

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
func (r Runner) Agents(bound time.Duration) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), bound)
	defer cancel()
	cmd := exec.CommandContext(ctx, "herdr", "agent", "list")
	cmd.WaitDelay = bound
	if r.Group {
		herdrGroupKill(cmd)
	}
	return cmd.Output()
}

// herdrGroupKill puts cmd in a process group of its own, and has its context's end send that whole
// group SIGKILL, as within's kill -KILL of the negative pid does.
func herdrGroupKill(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
}
