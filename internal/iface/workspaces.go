package iface

import "time"

// Workspaces reads herdr's workspace and pane lists and makes and renames a workspace, as bash's
// herdr_workspaces, epic_workspace (bin/lib/build.sh) and lead_label (bin/lib/lifecycle.sh) did. It sits
// in its own file, so AgentRunner in iface.go is unchanged. herdr.Runner is its one implementation
// (internal/adapter/herdr). Each method kills herdr once bound passes.
type Workspaces interface {
	// WorkspaceList runs herdr workspace list and gives its stdout. The error is for a herdr that could
	// not start or that failed, and wraps context.DeadlineExceeded when bound cut it short.
	WorkspaceList(bound time.Duration) ([]byte, error)
	// PaneList runs herdr pane list and gives its stdout. The error is as WorkspaceList's.
	PaneList(bound time.Duration) ([]byte, error)
	// WorkspaceCreate runs herdr workspace create --label label --cwd cwd --no-focus.
	WorkspaceCreate(label, cwd string, bound time.Duration) HerdrCall
	// WorkspaceRename runs herdr workspace rename workspace label.
	WorkspaceRename(workspace, label string, bound time.Duration) HerdrCall
}
