package herdr

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

var _ iface.Waits = Runner{}

// errWaitsBound is the error for a bound that is not positive: herdr is never started.
var errWaitsBound = errors.New("herdr's bound is not positive")

// AgentWait runs herdr agent wait pane --timeout timeoutMs from PATH, as wait's agent_wait does,
// killing herdr once bound passes. Its stdout and stderr stay apart, so the caller can read stderr
// for herdr's "timeout" as timed_out does.
func (r Runner) AgentWait(pane string, timeoutMs int, bound time.Duration) iface.HerdrCall {
	if bound <= 0 {
		return waitsRefused()
	}
	ctx, cancel := context.WithTimeout(r.parent(), bound)
	defer cancel()
	return waitsRun(ctx, r, bound, exec.CommandContext(ctx, "herdr", "agent", "wait", pane, "--timeout", strconv.Itoa(timeoutMs)))
}

// AgentWaitIdle runs herdr agent wait pane --until idle --until done --timeout timeoutMs from PATH, as
// upgrade_idle wakes on an agent's turn's end, killing herdr once bound passes.
func (r Runner) AgentWaitIdle(pane string, timeoutMs int64, bound time.Duration) iface.HerdrCall {
	if bound <= 0 {
		return waitsRefused()
	}
	ctx, cancel := context.WithTimeout(r.parent(), bound)
	defer cancel()
	return waitsRun(ctx, r, bound, exec.CommandContext(ctx, "herdr", "agent", "wait", pane, "--until", "idle", "--until", "done",
		"--timeout", strconv.FormatInt(timeoutMs, 10)))
}

// SendKeysEach runs herdr pane send-keys pane <key>... from PATH, each key its own argument, as
// upgrade_one sends ctrl+c ctrl+c, killing herdr once bound passes.
func (r Runner) SendKeysEach(pane string, keys []string, bound time.Duration) iface.HerdrCall {
	if bound <= 0 {
		return waitsRefused()
	}
	ctx, cancel := context.WithTimeout(r.parent(), bound)
	defer cancel()
	return waitsRun(ctx, r, bound, exec.CommandContext(ctx, "herdr", append([]string{"pane", "send-keys", pane}, keys...)...))
}

// SendKeys runs herdr pane send-keys pane keys from PATH, keys one argument as wait's dialog answer
// passes it, killing herdr once bound passes.
func (r Runner) SendKeys(pane, keys string, bound time.Duration) iface.HerdrCall {
	if bound <= 0 {
		return waitsRefused()
	}
	ctx, cancel := context.WithTimeout(r.parent(), bound)
	defer cancel()
	return waitsRun(ctx, r, bound, exec.CommandContext(ctx, "herdr", "pane", "send-keys", pane, keys))
}

// ProcessInfo runs herdr pane process-info --pane pane from PATH, as test_running and the longest
// child read it, killing herdr once bound passes. The caller reads its Stdout.
func (r Runner) ProcessInfo(pane string, bound time.Duration) iface.HerdrCall {
	if bound <= 0 {
		return waitsRefused()
	}
	ctx, cancel := context.WithTimeout(r.parent(), bound)
	defer cancel()
	return waitsRun(ctx, r, bound, exec.CommandContext(ctx, "herdr", "pane", "process-info", "--pane", pane))
}

// waitsRefused is the call a bound that is not positive gives: herdr never started.
func waitsRefused() iface.HerdrCall {
	return iface.HerdrCall{Exit: -1, Err: errWaitsBound}
}

// waitsRun runs cmd, made on ctx (r's parent under bound), stdin closed, and gives its stdout, stderr
// and exit apart, as panesRun does. With r.Group, herdr runs in a process group of its own and the
// cut kills that whole group; Pgid and Grace act as herdrStop says. Once bound passes nothing is given, and Err wraps
// context.DeadlineExceeded; a parent that ended first gives its own error.
func waitsRun(ctx context.Context, r Runner, bound time.Duration, cmd *exec.Cmd) iface.HerdrCall {
	herdrStop(r, cmd)
	out, errOut, err := run(ctx, cmd)
	call := iface.HerdrCall{Stdout: string(out), Stderr: string(errOut), Exit: -1, Err: err}
	var exit *exec.ExitError
	switch {
	case err == nil:
		call.Exit = 0
	case r.parent().Err() != nil:
		call.Err = r.parent().Err()
	case ctx.Err() != nil:
		call.Err = fmt.Errorf("herdr %s cut at its %s bound: %w", strings.Join(cmd.Args[1:], " "), bound, context.DeadlineExceeded)
	case errors.As(err, &exit):
		call.Exit = exit.ExitCode()
	}
	return call
}
