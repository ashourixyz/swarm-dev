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
// [<arg>...]`, run by merge.CIGate with the real code host, store, environment and clock, a sleep no
// scale reaches, and the real catch and ignore of TERM, HUP and INT (signals.go). Nothing runs it yet:
// every caller still starts ci_gate.py.
func ciGate(c *call) int {
	d := merge.Deps{Host: gh.Host{}, Store: c.store, Getenv: os.Getenv, Now: clock.Real, Sleep: clock.Sleep,
		StopContext: stopContext, IgnoreStops: ignoreStops}
	return merge.CIGate(d, c.args, c.stdout)
}
