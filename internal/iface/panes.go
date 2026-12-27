package iface

import "time"

// Panes opens, names and closes herdr's tabs and panes, as internal/nextpane does for bash's next_pane
// (bin/lib/agents.sh). It sits in its own file, so AgentRunner in iface.go is unchanged until a start
// story embeds it. herdr.Runner is its one implementation (internal/adapter/herdr). Each method but
// PaneClose kills herdr once a short fixed bound passes (internal/nextpane's herdrWait, 5 s, once bash's LEAD_AGENTS_HERDR_WAIT);
// TabRename takes the runner's PanesWait in its place when that is set.
type Panes interface {
	// TabCreate runs herdr tab create --workspace workspace --cwd cwd --label label --no-focus and
	// gives the new tab's root pane, read from its stdout's result.root_pane.pane_id, or "" when that
	// is not there.
	TabCreate(workspace, cwd, label string) (pane string, call HerdrCall)
	// PaneSplit runs herdr pane split pane --direction direction --cwd cwd --no-focus and gives the
	// new pane, read from its stdout's result.pane.pane_id, or "" when that is not there.
	PaneSplit(pane, direction, cwd string) (newPane string, call HerdrCall)
	// PaneRename runs herdr pane rename pane name.
	PaneRename(pane, name string) HerdrCall
	// TabRename runs herdr tab rename tab label.
	TabRename(tab, label string) HerdrCall
	// TabClose runs herdr tab close tab.
	TabClose(tab string) HerdrCall
	// PaneClose runs herdr pane close pane and gives its stdout and stderr apart, killing herdr once
	// bound passes. The error is for a herdr that could not start, that failed, or that bound cut short.
	PaneClose(pane string, bound time.Duration) (stdout, stderr string, err error)
}

// HerdrCall is what one herdr run through Panes, Shells or Starts gave, its streams apart, so a caller
// builds bash's messages from them.
type HerdrCall struct {
	// Stdout and Stderr are what herdr printed on each. Both are empty when its bound cut it short.
	Stdout, Stderr string
	// Exit is herdr's exit code, or -1 when it did not exit on its own: Err then says why.
	Exit int
	// Err is nil on exit 0. Otherwise it is why herdr could not start, the cut (it wraps
	// context.DeadlineExceeded), or the failed exit.
	Err error
}
