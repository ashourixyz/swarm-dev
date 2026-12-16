package herdr

import (
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

var _ iface.Names = Runner{}

// RenameAgent runs herdr agent rename pane name from PATH, stdin closed and its output dropped, as
// retire_agent's `>/dev/null 2>&1` did. herdr is killed once bound passes, with its whole process
// group under Group. The error is for a herdr that could not start, that failed, or that bound cut
// short (it then wraps context.DeadlineExceeded).
func (r Runner) RenameAgent(pane, name string, bound time.Duration) error {
	return panesRun(r, bound, "agent", "rename", pane, name).Err
}
