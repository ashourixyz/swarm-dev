package main

import (
	"strconv"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/herdr"
	"github.com/redscaresu/swarm-dev/internal/agentnames"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/prompt"
	"github.com/redscaresu/swarm-dev/internal/rung"
)

// rungLateUsage is _rung-late's exit code for arguments or a frame it cannot use: 2 is rung.Late's
// unsure, which start_rung reads as a pane to keep.
const rungLateUsage = 3

// rungLateBound is how long the read of herdr's agent list for the story's pane may take.
const rungLateBound = 30 * time.Second

// The least and most arguments of _rung-late: <slug> <model> <err> [who].
const (
	rungLateLeast = 3
	rungLateMost  = 4
)

func init() {
	// bash's rung_late (bin/lib/lifecycle.sh) runs it, for start_rung; restart's Settle (restart.go)
	// runs it in process.
	register("_rung-late", entry{needsFrame: true, run: rungLateCmd})
}

// rungLateCmd is the _rung-late entry, which bash's rung_late runs as `binary_run _rung-late <slug>
// <model> <err> [who]`. It runs rung.Late over the pane herdr's agent list gives <slug>'s agent (named
// as agent_name names it, among the frame's STATE_DIR's own panes) and the frame's
// SLOW_PROMPT_TIMEOUT_MS, its messages on stderr, and exits with Late's code: 0 taken, 1 not taken, 2
// unsure. Other arguments, or a frame AGENT_NAME_MAX, STATE_DIR or SLOW_PROMPT_TIMEOUT_MS it cannot
// use, exit rungLateUsage with one line. Its herdr runs under the call's context, nil but for step-up's
// stop, which runs it in process.
func rungLateCmd(c *call) int {
	n := len(c.args)
	if n < rungLateLeast || n > rungLateMost {
		return c.die(rungLateUsage, "_rung-late takes <slug> <model> <err> [who], and was given "+strconv.Itoa(n)+" argument(s)")
	}
	limit, err := strconv.Atoi(c.frame.agentNameMax)
	if err != nil || limit < 0 {
		return c.die(rungLateUsage, "_rung-late: the frame's AGENT_NAME_MAX is "+strconv.Quote(c.frame.agentNameMax)+", not a whole number")
	}
	state, err := c.frame.stateDir()
	if err != nil {
		return c.die(rungLateUsage, "_rung-late: "+err.Error())
	}
	v, err := c.frame.slowPromptTimeoutMs()
	if err != nil {
		return c.die(rungLateUsage, "_rung-late: "+err.Error())
	}
	slow, err := strconv.Atoi(v)
	if err != nil || slow < 0 {
		return c.die(rungLateUsage, "_rung-late: the frame's SLOW_PROMPT_TIMEOUT_MS is "+strconv.Quote(v)+", not a whole number")
	}
	signalsKeepBackground()
	pane := func(slug string) string {
		list, _ := herdr.Runner{Ctx: c.ctx}.Agents(rungLateBound)
		p, _ := agentnames.Field(list, agentnames.OwnPanes(c.store, state), agentnames.Query{Name: agentnames.Cut(slug, limit), Field: agentnames.FieldPane})
		return p
	}
	d := rung.LateDeps{Settle: prompt.SettleDeps{Agents: herdr.Runner{Ctx: c.ctx}, Nap: clock.Nap}, Pane: pane, SlowMs: slow, Err: c.stderr}
	a := rung.LateArgs{Slug: c.args[0], Model: c.args[1], Stderr: c.args[2]}
	if n == rungLateMost {
		a.Who = c.args[3]
	}
	return rung.Late(d, a)
}
