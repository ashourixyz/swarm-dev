package main

import (
	"os"
	"strconv"

	"github.com/redscaresu/swarm-dev/internal/adapter/herdr"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/statusagents"
)

// statusAgentsArgs is how many arguments _status-agents takes:
// <state> <agents> <panes> <all> <log> <projects>.
const statusAgentsArgs = 6

// statusAgentsUsage names _status-agents' arguments in its usage line.
const statusAgentsUsage = "_status-agents takes <state> <agents> <panes> <all> <log> <projects>"

// exitStatusAgents is _status-agents' exit when it can draw no rows, as python3 exited 1 on an error
// status_report.py did not catch.
const exitStatusAgents = 1

// The prefixes bash puts on the call that only this entry reads. panes_env.go reads the ones every
// pane entry shares.
const (
	envWorkspaces = "SWARM_WORKSPACES"       // herdr's workspace list, as read
	envReportEnd  = "SWARM_REPORT_END"       // the report's deadline, epoch seconds to the millisecond
	envReportSkip = "SWARM_REPORT_SKIP_FILE" // where a pane read the deadline cut is recorded
)

func init() {
	// bash's status_report (bin/lib/merge.sh) runs it in place of bin/lib/status_report.py.
	register("_status-agents", entry{needsFrame: true, run: func(c *call) int {
		return statusAgentsCmd(c, herdr.Runner{}, os.LookupEnv)
	}})
}

// statusAgentsCmd is the _status-agents entry, which bash's status_report runs as
// `binary_run _status-agents <state> <agents> <panes> <all> <log> <projects>`, with own_panes' ids,
// the session list, herdr's workspace and tab lists, the report's deadline and its skip file in the
// variables named above and in panes_env.go. It prints statusagents.Report's Agents section and exits
// 0. It reads each pane through runner, each under the deadline, and writes only the skip file. Where
// Report fails, or own_panes' ids were not handed over, it prints nothing and exits exitStatusAgents
// with one line, so status stops as it did on the Python's traceback. With any other number of
// arguments it exits exitUsage.
func statusAgentsCmd(c *call, runner iface.AgentRunner, lookup lookupEnv) int {
	if len(c.args) != statusAgentsArgs {
		return c.die(exitUsage, statusAgentsUsage+", and was given "+strconv.Itoa(len(c.args))+" argument(s)")
	}
	in := statusagents.Input{
		State: c.args[0], Agents: c.args[1], Panes: c.args[2], All: c.args[3] == statusagents.AllFlag,
		Log:      c.args[4], // outcome-scan: ok the fifth argument is agents.tsv's path, not a field of events.tsv
		Projects: c.args[5],
		Tabs:     tabList(lookup),
	}
	in.Sessions, in.HasList = sessionList(lookup)
	in.Workspaces, _ = lookup(envWorkspaces)
	in.End, _ = lookup(envReportEnd)
	in.SkipFile, _ = lookup(envReportSkip)
	in.Own, _ = ownPanes(lookup) // nil when unset, which Report fails on once the lists are read
	deps := statusagents.Deps{Store: c.store, Runner: runner, Now: clock.Real}
	text, err := statusagents.Report(deps, in)
	if err != nil {
		return c.die(exitStatusAgents, "_status-agents: "+err.Error())
	}
	if _, err := c.stdout.Write([]byte(text)); err != nil {
		return c.die(exitStatusAgents, "_status-agents: writing the rows: "+err.Error())
	}
	return 0
}
