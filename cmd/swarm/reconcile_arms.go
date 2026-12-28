package main

import "github.com/redscaresu/swarm-dev/internal/idleclose"

// The rules reconcile's and review's Go call and do not own: the restack, a dispatch arm of bin/swarm.sh
// run through bridge(), and the pull and the close waiter's start, which are Go now. What each prints goes
// to the call's stdout and stderr, and a func gives its exit code. The arm goes when its rule is Go.

// reconcileArmsRestack is restack_children <parent> <parent PR URL>... (bin/lib/lifecycle.sh): each
// story stacked on the merged parent is told to restack, once per merge.
func reconcileArmsRestack(c *call, parent string, urls []string) int {
	return c.bridge("restack-children", append([]string{parent}, urls...)...)
}

// reconcileArmsPull is the pull of the main checkout, the _pull-board-repo entry's wiring in-process
// (pullBoard). On a pull that fails, why says why, which the caller says in its own die, so it is not
// printed here.
func reconcileArmsPull(c *call) (code int, why string) { return pullBoard(c) }

// reconcileArmsCloseIdleStart starts the waiter that closes pane once pid has exited and name's turn has
// ended (idleclose.Start), from the project's root, never this command's folder: a merge run in the
// story's worktree removes that worktree (internal/clearbuild) right after, and from a deleted folder
// `claude agents` fails, so every poll would read unknown and the pane would never close. A call whose
// context has ended starts nothing. A frame without the close fields exits exitUsage.
func reconcileArmsCloseIdleStart(c *call, name, pane string, pid int) int {
	if c.readCtx().Err() != nil {
		return bridgeCutExit
	}
	dir, err := c.frame.closingDir()
	if err != nil {
		return c.die(exitUsage, err.Error())
	}
	secs, err := c.frame.frameStartField(frameEnvCloseIdleSeconds)
	if err != nil {
		return c.die(exitUsage, err.Error())
	}
	return idleclose.Start(idleclose.StartDeps{Store: c.store, Out: c.stdout, Err: c.stderr, Dir: dir, IdleSecs: secs,
		Run: func(log string, args ...string) (int, error) {
			return c.bridgeOrphan(log, c.frame.project, "_close-when-idle", args...)
		}}, name, pane, pid)
}
