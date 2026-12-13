package herdr

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

// Panes runs herdr pane list from PATH, stdin closed, and gives what it printed on stdout. herdr is
// killed once bound passes. The error is for a herdr that could not start or that failed, and wraps
// context.DeadlineExceeded when bound cut herdr short.
func (Runner) Panes(bound time.Duration) ([]byte, error) {
	return listsRun(bound, "pane", "list")
}

// Workspaces runs herdr workspace list from PATH, stdin closed, and gives what it printed on stdout.
// herdr is killed once bound passes. The error is for a herdr that could not start or that failed,
// and wraps context.DeadlineExceeded when bound cut herdr short.
func (Runner) Workspaces(bound time.Duration) ([]byte, error) {
	return listsRun(bound, "workspace", "list")
}

// Tabs runs a bare herdr tab list from PATH, with no workspace named, stdin closed, and gives what it
// printed on stdout. herdr is killed once bound passes. The error is for a herdr that could not start
// or that failed, and wraps context.DeadlineExceeded when bound cut herdr short.
func (Runner) Tabs(bound time.Duration) ([]byte, error) {
	return listsRun(bound, "tab", "list")
}

// listsRun runs herdr with args and gives its stdout. It returns once bound passes even when a child
// of herdr holds its output open. When bound cut herdr short, no output is given and the error wraps
// context.DeadlineExceeded, so a caller can tell a cut from a failure.
func listsRun(bound time.Duration, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), bound)
	defer cancel()
	out, _, err := run(ctx, exec.CommandContext(ctx, "herdr", args...))
	if err != nil && ctx.Err() != nil {
		return nil, fmt.Errorf("herdr %s cut at its %s bound: %w", strings.Join(args, " "), bound, context.DeadlineExceeded)
	}
	return out, err
}
