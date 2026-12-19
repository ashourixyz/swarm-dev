package herdr

import "github.com/redscaresu/swarm-dev/internal/iface"

var _ iface.Tabs = Runner{}

// TabList runs herdr tab list --workspace workspace from PATH, stdin closed, and gives what it
// printed on stdout, as tab_ids reads it. herdr is killed once panesWait passes, with its whole
// process group under Group. The error is as Tabs' is: a herdr that could not start or that failed,
// or a cut, which wraps context.DeadlineExceeded.
func (r Runner) TabList(workspace string) ([]byte, error) {
	return listsRun(r.parent(), r.Group, panesWait, "tab", "list", "--workspace", workspace)
}
