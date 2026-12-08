package main

import (
	"strconv"

	"github.com/redscaresu/swarm-dev/internal/report"
	"github.com/redscaresu/swarm-dev/internal/sessiontail"
)

// turnOverArgs is how many arguments _turn-over takes: <projects> <session>.
const turnOverArgs = 2

// exitBusy is _turn-over's exit code for a session whose turn has not ended, or that has no readable
// log.
const exitBusy = 1

func init() {
	// bash's turn_over (bin/lib/lifecycle.sh) runs it in place of python3 and log_turn_over.py.
	register("_turn-over", entry{needsFrame: true, run: turnOver})
}

// turnOver is the _turn-over entry, which bash's turn_over runs as
// `binary_run _turn-over <projects> <session>`. It finds the session's log under <projects>
// (report.Logs.SessionLog, with no archive) and exits 0 when sessiontail.Ended reads its turn as over,
// else exitBusy: for a turn not over, no session, no log, or a log it cannot read. It reads through
// the store, prints nothing and writes nothing. With any other number of arguments it exits exitUsage
// with one line.
func turnOver(c *call) int {
	if len(c.args) != turnOverArgs {
		return c.die(exitUsage, "_turn-over takes <projects> <session>, and was given "+
			strconv.Itoa(len(c.args))+" argument(s)")
	}
	path := report.Logs{Store: c.store}.SessionLog(c.args[0], c.args[1], "")
	if path == "" || !sessiontail.Ended(c.store, path) {
		return exitBusy
	}
	return 0
}
