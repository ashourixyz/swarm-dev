package main

import (
	"errors"
	"io"
	"strconv"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/herdr"
	"github.com/redscaresu/swarm-dev/internal/agentnames"
)

// builderStateBound is how long _builder-state's one read of herdr's agent list may take: merge.sh's
// HERDR_LIST_WAIT, a read of the list's default bound.
const builderStateBound = 30 * time.Second

// builderStateListFlag hands the entry the caller's list on stdin, with whether it was read (1).
const builderStateListFlag = "--list"

// errBuilderStateNoList is the caller's list that failed: --list with other than 1.
var errBuilderStateNoList = errors.New("the caller's agent list failed")

func init() {
	// bash's builder_state (bin/lib/board.sh) runs it, in place of its herdr read and json.
	register("_builder-state", entry{needsFrame: true, run: builderStateCmd})
}

// builderStateCmd is the _builder-state entry, which builder_state runs as `binary_run _builder-state
// <slug> [--list <ok>]`. It prints agentnames.BuilderState for <slug>'s builder, named as agent_name
// names it (cut at the frame's AGENT_NAME_MAX), with the frame's STATE_DIR's tab records: open, none or
// unknown. Only with HERDR_ENV 1 is a list read. With --list it is stdin, the list the caller's shell
// read already (lead_agents' LEAD_AGENTS, which _next-reads sets from its caller's one list), failed
// unless <ok> is 1; without, it is herdr's, read once under builderStateBound. It exits 0, 1 when
// stdout fails, and exitUsage with one line for other arguments or a frame AGENT_NAME_MAX or STATE_DIR
// it cannot use.
func builderStateCmd(c *call) int {
	given := len(c.args) == 3 && c.args[1] == builderStateListFlag
	if len(c.args) != 1 && !given {
		return c.die(exitUsage, "_builder-state takes <slug> [--list <ok>], and was given "+strconv.Itoa(len(c.args))+" argument(s)")
	}
	limit, err := strconv.Atoi(c.frame.agentNameMax)
	if err != nil || limit < 0 {
		return c.die(exitUsage, "_builder-state: the frame's AGENT_NAME_MAX is "+strconv.Quote(c.frame.agentNameMax)+", not a whole number")
	}
	state, err := c.frame.stateDir()
	if err != nil {
		return c.die(exitUsage, "_builder-state: "+err.Error())
	}
	list := func() ([]byte, error) { return herdr.Runner{}.Agents(builderStateBound) }
	if given {
		list = builderStateGiven(c, c.args[2])
	}
	b := agentnames.Builder{
		InHerdr: c.frame.env["HERDR_ENV"] == "1",
		List:    list,
		State:   state,
		Name:    agentnames.Cut(c.args[0], limit),
	}
	if _, err := io.WriteString(c.stdout, agentnames.BuilderState(c.store, b)+"\n"); err != nil {
		return 1
	}
	return 0
}

// builderStateGiven is the caller's list on stdin, read only when it was read (ok is 1).
func builderStateGiven(c *call, ok string) func() ([]byte, error) {
	return func() ([]byte, error) {
		if ok != "1" {
			return nil, errBuilderStateNoList
		}
		return io.ReadAll(c.stdin)
	}
}
