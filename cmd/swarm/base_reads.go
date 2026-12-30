package main

import (
	"io"
	"strconv"

	"github.com/redscaresu/swarm-dev/internal/eventreads"
)

func init() {
	// No product code runs it: tests/events_tail_merge_test.sh does, and merge reads the rule in process.
	register("_base-merged-from", entry{needsFrame: true, run: baseReadsMergedFrom})
}

// baseReadsMergedFrom is `_base-merged-from <slug> <sha>`: the head eventreads.BaseMergedFrom gives over
// the frame's events.tsv, on its own line, or nothing when it gives none, and exit 0.
func baseReadsMergedFrom(c *call) int {
	if len(c.args) != 2 {
		return c.die(exitUsage, "_base-merged-from takes <slug> <sha>, and was given "+strconv.Itoa(len(c.args))+" argument(s)")
	}
	h := eventreads.BaseMergedFrom(c.store, c.frame.eventsLog, c.args[0], c.args[1])
	if h == "" {
		return 0
	}
	if _, err := io.WriteString(c.stdout, h+"\n"); err != nil {
		return c.die(1, "_base-merged-from: cannot print: "+err.Error())
	}
	return 0
}
