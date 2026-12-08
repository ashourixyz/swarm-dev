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

// ciGate is the _ci-gate entry: bin/lib/ci_gate.py's command line, `_ci-gate <mode> <owner/repo>
// [<arg>...]`, run by merge.CIGate. Its modes are ci_gate.py's, and queue-main, which only the Go
// has: `_ci-gate queue-main <owner/repo> <sha> <base> <seconds> <poll>`, whether the merge queue's
// run on a merge commit stands for CI on the base. Nothing runs it yet: every caller still starts
// ci_gate.py, and none runs queue-main.
func ciGate(c *call) int {
	return merge.CIGate(ciGateDeps(c), c.args)
}

// ciGateDeps is what the modes work through: the real code host, store, environment and clock, a sleep
// no scale reaches, the process's pid, which a poll cache lock holds, the call's stdout and stderr,
// and the real catch and ignore of TERM, HUP and INT (signals.go).
func ciGateDeps(c *call) merge.Deps {
	return merge.Deps{Host: gh.Host{}, Store: c.store, Getenv: os.Getenv, Now: clock.Real, Sleep: clock.Sleep,
		Pid: os.Getpid(), Stdout: c.stdout, Stderr: c.stderr, StopContext: stopContext, IgnoreStops: ignoreStops}
}
