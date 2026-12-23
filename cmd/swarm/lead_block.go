package main

import (
	"fmt"
	"strconv"

	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/leadblock"
)

const (
	// leadBlockName is the entry's name.
	leadBlockName = "_lead-block"
	// leadBlockFailed is the exit of a block that failed: lead_block then stops the shell, as die does.
	leadBlockFailed = 1
	// leadBlockMinArgs and leadBlockMaxArgs bound <slug> <text> <prs> [none].
	leadBlockMinArgs = 3
	leadBlockMaxArgs = 4
	// leadBlockUsage starts the line a call with the wrong arguments prints.
	leadBlockUsage = leadBlockName + " takes <slug> <text> <prs> [none]"
)

func init() {
	// lead_block (bin/lib/lifecycle.sh) runs it, though no bash function calls lead_block now (step-up-retire
	// deletes it); leadblock.Escalate, Impossible, Held and Hold call Block in process. It stays out of
	// READ_ONLY_COMMANDS: run by hand, it writes.
	register(leadBlockName, entry{needsFrame: true, run: leadBlockRun})
}

// leadBlockRun is the _lead-block entry, which lead_block runs as `binary_run _lead-block <slug> <text>
// <prs> [none]`: leadblock.Block over the frame's board and project. Each Set is set_fm's: SET_FM_KEYS
// checked, under the item's lock, whose holder file names SWARM_CALL_LINE's command, as set_fm handed
// CALL_LINE over. The block's write and both Sets run with TERM, HUP and INT ignored, so a signal never
// leaves kind: lead without escalated_from:. It prints how many PRs the block named. A failed block
// exits leadBlockFailed with bash's die text, after the step's own error when a write failed
// (stateCause). With fewer than three arguments or more than four it exits exitUsage with one line.
func leadBlockRun(c *call) int {
	if n := len(c.args); n < leadBlockMinArgs || n > leadBlockMaxArgs {
		return c.die(exitUsage, leadBlockUsage+", and was given "+strconv.Itoa(n)+" argument(s)")
	}
	in := leadblock.Input{Slug: c.args[0], Text: c.args[1], PRs: c.args[2]}
	if len(c.args) == leadBlockMaxArgs {
		in.None = c.args[3]
	}
	wait, waitErr := stateLockWait()
	w := frontmatter.Writer{
		Reader:    frontmatter.Reader{Store: c.store, Board: c.frame.board, ProjectDir: c.frame.project},
		Lock:      c.stateLock(waitErr),
		Wait:      wait,
		CheckKeys: true,
	}
	var k int
	var err error
	ignoreStops(func() { k, err = leadblock.Block(w, in) })
	if err != nil {
		c.stateCause(stateSetName, err)
		return c.die(leadBlockFailed, err.Error())
	}
	_, _ = fmt.Fprintln(c.stdout, k)
	return 0
}
