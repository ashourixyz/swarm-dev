package main

import (
	"io"

	"github.com/redscaresu/swarm-dev/internal/guard"
)

// killCheckUsage starts the line a run with the wrong arguments dies with.
const killCheckUsage = "_kill-check takes lead or agent, then the words of one command from its program on"

// The sessions the first argument names: the lead's (or any session that is no swarm agent's) and an agent's.
const (
	killCheckLead  = "lead"
	killCheckAgent = "agent"
)

// killCheckRefused is the exit for a refused command. It is neither 0, 1 nor exitUsage, so the hook
// refuses on this code alone, and a binary that fails, or is too old to have _kill-check, lets the call
// through, as the hook's other lose-work rules fail open.
const killCheckRefused = 3

func init() {
	// It runs with no frame, on the words of one simple command with a kill, pkill or killall word. No
	// hook runs it: hooks/merge-guard.sh runs _guard, which calls guard.StopKill in process.
	register("_kill-check", entry{run: killCheck})
}

// killCheck is the _kill-check entry: _kill-check lead|agent [<word>...], the words of one simple
// command from its program on. guard.StopKill decides, with this system's stop signal numbers
// (signals.go's signalsStopNumbers). A refused command prints the form on one line and the reason on
// the next, and exits killCheckRefused; one that passes prints nothing and exits 0. It reads and
// writes no file. Any other arguments die with exitUsage.
func killCheck(c *call) int {
	if len(c.args) == 0 || (c.args[0] != killCheckLead && c.args[0] != killCheckAgent) {
		given := "no arguments"
		if len(c.args) > 0 {
			given = "'" + c.args[0] + "'"
		}
		return c.die(exitUsage, killCheckUsage+", and was given "+given)
	}
	form, reason := guard.StopKill(c.args[1:], c.args[0] == killCheckAgent, signalsStopNumbers)
	if form == "" {
		return 0
	}
	if _, err := io.WriteString(c.stdout, form+"\n"+reason+"\n"); err != nil {
		return c.die(exitUsage, "_kill-check: cannot print: "+err.Error())
	}
	return killCheckRefused
}
