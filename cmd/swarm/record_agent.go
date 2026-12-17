package main

import (
	"errors"
	"fmt"
	"time"

	"github.com/redscaresu/swarm-dev/internal/agentrecord"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/start"
)

// recordAgentPluginJSON is the plugin.json under the plugin root (the frame's home).
const recordAgentPluginJSON = "/.claude-plugin/plugin.json"

// recordAgentFor is a start's record (start.Deps' Record): agentrecord.Record of the agent's line in the
// frame's AGENTS_LOG, and of the plugin version it starts on under VERSIONS_DIR, under the log's lock
// taken as _state-set takes an item's (stateLockAs), waiting stateLockWait. A lock still held once the
// wait is over gives state_lock's line naming it, and any other failed take its "cannot take" line,
// each the die line. A line not written says why on stderr and gives start.ErrSaid, as bash's
// record_agent returned its error to a start under errexit.
func recordAgentFor(c *call, a agentrecord.Agent) error {
	versions, err := c.frame.versionsDir()
	if err != nil {
		return err
	}
	wait, waitErr := stateLockWait()
	p := agentrecord.Paths{Log: c.frame.agentsLog, VersionsDir: versions, PluginJSON: c.frame.home + recordAgentPluginJSON, Wait: wait}
	d := agentrecord.Deps{Store: c.store, Lock: agentrecord.Lock(c.stateLockAs(waitErr, "")), Now: clock.Real}
	err = agentrecord.Record(d, p, a)
	lock := p.Log + agentrecord.LockSuffix
	switch {
	case err == nil:
		return nil
	case errors.Is(err, frontmatter.ErrLockHeld):
		return fmt.Errorf("board state: %s is locked (%s is still there after %ds); if no swarm.sh is writing it, remove %s and run this again",
			p.Log, lock, int(wait/time.Second), lock)
	case errors.Is(err, agentrecord.ErrLock):
		return errors.New("board state: cannot take " + lock)
	}
	_, _ = fmt.Fprintln(c.stderr, "swarm: cannot record "+a.Name+" in "+p.Log+": "+err.Error())
	return start.ErrSaid
}
