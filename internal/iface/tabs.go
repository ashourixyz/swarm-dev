package iface

// Tabs lists one herdr workspace's tabs, as bash's tab_ids runs herdr tab list --workspace
// (bin/lib/lifecycle.sh). It sits in its own file, so AgentRunner in iface.go is unchanged.
// herdr.Runner is its one implementation (internal/adapter/herdr), which kills herdr once its short
// fixed bound passes.
type Tabs interface {
	// TabList runs herdr tab list --workspace workspace and gives its stdout. The error is for a
	// herdr that could not start, that failed or that its bound cut short.
	TabList(workspace string) ([]byte, error)
}
