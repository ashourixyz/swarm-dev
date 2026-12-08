package main

import (
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/agentstate"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/hookinput"
)

// agentIdleArgs is how many arguments _agent-idle takes: <state> <resume file> <pane>.
const agentIdleArgs = 3

// The lines _agent-idle ends its output with: agentIdleEnd after herdr's args, agentIdleShell alone
// when the hook's own sh path keeps the event.
const (
	agentIdleEnd   = "end"
	agentIdleShell = "sh"
)

func init() {
	// hooks/agent-state.sh runs it on its report path, for working, idle and blocked, with no frame.
	register("_agent-idle", entry{run: agentIdle})
}

// agentIdle is the _agent-idle entry, `_agent-idle <state> <resume file> <pane>` with the hook's JSON
// on stdin. It takes the seq from the real clock first, as the hook's python3 printed time.time_ns()
// before it read its input, then reads stdin and the resume file through the store. For a report it
// prints herdr's args after `pane` (agentstate.Report), one a line, then agentIdleEnd; when the hook's
// sh path keeps the event it prints agentIdleShell alone; for no report it prints nothing. Each exits
// 0. It starts nothing and writes nothing. A stdin or resume file it cannot read fails with one line
// and 1, and a wrong number of arguments with one line and exitUsage: neither prints agentIdleEnd,
// so the hook takes its own sh path.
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
	r := agentstate.Report(agentstate.Input{
		Fields: hookinput.Fields(input), Resume: string(resume), Pane: pane, State: state, Seq: seq,
	})
	var out []string
	switch r.Kind {
	case agentstate.Herdr:
		out = append(r.Args, agentIdleEnd)
	case agentstate.Shell:
		out = []string{agentIdleShell}
	default:
		return 0
	}
	// A stdout that fails to take the lines leaves the hook no agentIdleEnd, so it takes its sh path.
	_, _ = fmt.Fprintln(c.stdout, strings.Join(out, "\n"))
	return 0
}
