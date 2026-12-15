package herdr

import (
	"context"
	"os/exec"
	"strconv"
	"time"
)

// PidCommand runs ps -p <pid> -ww -o command= from PATH, stdin closed, and gives what it printed on
// stdout: the command line of process pid, whole however long. ps is killed once bound passes. The
// error is for a ps that could not start, that failed (as it does for a pid that is gone), or that
// bound cut short.
func (r Runner) PidCommand(pid int, bound time.Duration) (string, error) {
	ctx, cancel := context.WithTimeout(r.parent(), bound)
	defer cancel()
	out, _, err := run(ctx, exec.CommandContext(ctx, "ps", "-p", strconv.Itoa(pid), "-ww", "-o", "command="))
	return string(out), err
}
