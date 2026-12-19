package main

import (
	"errors"
	"io"
	"strconv"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/herdr"
	"github.com/redscaresu/swarm-dev/internal/agentnames"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// builderStateBound is how long _builder-state's one read of herdr's agent list may take: merge.sh's
// HERDR_LIST_WAIT, a read of the list's default bound.
const builderStateBound = 30 * time.Second

// errBuilderStateNoList is the arm's failed list: SWARM_REPORT_AGENTS_FILE set but empty.
var errBuilderStateNoList = errors.New("the caller's agent list failed")

func init() {
	// bash's builder_state (bin/lib/board.sh) runs it, in place of its herdr read and json.
	register("_builder-state", entry{needsFrame: true, run: builderStateCmd})
}

// builderStateCmd is the _builder-state entry, which builder_state runs as `binary_run _builder-state
// <slug>`. It prints agentnames.BuilderState for <slug>'s builder, named as agent_name names it (cut at
// the frame's AGENT_NAME_MAX), with the frame's STATE_DIR's tab records: open, none or unknown. herdr's
// list is read once, bounded by builderStateBound, and only with HERDR_ENV 1. Under _next-reads
// (bin/lib/merge.sh's next_bridge_reads, which answers every `herdr agent list` from the one list the
// file SWARM_REPORT_AGENTS_FILE names) it reads that file in place of herdr: an empty name is a list
// that failed. It exits 0, 1 when stdout fails, and exitUsage with one line for other arguments or a
// frame AGENT_NAME_MAX or STATE_DIR it cannot use.
func builderStateCmd(c *call) int {
	if len(c.args) != 1 {
		return c.die(exitUsage, "_builder-state takes <slug>, and was given "+strconv.Itoa(len(c.args))+" argument(s)")
	}
	limit, err := strconv.Atoi(c.frame.agentNameMax)
	if err != nil || limit < 0 {
		return c.die(exitUsage, "_builder-state: the frame's AGENT_NAME_MAX is "+strconv.Quote(c.frame.agentNameMax)+", not a whole number")
	}
	state, err := c.frame.stateDir()
	if err != nil {
		return c.die(exitUsage, "_builder-state: "+err.Error())
	}
	b := agentnames.Builder{
		InHerdr: c.frame.env["HERDR_ENV"] == "1",
		List:    builderStateList(c, herdr.Runner{}),
		State:   state,
		Name:    agentnames.Cut(c.args[0], limit),
	}
	if _, err := io.WriteString(c.stdout, agentnames.BuilderState(c.store, b)+"\n"); err != nil {
		return 1
	}
	return 0
}

// builderStateList is the one read of herdr's agent list: the _next-reads arm's file when its
// SWARM_REPORT_AGENTS_FILE is set, else runner's list under builderStateBound.
func builderStateList(c *call, runner iface.AgentRunner) func() ([]byte, error) {
	return func() ([]byte, error) {
		file, arm := c.frame.env[nextArmsAgentsEnv]
		if !arm {
			return runner.Agents(builderStateBound)
		}
		if file == "" {
			return nil, errBuilderStateNoList
		}
		return c.store.ReadFile(file)
	}
}
