package main

import (
	"strconv"

	"github.com/redscaresu/swarm-dev/internal/adapter/herdr"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/testrun"
)

// testRunningArgs is how many arguments _test-running takes: <process-info JSON>.
const testRunningArgs = 1

// testRunningNo is _test-running's exit code when no test suite runs under the pane.
const testRunningNo = 1

func init() {
	// bash's test_running ran it, in place of the inline Python that called panes.py's test_running. The
	// wait, the stall reads and the stuck: lines (lead_stuck.go) call testrun.Running in-process.
	register("_test-running", entry{needsFrame: true, run: func(c *call) int {
		return testRunningCmd(c, herdr.Runner{})
	}})
}

// testRunningCmd is the _test-running entry, which bash runs as `binary_run _test-running <info>`,
// <info> being herdr pane process-info's JSON for one pane, as the caller read it. It exits 0 when a
// process under that pane's shell runs a test suite (testrun.Running, over one ps read through
// runner.Processes within testrun.Bound), and testRunningNo when none does, or when the info or the
// read cannot be used. It prints nothing and writes no file. With any other number of arguments it
// exits exitUsage with one line.
func testRunningCmd(c *call, runner iface.AgentRunner) int {
	if len(c.args) != testRunningArgs {
		return c.die(exitUsage, "_test-running takes <process-info JSON>, and was given "+
			strconv.Itoa(len(c.args))+" argument(s)")
	}
	if testrun.Running(c.args[0], runner) {
		return 0
	}
	return testRunningNo
}
