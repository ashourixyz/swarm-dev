package main

import (
	"io"
	"strconv"

	"github.com/redscaresu/swarm-dev/internal/eventreads"
)

func init() {
	// The binary's own reads of it (tell's TopRungSince fill) call eventreads.TopRungSince in process;
	// the entry is for nopy's top_rung_since_body and a read from outside, such as events_tail_lead_test.sh's.
	register("_top-rung-since", entry{needsFrame: true, run: topRungSinceRun})
}

// topRungSinceRun is `_top-rung-since <slug>`: eventreads.TopRungSince on its own line, empty with no
// build and no reset, exit 0. bash's top_rung_since printed nothing at all where events.tsv could not
// be read; this prints the empty line, which a $( ) reads the same.
func topRungSinceRun(c *call) int {
	if len(c.args) != 1 {
		return c.die(exitUsage, "_top-rung-since takes <slug>, and was given "+strconv.Itoa(len(c.args))+" argument(s)")
	}
	name, ok := redScanAgentName(c, c.args[0])
	if !ok {
		return 1
	}
	if _, err := io.WriteString(c.stdout, eventreads.TopRungSince(c.store, c.frame.eventsLog, c.args[0], name)+"\n"); err != nil {
		return c.die(1, "_top-rung-since: cannot print: "+err.Error())
	}
	return 0
}
