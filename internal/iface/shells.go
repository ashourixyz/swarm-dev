package iface

import "time"

// Shells types a line into a pane's shell and waits for its output, as clean_env does in
// bin/lib/agents.sh. It sits in its own file, so AgentRunner in iface.go is unchanged until a start
// story embeds it. herdr.Runner is its one implementation (internal/adapter/herdr).
type Shells interface {
	// PaneRun runs herdr pane run pane line, killing herdr once a short fixed bound passes.
	PaneRun(pane, line string) HerdrCall
	// PaneWaitOutput runs herdr pane wait-output pane --match match --timeout <timeout in ms>, killing
	// herdr only once a fixed margin past timeout passes, so herdr's own timeout ends it first.
	PaneWaitOutput(pane, match string, timeout time.Duration) HerdrCall
}
