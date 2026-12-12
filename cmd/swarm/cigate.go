package main

import (
	"os"

	"github.com/redscaresu/swarm-dev/internal/adapter/gh"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/merge"
)

func init() {
	// CI's board-only gate (scripts/board-only.sh) runs ci_gate with no project, so the entry needs
	// no frame.
	register("_ci-gate", entry{run: ciGate})
}

// ciGate is the _ci-gate entry: the Python ci_gate's command line, `_ci-gate <mode> <owner/repo>
// [<arg>...]`, run by merge.CIGate. Its modes are the Python ci_gate's, and three that only the Go has:
// `_ci-gate queue-main <owner/repo> <sha> <base> <seconds> <poll>`, whether the merge queue's
// run on a merge commit stands for CI on the base, `_ci-gate requeue <owner/repo> <pr> <head>
// <base> <dequeue line>`, whether a dequeue was a flake, and `_ci-gate methods <owner/repo>`, the
// repo's merge method. Every bash caller of ci_gate runs it, queue_main (bin/lib/merge.sh) runs
// queue-main, queue_flake runs requeue, and merge_pr runs methods.
func ciGate(c *call) int {
	return merge.CIGate(ciGateDeps(c), c.args)
}

// ciGateDeps is what the modes work through: the real code host, store, environment and clock, a sleep
// no scale reaches (methods scales its own waits before it sleeps), the process's pid, which a poll cache lock holds, the call's stdout and stderr,
// and the real catch and ignore of TERM, HUP and INT (signals.go).
func ciGateDeps(c *call) merge.Deps {
	return merge.Deps{Host: gh.Host{}, Store: c.store, Getenv: os.Getenv, Now: clock.Real, Sleep: clock.Sleep,
		Pid: os.Getpid(), Stdout: c.stdout, Stderr: c.stderr, StopContext: stopContext, IgnoreStops: ignoreStops}
}
