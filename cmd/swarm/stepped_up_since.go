package main

import (
	"strconv"

	"github.com/redscaresu/swarm-dev/internal/eventreads"
)

func init() {
	// Only main's close epilogue runs it (bin/swarm.sh, through bash's stepped_up_since), so it is not
	// read-only by hand: a by-hand run logs its line as any command does.
	register("_stepped-up-since", entry{needsFrame: true, run: steppedUpSinceCmd})
}

// steppedUpSinceCmd is `_stepped-up-since <slug> <time>`, which was bash's stepped_up_since: exit 0 when
// eventreads.SteppedUpSince finds an ok escalate line for <slug> at or after <time> in the frame's
// events.tsv, else 1, printing nothing. Other than two arguments, it exits exitUsage with one line.
func steppedUpSinceCmd(c *call) int {
	if len(c.args) != 2 {
		return c.die(exitUsage, "_stepped-up-since takes <slug> <time>, and was given "+strconv.Itoa(len(c.args))+" argument(s)")
	}
	if !eventreads.SteppedUpSince(c.store, c.frame.eventsLog, c.args[0], c.args[1]) {
		return 1
	}
	return 0
}
