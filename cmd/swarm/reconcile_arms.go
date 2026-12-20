package main

import "strconv"

// The bash rules reconcile, review and fix-main's Go call and do not own, one func per dispatch arm of
// bin/swarm.sh, each through bridge(), but for the pull, which is Go now. What an arm prints goes to the
// call's stdout and stderr, and a func gives the arm's exit code. An arm goes when its rule is Go.

// reconcileArmsRestack is restack_children <parent> <parent PR URL>... (bin/lib/lifecycle.sh): each
// story stacked on the merged parent is told to restack, once per merge.
func reconcileArmsRestack(c *call, parent string, urls []string) int {
	return c.bridge("restack-children", append([]string{parent}, urls...)...)
}

// reconcileArmsPull is the pull of the main checkout, the _pull-board-repo entry's wiring in-process
// (pullBoard). On a pull that fails, why says why, which the caller says in its own die, so it is not
// printed here.
func reconcileArmsPull(c *call) (code int, why string) { return pullBoard(c) }

// reconcileArmsCloseIdleStart is close_when_idle <name> <pane> <pid> (bin/lib/lifecycle.sh): it starts
// the waiter that closes pane once pid has exited and name's turn has ended. pid is the process the
// waiter waits on, the command that runs now, never the arm's own swarm.sh, which exits at once.
func reconcileArmsCloseIdleStart(c *call, name, pane string, pid int) int {
	return c.bridge("close-idle-start", name, pane, strconv.Itoa(pid))
}

// reconcileArmsGreenMains is swarm.sh _green-mains, which the binary runs (fix_main.go): it clears each red
// main whose base's head is green.
func reconcileArmsGreenMains(c *call) int {
	return c.bridge("green-mains")
}
