// Package herdr is the one implementation of iface.AgentRunner. It runs the herdr program found on
// PATH, so the tests' stub herdr keeps working, and for AgentsFrom the herdr its caller names. It
// also runs ps and lsof from PATH, reads /proc for the files a process holds open, and dials herdr's unix socket for its event stream. It runs the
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

// Runner runs the agents through herdr. With Group, each call through herdrStop or listsRun starts
// herdr in a process group of its own and its bound kills that whole group, as bash's within does, so
// nothing herdr started (a stub's sleep) runs on past it. Ctx, when set, is the parent of each run's context: once it ends, a run in
// flight is killed as its bound would kill it, and a run not yet started fails at once. A report's
// signal catch (cmd/swarm/signals.go) ends it on TERM, HUP or INT. nil is context.Background().
// Pgid, when over 0, is a process group each herdr start joins in place of Group's own, so a caller's
// guard group (upgrade's) holds each call through herdrStop; it is never set with Group. Grace, when over 0 and Group
// is not set, has a run's end send herdr TERM in place of the KILL, and KILL it once Grace passes after
// that, as upgrade_end_group gives a call UPGRADE_KILL_SECONDS; a run returns by then only while
// Grace is under procsReapBound. PanesWait, when over 0, is TabRename's bound in place of panesWait, for
// the lead's label, whose bound the user sets. Each field is off at its zero value. herdrStop applies
// Group, Pgid and Grace.
type Runner struct {
	Group     bool
	Ctx       context.Context
	Pgid      int
	Grace     time.Duration
	PanesWait time.Duration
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
// error is for a herdr that could not start, that failed, or that bound cut short. Group, Pgid and
// Grace act as herdrStop says.
func (r Runner) Version(bound time.Duration) (string, error) {
	ctx, cancel := context.WithTimeout(r.parent(), bound)
	defer cancel()
	cmd := exec.CommandContext(ctx, "herdr", "--version")
	cmd.WaitDelay = bound
	herdrStop(r, cmd)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// Agents runs herdr agent list from PATH, stdin closed, and gives what it printed on stdout. herdr is
// killed once bound passes, and its output is read for at most bound after that. The error is for a
// herdr that could not start, that failed, or that bound cut short. Group, Pgid and Grace act as
// herdrStop says.
func (r Runner) Agents(bound time.Duration) ([]byte, error) {
	return r.herdrAgentList("herdr", bound)
}

var _ iface.HookHerdr = Runner{}

// AgentsFrom is Agents run from program in place of herdr on PATH, as the hooks run the herdr
// HERDR_BIN_PATH names. Group, Pgid and Grace act as herdrStop says.
func (r Runner) AgentsFrom(program string, bound time.Duration) ([]byte, error) {
	return r.herdrAgentList(program, bound)
}

// herdrAgentList is the one start of Agents and AgentsFrom: program agent list, killed once bound
// passes, its output read for at most bound after that, under herdrStop's fields.
func (r Runner) herdrAgentList(program string, bound time.Duration) ([]byte, error) {
	ctx, cancel := context.WithTimeout(r.parent(), bound)
	defer cancel()
	cmd := exec.CommandContext(ctx, program, "agent", "list") // no-timeout: program is herdr on PATH or the herdr HERDR_BIN_PATH names, and ctx, made above from bound, bounds it
	cmd.WaitDelay = bound
	herdrStop(r, cmd)
	return cmd.Output()
}

// herdrGroupKill puts cmd in a process group of its own, and has its context's end send that whole
// group SIGKILL, as within's kill -KILL of the negative pid does.
func herdrGroupKill(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
}

// herdrStop sets how cmd, made with exec.CommandContext, starts and ends from r's fields. With
// r.Pgid it joins that process group. With r.Group and no Pgid it gets a group of its own, and its
// context's end KILLs that group whole at once (herdrGroupKill), whatever r.Grace says: exec's KILL
// after a grace would reach herdr alone. Otherwise r.Grace has the end send herdr TERM, and exec KILLs
// herdr once Grace passes after it (cmd.WaitDelay). With no field set cmd is left as it is.
func herdrStop(r Runner, cmd *exec.Cmd) {
	if r.Pgid <= 0 && r.Group {
		herdrGroupKill(cmd)
		return
	}
	if r.Pgid > 0 {
		cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true, Pgid: r.Pgid}
	}
	if r.Grace > 0 {
		cmd.Cancel = func() error { return cmd.Process.Signal(syscall.SIGTERM) }
		cmd.WaitDelay = r.Grace
	}
}
