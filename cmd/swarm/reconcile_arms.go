package main

import (
	"strconv"
	"strings"
)

// The bash rules reconcile, review and fix-main's Go call and do not own, one func per dispatch arm of
// bin/swarm.sh, each through bridge(). What an arm prints goes to the call's stdout and stderr, but for
// the pull's why, and a func gives the arm's exit code. An arm goes when its rule is Go.

// reconcileArmsRestack is restack_children <parent> <parent PR URL>... (bin/lib/lifecycle.sh): each
// story stacked on the merged parent is told to restack, once per merge.
func reconcileArmsRestack(c *call, parent string, urls []string) int {
	return c.bridge("restack-children", append([]string{parent}, urls...)...)
}

// reconcileArmsPull is pull_board_repo (bin/lib/lifecycle.sh), the pull of the main checkout. On a pull
// that fails, why is PULL_WHY, the arm's last stderr line, which the caller says in its own die, so it
// is not printed here; the stderr lines before it are, once the arm has ended.
func reconcileArmsPull(c *call) (code int, why string) {
	tail := &bridgeTail{}
	w := *c
	w.stderr = tail
	code = w.bridge("pull-board-repo")
	said := string(tail.bytes())
	if code != 0 {
		said = strings.TrimSuffix(said, "\n")
		cut := strings.LastIndex(said, "\n") + 1
		said, why = said[:cut], said[cut:]
	}
	// As every write to the call's stderr, one that fails has nowhere to be said.
	_, _ = c.stderr.Write([]byte(said))
	return code, why
}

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
