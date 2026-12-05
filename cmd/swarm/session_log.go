package main

import (
	"strconv"

	"github.com/redscaresu/swarm-dev/internal/report"
)

// sessionLogArgs is how many arguments _session-log takes: <projects> <session>.
const sessionLogArgs = 2

func init() {
	// bash's archive_session runs it in place of the inline Python that called report.py's session_log.
	register("_session-log", entry{needsFrame: true, run: sessionLog})
}

// sessionLog is the _session-log entry, which bash's archive_session (bin/lib/lifecycle.sh) runs as
// `binary_run _session-log <projects> <session>`. It prints report.Logs.SessionLog(projects, session,
// "") on one line, as the inline program printed session_log's answer: the path of the session's log
// under <projects>, or an empty line for none. It reads the folders through the store and writes
// nothing, and exits 0. With any other number of arguments it exits exitUsage with one line.
func sessionLog(c *call) int {
	if len(c.args) != sessionLogArgs {
		return c.die(exitUsage, "_session-log takes <projects> <session>, and was given "+
			strconv.Itoa(len(c.args))+" argument(s)")
	}
	path := report.Logs{Store: c.store}.SessionLog(c.args[0], c.args[1], "")
	// A stdout that fails to take the line leaves bash an empty answer, which archives nothing, as a
	// failed python3 did.
	_, _ = c.stdout.Write([]byte(path + "\n"))
	return 0
}
