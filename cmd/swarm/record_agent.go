package main

import (
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/redscaresu/swarm-dev/internal/agentrecord"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
)

const (
	// recordAgentUsage starts the line a run with the wrong arguments dies with.
	recordAgentUsage = "_record-agent takes <agents-log> <versions-dir> <role> <name> <kind> <model> <effort> <session>"
	// recordAgentDied is _record-agent's exit code for a take of the log's lock that failed, after its
	// die line: bash's record_agent then exits, as state_lock's die did (RECORD_AGENT_DIED in
	// bin/lib/agents.sh).
	recordAgentDied = 3
	// recordAgentPluginJSON is the plugin.json under the plugin root (the frame's home).
	recordAgentPluginJSON = "/.claude-plugin/plugin.json"
)

func init() {
	// bash's record_agent (bin/lib/agents.sh) runs it for start_agent.
	register("_record-agent", entry{needsFrame: true, run: recordAgent})
}

// recordAgent is the _record-agent entry, which bash's record_agent runs as `binary_run _record-agent
// <agents-log> <versions-dir> <role> <name> <kind> <model> <effort> <session>`: agentrecord.Record,
// under the log's lock taken as _state-set takes an item's (stateLockAs), waiting stateLockWait. It
// exits 0 once the line is written. A lock still held once the wait is over dies with state_lock's
// line naming it, and any other failed take with state_lock's "cannot take" line, both exiting
// recordAgentDied. A line not written, or a lock not let go of, says why on stderr and exits 1, as
// bash's append returned its error. Any other number of arguments dies with exitUsage.
func recordAgent(c *call) int {
	if len(c.args) != 8 {
		return c.die(exitUsage, recordAgentUsage+", and was given "+strconv.Itoa(len(c.args))+" argument(s)")
	}
	wait, waitErr := stateLockWait()
	p := agentrecord.Paths{Log: c.args[0], VersionsDir: c.args[1], PluginJSON: c.frame.home + recordAgentPluginJSON, Wait: wait}
	a := agentrecord.Agent{Role: c.args[2], Name: c.args[3], Kind: c.args[4], Model: c.args[5], Effort: c.args[6], Session: c.args[7]} // outcome-scan: ok the entry's arguments; this line reads no file's columns
	d := agentrecord.Deps{Store: c.store, Lock: agentrecord.Lock(c.stateLockAs(waitErr, "")), Now: clock.Real}
	err := agentrecord.Record(d, p, a)
	lock := p.Log + agentrecord.LockSuffix
	switch {
	case err == nil:
		return 0
	case errors.Is(err, frontmatter.ErrLockHeld):
		return c.die(recordAgentDied, fmt.Sprintf("board state: %s is locked (%s is still there after %ds); if no swarm.sh is writing it, remove %s and run this again",
			p.Log, lock, int(wait/time.Second), lock))
	case errors.Is(err, agentrecord.ErrLock):
		return c.die(recordAgentDied, "board state: cannot take "+lock)
	}
	_, _ = fmt.Fprintln(c.stderr, "swarm: _record-agent: cannot record "+a.Name+" in "+p.Log+": "+err.Error())
	return 1
}
