package main

import (
	"fmt"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/planunasked"
)

const (
	// planUnaskedName is the entry's name, the command swarm.sh runs it for.
	planUnaskedName = "plan-unasked"
	// planUnaskedFailed is the exit of a plan-unasked that was refused or failed, as bash's die exits.
	planUnaskedFailed = 1
	// planUnaskedDay is `date +%F`'s layout.
	planUnaskedDay = "2006-01-02"
)

func init() {
	// bin/swarm.sh's dispatch runs it for `swarm.sh plan-unasked [--declined] <epic>` (marker
	// bin/ported/plan-unasked). main still logs its events.tsv line.
	register(planUnaskedName, entry{needsFrame: true, run: planUnaskedRun})
}

// planUnaskedRun is the plan-unasked entry: planunasked.PlanUnasked over the frame's board and project,
// with clock.Today as `date +%F` gives it. Its Set is set_fm's: SET_FM_KEYS checked, under the item's
// lock, whose holder file names the command, and no TERM, HUP or INT cuts the waits and writes
// (ignoreStops): one that comes ends the run once they are done. It prints the line, or exits
// planUnaskedFailed with its die text, after the step's own error when the write failed (stateCause).
func planUnaskedRun(c *call) int {
	today, err := clock.Today()
	if err != nil {
		return c.die(planUnaskedFailed, err.Error())
	}
	wait, waitErr := stateLockWait()
	holder := strings.Join(append([]string{planUnaskedName}, c.args...), " ")
	w := frontmatter.Writer{
		Reader:    frontmatter.Reader{Store: c.store, Board: c.frame.board, ProjectDir: c.frame.project},
		Lock:      c.stateLockAs(waitErr, holder),
		Wait:      wait,
		CheckKeys: true,
	}
	var line string
	ignoreStops(func() { line, err = planunasked.PlanUnasked(w, c.args, today.Format(planUnaskedDay)) })
	if err != nil {
		c.stateCause(stateSetName, err)
		return c.die(planUnaskedFailed, err.Error())
	}
	_, _ = fmt.Fprintln(c.stdout, line)
	return 0
}
