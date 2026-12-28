package main

func init() {
	// reconcileArmsCloseIdleStart (reconcile_arms.go) starts it detached, through bin/swarm.sh.
	register("_close-when-idle", entry{needsFrame: true, run: closeIdleEntry})
}

// closeIdleEntry is the _close-when-idle entry, `swarm.sh _close-when-idle <name> <pane> <pid>`:
// runCloseWhenIdle closing with newIdleClosers. A frame without the fields a close needs exits
// exitUsage before anything is read.
func closeIdleEntry(c *call) int {
	closers, err := newIdleClosers(c)
	if err != nil {
		return c.die(exitUsage, "_close-when-idle: "+err.Error())
	}
	return runCloseWhenIdle(c, c.args, closers)
}
