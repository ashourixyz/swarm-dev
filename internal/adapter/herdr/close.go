package herdr

import (
	"context"
	"os/exec"
	"time"
)

// PaneClose runs herdr pane close <pane> from PATH, stdin closed, and gives what it printed on stdout
// and on stderr apart. herdr is killed once bound passes, and PaneClose returns then even when a child
// of herdr holds its output open; nothing is given then. The error is for a herdr that could not
// start, that failed, or that bound cut short; on a failed exit the output is still what herdr printed.
func (Runner) PaneClose(pane string, bound time.Duration) (stdout, stderr string, err error) {
	ctx, cancel := context.WithTimeout(context.Background(), bound)
	defer cancel()
	out, errOut, err := run(ctx, exec.CommandContext(ctx, "herdr", "pane", "close", pane))
	return string(out), string(errOut), err
}
