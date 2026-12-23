package main

import (
	"io"
	"strconv"

	"github.com/redscaresu/swarm-dev/internal/ladder"
)

// The settings _ladder-next reads from the frame.
const (
	ladderNextLadderKey = "escalate_ladder"
	ladderNextMinKey    = "min_model"
)

func init() {
	// bash's ladder_next (bin/lib/lifecycle.sh) runs it, for step_up and top_rung; internal/stepup's Due calls ladder.Next itself.
	register("_ladder-next", entry{needsFrame: true, run: ladderNextCmd})
}

// ladderNextCmd is the _ladder-next entry, which bash's ladder_next runs as `binary_run _ladder-next
// <model>`. It prints ladder.Next over the frame's escalate_ladder and min_model on a line of its own
// and exits 0, or prints nothing and exits 1 when no rung is left or <model> is not one of the
// ladder's. Other than one argument exits exitUsage with one line, and a stdout that fails exits 1.
func ladderNextCmd(c *call) int {
	if len(c.args) != 1 {
		return c.die(exitUsage, "_ladder-next takes <model>, and was given "+strconv.Itoa(len(c.args))+" argument(s)")
	}
	to, ok := ladder.Next(c.args[0], c.frame.setting(ladderNextLadderKey), c.frame.setting(ladderNextMinKey))
	if !ok {
		return 1
	}
	if _, err := io.WriteString(c.stdout, to+"\n"); err != nil {
		return c.die(1, "_ladder-next: cannot print: "+err.Error())
	}
	return 0
}
