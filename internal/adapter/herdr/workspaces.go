package herdr

import (
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

var _ iface.Workspaces = Runner{}

// WorkspaceList runs herdr workspace list from PATH, stdin closed, and gives its stdout, as Workspaces
// does: herdr is killed once bound passes, and the error wraps context.DeadlineExceeded on that cut.
func (r Runner) WorkspaceList(bound time.Duration) ([]byte, error) {
	return listsRun(r.parent(), r.Group, bound, "workspace", "list")
}

// PaneList runs herdr pane list from PATH, stdin closed, and gives its stdout, as Panes does.
func (r Runner) PaneList(bound time.Duration) ([]byte, error) {
	return listsRun(r.parent(), r.Group, bound, "pane", "list")
}

// WorkspaceCreate runs herdr workspace create --label label --cwd cwd --no-focus from PATH, stdin
// closed, and gives its streams and exit apart, killing herdr once bound passes.
func (r Runner) WorkspaceCreate(label, cwd string, bound time.Duration) iface.HerdrCall {
	return panesRun(r, bound, "workspace", "create", "--label", label, "--cwd", cwd, "--no-focus")
}

// WorkspaceRename runs herdr workspace rename workspace label from PATH, stdin closed, and gives its
// streams and exit apart, killing herdr once bound passes.
func (r Runner) WorkspaceRename(workspace, label string, bound time.Duration) iface.HerdrCall {
	return panesRun(r, bound, "workspace", "rename", workspace, label)
}
