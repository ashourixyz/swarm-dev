package main

import (
	"io"
	"strconv"

	"github.com/redscaresu/swarm-dev/internal/screen"
)

// usageLimitNone is _usage-limit's exit code when the screen is not on the usage limit, and when it
// cannot read its stdin or write its line.
const usageLimitNone = 1

// paneNotClear is _pane-clear's exit code when the screen is not clear, and when it cannot read its
// stdin. bash's pane_clear keeps 2 for a pane herdr could not read.
const paneNotClear = 1

// paneShows starts _pane-clear's line, before screen.ClearWhy's clause.
const paneShows = "its pane shows "

func init() {
	// bash's pane_clear (bin/lib/agents.sh) runs _pane-clear, on one read of a pane; _usage-limit ran for
	// bash's usage_state, which the wait (wait.go) now reads in process.
	register("_usage-limit", entry{run: usageLimit})
	register("_pane-clear", entry{run: paneClear})
}

// usageLimit is the _usage-limit entry, which bash's usage_state ran as `binary_run _usage-limit`
// with a pane's screen on stdin. On Claude Code's usage limit (screen.UsageLimit) it prints
// `dialog <option>` or `waiting` on one line and exits 0. On any other screen it prints nothing and
// exits usageLimitNone, and so it does when stdin cannot be read. With any argument it exits exitUsage
// with one line.
func usageLimit(c *call) int {
	if len(c.args) != 0 {
		return c.die(exitUsage, "_usage-limit takes no argument, and was given "+strconv.Itoa(len(c.args)))
	}
	text, err := io.ReadAll(c.stdin)
	if err != nil {
		return c.die(usageLimitNone, "cannot read the pane's screen: "+err.Error())
	}
	kind, option := screen.UsageLimit(string(text))
	if kind == "" {
		return usageLimitNone
	}
	line := kind
	if option != "" {
		line += " " + option
	}
	if _, err := io.WriteString(c.stdout, line+"\n"); err != nil {
		return c.die(usageLimitNone, "cannot write the usage limit: "+err.Error())
	}
	return 0
}

// paneClear is the _pane-clear entry, which bash's pane_clear runs as `binary_run _pane-clear` with a
// pane's screen on stdin. It prints nothing and exits 0 when the screen is clear (screen.ClearWhy
// gives ""). Otherwise it prints `its pane shows <why>` and exits paneNotClear; one it cannot read
// exits paneNotClear with one line on stderr. With any argument it exits exitUsage with one line.
func paneClear(c *call) int {
	if len(c.args) != 0 {
		return c.die(exitUsage, "_pane-clear takes no argument, and was given "+strconv.Itoa(len(c.args)))
	}
	text, err := io.ReadAll(c.stdin)
	if err != nil {
		return c.die(paneNotClear, "cannot read the pane's screen: "+err.Error())
	}
	why := screen.ClearWhy(string(text))
	if why == "" {
		return 0
	}
	// A stdout that fails to take the line still leaves the pane not clear: the exit code says so.
	_, _ = io.WriteString(c.stdout, paneShows+why+"\n")
	return paneNotClear
}
