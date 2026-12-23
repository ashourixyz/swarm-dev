// Package herdr is the one implementation of iface.AgentRunner. It runs the herdr program found on
// PATH, so the tests' stub herdr keeps working. It also runs ps and lsof from PATH, reads /proc for
// the files a process holds open, and dials herdr's unix socket for its event stream. It runs the
// claude program found on PATH too, for its version and its list of sessions (versions.go, claude.go),
// and the codex program found on PATH, its output logged and copied as tee does (codex.go).
package herdr

import (
	"context"
	"os/exec"
	"syscall"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// Runner runs the agents through herdr. With Group, Agents and ReadPane start herdr in a process group of its own
// and their bound kills that whole group, as bash's within does, so nothing herdr started (a stub's
// sleep) runs on past it. Ctx, when set, is the parent of each run's context: once it ends, a run in
// flight is killed as its bound would kill it, and a run not yet started fails at once. A report's
// signal catch (cmd/swarm/signals.go) ends it on TERM, HUP or INT. nil is context.Background().
type Runner struct {
	Group bool
	Ctx   context.Context
}

// parent is r.Ctx, or context.Background() when it is nil.
func (r Runner) parent() context.Context {
	if r.Ctx == nil {
		return context.Background()
	}
	return r.Ctx
}

var _ iface.AgentRunner = Runner{}

// Version runs herdr --version from PATH, stdin closed, and gives what it printed on stdout and
// stderr. herdr is killed once bound passes, and its output is read for at most bound after that. The
// error is for a herdr that could not start, that failed, or that bound cut short.
func (r Runner) Version(bound time.Duration) (string, error) {
	ctx, cancel := context.WithTimeout(r.parent(), bound)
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
	ctx, cancel := context.WithTimeout(r.parent(), bound)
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
