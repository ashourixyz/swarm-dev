package herdr

import (
	"context"
	"io"
	"os"
	"os/exec"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

var _ iface.Codex = Runner{}

// codexRun is one codex StartCodex started. code is set before exited, and done closes once the copy
// has ended too, so Wait reads code only after both.
type codexRun struct {
	pid    int
	exited atomic.Bool
	code   int
	done   chan struct{}
}

func (c *codexRun) Pid() int     { return c.pid }
func (c *codexRun) Exited() bool { return c.exited.Load() }
func (c *codexRun) Wait() int    { <-c.done; return c.code }

// StartCodex runs codex from PATH with start.Args, stdin from /dev/null and stdout and stderr one
// pipe, in this process's own process group. One goroutine copies the pipe to start.Log and start.Out,
// as tee does; another waits on codex at once, so it is reaped when it exits, then gives the copy up to
// start.Grace to end and closes the pipe. That ends a copy blocked on its read; one blocked writing to
// start.Out is left to end on its own, as codex_cleanup's kill of tee loses tee's write. The pipe is this file's own, not exec's with
// WaitDelay: exec's Wait reaps codex but returns only once its copy ends, which would leave Exited
// false through the grace while a child of codex holds the pipe.
func (r Runner) StartCodex(start iface.CodexStart) (iface.CodexRun, error) {
	log, err := os.OpenFile(start.Log, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return nil, err
	}
	pipe, w, err := os.Pipe()
	if err != nil {
		_ = log.Close()
		return nil, err
	}
	cmd := exec.Command("codex", start.Args...) // no-timeout: the caller stops codex at codex_minutes
	cmd.Stdout, cmd.Stderr = w, w
	err = cmd.Start()
	_ = w.Close() // codex holds its own copy
	if err != nil {
		_ = pipe.Close()
		_ = log.Close()
		return nil, err
	}
	run := &codexRun{pid: cmd.Process.Pid, done: make(chan struct{})}
	copied := make(chan struct{})
	go func() {
		_, _ = io.Copy(io.MultiWriter(log, start.Out), pipe)
		_ = pipe.Close() // a copy that failed to write leaves codex a closed pipe, as a dead tee does
		_ = log.Close()
		close(copied)
	}()
	go codexWait(cmd, run, codexCopy{copied, pipe, start.Grace})
	return run, nil
}

// codexCopy is the copy codexWait ends: its done channel, the pipe it reads and how long it may run on once codex has exited.
type codexCopy struct {
	done  <-chan struct{}
	pipe  *os.File
	grace time.Duration
}

// codexWait reaps cmd, sets run's code and Exited, then waits up to the grace for the copy to end,
// closes the pipe if it has not, and closes run's done. It never waits on the copy past the grace.
func codexWait(cmd *exec.Cmd, run *codexRun, cp codexCopy) {
	_ = cmd.Wait()
	run.code = codexExitCode(cmd.ProcessState)
	run.exited.Store(true)
	bound, cancel := context.WithTimeout(context.Background(), cp.grace)
	defer cancel()
	select {
	case <-cp.done:
	case <-bound.Done():
		_ = cp.pipe.Close() // ends the copy's read; the child that held the pipe gets EPIPE on its next write
	}
	close(run.done)
}

// codexExitCode is the exit code bash's wait gives for state: its exit status, or 128+N for signal N.
func codexExitCode(state *os.ProcessState) int {
	if ws, ok := state.Sys().(syscall.WaitStatus); ok && ws.Signaled() {
		return 128 + int(ws.Signal())
	}
	return state.ExitCode()
}
