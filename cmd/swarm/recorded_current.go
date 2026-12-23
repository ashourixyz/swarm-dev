package main

import (
	"io"
	"strconv"

	"github.com/redscaresu/swarm-dev/internal/restart"
)

func init() {
	// bash's recorded_current (bin/lib/lifecycle.sh) runs it, for upgrade_one and upgrade_sid.
	register("_recorded-current", entry{needsFrame: true, run: recordedCurrentCmd})
}

// recordedCurrentCmd is the _recorded-current entry, which bash's recorded_current runs as `binary_run
// _recorded-current <name>`. It prints restart.RecordedCurrent for <name> over the frame's AGENTS_LOG
// and RESUME_DIR on one line, or nothing when no session is recorded, and exits 0. It writes nothing.
// With any other number of arguments, or no RESUME_DIR in the frame, it exits exitUsage with one line.
func recordedCurrentCmd(c *call) int {
	if len(c.args) != 1 {
		return c.die(exitUsage, "_recorded-current takes <name>, and was given "+
			strconv.Itoa(len(c.args))+" argument(s)")
	}
	dir, err := c.frame.resumeDir()
	if err != nil {
		return c.die(exitUsage, "_recorded-current: "+err.Error())
	}
	cur := restart.RecordedCurrent(c.store, c.frame.agentsLog, dir, c.args[0])
	if cur == "" {
		return 0
	}
	// A stdout that fails to take the line leaves bash an empty answer, as none recorded.
	_, _ = io.WriteString(c.stdout, cur+"\n")
	return 0
}
