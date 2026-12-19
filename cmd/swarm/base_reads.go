package main

import (
	"io"
	"strconv"

	"github.com/redscaresu/swarm-dev/internal/eventreads"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// _base-resolved's exits, as bash's base_resolved gave them: its awk's END exited !found, and awk
// exited 2 when it could not open events.tsv, its stderr dropped.
const (
	baseReadsFound    = 0
	baseReadsNotFound = 1
	baseReadsUnread   = 2
)

func init() {
	// bash's base_merged_from and base_accepted_from (bin/lib/merge.sh) each run one. Nothing in bash runs
	// _base-resolved now: the dropped-lines command and _pull-forward call eventreads.BaseResolved in-process.
	register("_base-merged-from", entry{needsFrame: true, run: baseReadsMergedFrom})
	register("_base-resolved", entry{needsFrame: true, run: baseReadsResolved})
	register("_base-accepted-from", entry{needsFrame: true, run: baseReadsAcceptedFrom})
}

// baseReadsMergedFrom is `_base-merged-from <slug> <sha>`: eventreads.BaseMergedFrom, by baseReadsFrom.
func baseReadsMergedFrom(c *call) int {
	return baseReadsFrom(c, "_base-merged-from", eventreads.BaseMergedFrom)
}

// baseReadsAcceptedFrom is `_base-accepted-from <slug> <sha>`: eventreads.BaseAcceptedFrom, by
// baseReadsFrom.
func baseReadsAcceptedFrom(c *call) int {
	return baseReadsFrom(c, "_base-accepted-from", eventreads.BaseAcceptedFrom)
}

// baseReadsFrom is the entry name for read: the head read gives over the frame's events.tsv, on its
// own line, or nothing when it gives none, and exit 0, as bash's awk || true did.
func baseReadsFrom(c *call, name string, read func(iface.Store, string, string, string) string) int {
	if len(c.args) != 2 {
		return c.die(exitUsage, name+" takes <slug> <sha>, and was given "+strconv.Itoa(len(c.args))+" argument(s)")
	}
	h := read(c.store, c.frame.eventsLog, c.args[0], c.args[1])
	if h == "" {
		return 0
	}
	if _, err := io.WriteString(c.stdout, h+"\n"); err != nil {
		return c.die(1, name+": cannot print: "+err.Error())
	}
	return 0
}

// baseReadsResolved is `_base-resolved <sha>`: eventreads.BaseResolved over the frame's events.tsv. It
// prints nothing, and exits baseReadsFound, baseReadsNotFound, or baseReadsUnread when the file cannot
// be read.
func baseReadsResolved(c *call) int {
	if len(c.args) != 1 {
		return c.die(exitUsage, "_base-resolved takes <sha>, and was given "+strconv.Itoa(len(c.args))+" argument(s)")
	}
	found, err := eventreads.BaseResolved(c.store, c.frame.eventsLog, c.args[0])
	switch {
	case err != nil:
		return baseReadsUnread
	case found:
		return baseReadsFound
	}
	return baseReadsNotFound
}
