package main

import (
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/agentstate"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/hookinput"
)

// agentIdleArgs is how many arguments _agent-idle takes: <state> <resume file> <pane>.
const agentIdleArgs = 3

// agentIdleEnd is the line _agent-idle ends a report with, after herdr's args.
const agentIdleEnd = "end"

func init() {
	// hooks/agent-state.sh runs it for every state, with no frame.
	register("_agent-idle", entry{run: agentIdle})
}

// agentIdle is the _agent-idle entry, `_agent-idle <state> <resume file> <pane>` with the hook's JSON
// on stdin. It takes the seq from the real clock first, before it reads stdin, then reads stdin and
// the resume file through the store and decides with agentstate.Decide, which writes or removes the
// /clear marker and moves the resume file through the store, its temp file named by this process's
// pid. For a report it prints herdr's args after `pane`,
// one a line, then agentIdleEnd; for no report it prints nothing. Each exits 0. It starts nothing.
// A stdin or resume file it cannot read fails with one line and 1, and a wrong number of arguments
// with one line and exitUsage: neither prints agentIdleEnd, so the hook reports nothing.
func agentIdle(c *call) int {
	seq := clock.Real().UnixNano()
	if len(c.args) != agentIdleArgs {
		return c.die(exitUsage, "_agent-idle takes <state> <resume file> <pane>, and was given "+
			strconv.Itoa(len(c.args))+" argument(s)")
	}
	state, resumeFile, pane := c.args[0], c.args[1], c.args[2]
	input, err := io.ReadAll(c.stdin)
	if err != nil {
		return c.die(1, "_agent-idle: reading stdin: "+err.Error())
	}
	resume, err := c.store.ReadFile(resumeFile)
	if err != nil {
		return c.die(1, "_agent-idle: "+err.Error())
	}
	r := agentstate.Decide(c.store, agentstate.Input{
		Fields: hookinput.Fields(input), Resume: string(resume), Pane: pane, State: state, Seq: seq,
	}, agentstate.DecidePlace{Path: resumeFile, Pid: os.Getpid(), Now: clock.Real()})
	if r.Kind != agentstate.Herdr {
		return 0
	}
	// A stdout that fails to take the lines leaves the hook no agentIdleEnd, so it reports nothing.
	_, _ = fmt.Fprintln(c.stdout, strings.Join(append(r.Args, agentIdleEnd), "\n"))
	return 0
}
