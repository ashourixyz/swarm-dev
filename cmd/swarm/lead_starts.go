package main

// lead_starts.go wires the one start the lead's prompt: lines make: the resume of an agent whose turn a
// sleep or outage stop cut off (internal/leadstart's SleepExit). prompt_lines.go asks for it when a line
// needs it. Its tell runs detached in a session of its own through the bridge, as the review restart's run
// does (no_agent.go), and logs its own tell:resume line.

import (
	"errors"

	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/leadprompt"
	"github.com/redscaresu/swarm-dev/internal/leadstart"
)

// leadStartsSleepExit is leadstart.SleepExit for s in c's project: whether the stop is new to the lead's
// queue, and the line's exit. A tell that could not start is told to warn, with why.
func leadStartsSleepExit(c *call, warn func(error), s leadprompt.SleepStop) (bool, string) {
	tell := *c
	tell.bridgeBashPath = true // ps shows the tell as bash's "${BASH}" started it
	return leadstart.SleepExit(leadstart.ResumeDeps{
		Store: c.store, Now: clock.Real, Project: c.frame.project,
		Start: func(agent, file, out string) int {
			pid, err := tell.bridgeStart(bridgeDetach{out: out, replace: true, session: true}, "tell", agent, "resume", file)
			if err != nil {
				warn(errors.New(agent + "'s resume did not start: " + err.Error()))
				return 0
			}
			return pid
		},
	}, s)
}
