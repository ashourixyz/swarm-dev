// The herdr adapter also runs claude in a restored pane (iface.Restorer), on this process's own
// terminal and in its own group, and names that terminal.

package herdr

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"os/signal"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// restoreClaude is the one program RunAttached runs.
const restoreClaude = "claude"

// restoreDefaultPath is the PATH claude is looked up on when env holds none: Python's os.defpath.
const restoreDefaultPath = "/bin:/usr/bin"

// restoreTTYBound is how long TTYName's tty may take before it is killed. It makes a few system
// calls, so it ends in milliseconds; the bound only holds a tty that hangs.
const restoreTTYBound = 5 * time.Second

var _ iface.Restorer = Runner{}

// RunAttached runs claude, found on env's PATH, with args and env alone, on this process's stdin,
// stdout and stderr and in its group, and passes it each TERM, HUP and INT this process gets until it
// ends. One that lands before claude starts is passed once it has. r's fields are not read.
//
// ponytail: only claude's end is seen, not its stop, so a claude that stops itself alone leaves this
// process waiting and the pane's shell with no prompt; wait with WUNTRACED and stop with it if a
// restored pane needs job control.
func (r Runner) RunAttached(args, env []string) iface.StartResult {
	sigs := restoreSignals()
	caught := make(chan os.Signal, len(sigs))
	if len(sigs) > 0 { // Notify with no signals would catch every one
		signal.Notify(caught, sigs...)
		defer signal.Stop(caught)
	}
	cmd, err := restoreStart(args, env)
	if err != nil {
		return iface.StartResult{Exit: -1, NoStart: err}
	}
	var waitErr error
	waited := make(chan struct{})
	go func() {
		waitErr = cmd.Wait()
		close(waited)
	}()
	for {
		select {
		case s := <-caught:
			_ = cmd.Process.Signal(s) // a claude already ended needs none
		case <-waited:
			return pluginExited(cmd.ProcessState, waitErr)
		}
	}
}

// restoreSignals is the signals RunAttached passes on, less those this process has ignored: catching
// one would undo the ignore, and claude inherits it, as it did under os.execvpe. Go reads a signal
// ignored before the process started only for INT and HUP (signal.Ignored), so a TERM ignored there
// is caught and passed on.
func restoreSignals() []os.Signal {
	sigs := []os.Signal{syscall.SIGTERM, syscall.SIGHUP, syscall.SIGINT}
	return slices.DeleteFunc(sigs, signal.Ignored)
}

// restoreStart starts claude from the first folder of env's PATH that holds one that starts, as
// os.execvpe does: it tries each in turn, and a folder without it, or a file that is no program, moves
// on to the next. With none started the error is the first that says more than that nothing is there,
// such as a claude this user may not run, else the last.
func restoreStart(args, env []string) (*exec.Cmd, error) {
	var why, last error
	for _, dir := range restoreDirs(env) {
		cmd, err := restoreTry(dir, args, env)
		if err == nil {
			return cmd, nil
		}
		last = err
		if why == nil && !errors.Is(err, syscall.ENOENT) && !errors.Is(err, syscall.ENOTDIR) {
			why = err
		}
	}
	if why != nil {
		return nil, why
	}
	return nil, last
}

// restoreDirs is the folders of env's PATH, the last PATH in env, or restoreDefaultPath's when env has
// none. An empty one is the current folder, as os.execvpe takes it, so there is always at least one.
func restoreDirs(env []string) []string {
	path := restoreDefaultPath
	for _, kv := range env {
		if v, ok := strings.CutPrefix(kv, "PATH="); ok {
			path = v
		}
	}
	return strings.Split(path, ":")
}

// restoreTry starts the claude in dir, the current folder when dir is empty, with args and env.
func restoreTry(dir string, args, env []string) (*exec.Cmd, error) {
	cmd := exec.Command(restoreClaude, args...) // no-timeout: an attached agent runs until its user ends it
	cmd.Path, cmd.Err = restoreClaude, nil      // Command looked on this process's PATH
	if dir != "" {
		cmd.Path = dir + "/" + restoreClaude
	}
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	cmd.Env = append([]string{}, env...) // never nil, which would give claude this process's own
	return cmd, cmd.Start()
}

// TTYName runs tty from PATH on this process's stdin and gives the terminal it names, or "" when it
// exits non-zero, as it does for a stdin that is no terminal, could not run, or outlasted
// restoreTTYBound.
func (r Runner) TTYName() string {
	ctx, cancel := context.WithTimeout(r.parent(), restoreTTYBound)
	defer cancel()
	cmd := exec.CommandContext(ctx, "tty")
	cmd.Stdin = os.Stdin
	out, _, err := run(ctx, cmd)
	if err != nil {
		return ""
	}
	return strings.TrimSuffix(string(out), "\n")
}
