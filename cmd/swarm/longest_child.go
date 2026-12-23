package main

import (
	"strconv"

	"github.com/redscaresu/swarm-dev/internal/adapter/herdr"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/longestchild"
)

// longestChildArgs is how many arguments _longest-child takes: <process info> <last own work>.
const longestChildArgs = 2

// exitLongestChild is _longest-child's exit when it can print no line, as python3 exited 1 on an error
// longest_child.py did not catch.
const exitLongestChild = 1

func init() {
	// bash's longest_child ran it; the wait (wait.go) now reads longestchild.Line in process, and the
	// fixtures run the entry.
	register("_longest-child", entry{needsFrame: true, run: func(c *call) int {
		return longestChildCmd(c, herdr.Runner{})
	}})
}

// longestChildCmd is the _longest-child entry, which bash's longest_child ran as
// `binary_run _longest-child <process info> <last own work>`: herdr's process info for a builder's
// pane, and its session's last own work (session_mtime's epoch, or empty). It prints
// longestchild.Line's one line, read through runner's ps and the real clock, and exits 0. It writes
// nothing. On input the Python raised on, it prints no line and exits exitLongestChild with one line
// on stderr, and bash prints its fallback line. With any other number of arguments it exits exitUsage
// with one line.
func longestChildCmd(c *call, runner iface.AgentRunner) int {
	if len(c.args) != longestChildArgs {
		return c.die(exitUsage, "_longest-child takes <process info> <last own work>, and was given "+
			strconv.Itoa(len(c.args))+" argument(s)")
	}
	line, err := longestchild.Line(runner, c.args[0], c.args[1], clock.Real)
	if err != nil {
		return c.die(exitLongestChild, "_longest-child: "+err.Error())
	}
	// A stdout that fails to take the line leaves bash an empty answer, and its fallback line.
	_, _ = c.stdout.Write([]byte(line + "\n"))
	return 0
}
