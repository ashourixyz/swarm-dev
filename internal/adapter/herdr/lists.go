package herdr

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

// Panes runs herdr pane list from PATH, stdin closed, and gives what it printed on stdout. herdr is
// killed once bound passes, with its whole process group under Group. The error is for a herdr that could not start or that failed, and wraps
// context.DeadlineExceeded when bound cut herdr short.
func (r Runner) Panes(bound time.Duration) ([]byte, error) {
	return listsRun(r.parent(), r.Group, bound, "pane", "list")
}

// Workspaces runs herdr workspace list from PATH, stdin closed, and gives what it printed on stdout.
// herdr is killed once bound passes, with its whole process group under Group. The error is for a
// herdr that could not start or that failed, and wraps context.DeadlineExceeded when bound cut herdr
// short.
func (r Runner) Workspaces(bound time.Duration) ([]byte, error) {
	return listsRun(r.parent(), r.Group, bound, "workspace", "list")
}

// Tabs runs a bare herdr tab list from PATH, with no workspace named, stdin closed, and gives what it
// printed on stdout. herdr is killed once bound passes, with its whole process group under Group. The
// error is for a herdr that could not start or that failed, and wraps context.DeadlineExceeded when
// bound cut herdr short.
func (r Runner) Tabs(bound time.Duration) ([]byte, error) {
	return listsRun(r.parent(), r.Group, bound, "tab", "list")
}

// listsRun runs herdr with args under parent and gives its stdout. It returns once bound passes and
// herdr is reaped, even when a child of herdr holds its output open. With group, herdr runs in a process group of its own and
// the cut kills that whole group, as bash's within does, so no child of herdr runs on past it. When
// bound cut herdr short, no output is given and the error wraps context.DeadlineExceeded, so a caller
// can tell a cut from a failure; a parent that ended first gives its own error.
func listsRun(parent context.Context, group bool, bound time.Duration, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(parent, bound)
	defer cancel()
	cmd := exec.CommandContext(ctx, "herdr", args...)
	if group {
		herdrGroupKill(cmd)
	}
	out, _, err := run(ctx, cmd)
	if err != nil && parent.Err() != nil {
		return nil, parent.Err()
	}
	if err != nil && ctx.Err() != nil {
		return nil, fmt.Errorf("herdr %s cut at its %s bound: %w", strings.Join(args, " "), bound, context.DeadlineExceeded)
	}
	return out, err
}
