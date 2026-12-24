package herdr

import (
	"context"
	"os/exec"
	"time"
)

// ReadPane runs herdr agent read <pane> --source recent-unwrapped from PATH, stdin closed, and gives
// what it printed on stdout. herdr is killed once bound passes, and ReadPane returns then even when a
// child of herdr holds its output open. cut reports that bound passed before herdr and its output
// were done, or was not positive so herdr never started; the text is then
// empty, as status's pane read gives on a timeout. The error is for a herdr that could not start,
// that failed, or that bound cut short; on a failed exit the text is still what herdr printed. With
// r.Group the cut kills herdr's whole process group; Pgid and Grace act as herdrStop says.
func (r Runner) ReadPane(pane string, bound time.Duration) (string, bool, error) {
	ctx, cancel := context.WithTimeout(r.parent(), bound)
	defer cancel()
	cmd := exec.CommandContext(ctx, "herdr", "agent", "read", pane, "--source", "recent-unwrapped")
	herdrStop(r, cmd)
	out, _, err := run(ctx, cmd)
	if err != nil && ctx.Err() != nil {
		return "", true, err
	}
	return string(out), false, err
}
