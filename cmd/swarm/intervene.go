package main

import (
	"io"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/events"
	"github.com/redscaresu/swarm-dev/internal/intervene"
)

// interveneEntry is `swarm.sh intervene <kind> <cause> "<one line>"`, which bin/swarm.sh's dispatch
// runs in the binary through its marker bin/ported/intervene. main logs no line for it (target !):
// the incident line is its only one.
const interveneEntry = "intervene"

func init() {
	register(interveneEntry, entry{needsFrame: true, run: interveneRun})
}

// interveneRun logs the incident through intervene.Intervene and prints its logged: line, or dies with
// exit 1 and its line. The line is every argument after the cause, joined by spaces, as bash's
// "${*:3}"; a missing kind or cause reads as empty.
func interveneRun(c *call) int {
	kind, cause, line := interveneArg(c.args, 0), interveneArg(c.args, 1), ""
	if len(c.args) > 2 {
		line = strings.Join(c.args[2:], " ")
	}
	app := events.New(c.store, c.frame.project, c.frame.home, c.stderr)
	logged, err := intervene.Intervene(app, clock.Real(), c.frame.eventsLog, kind, cause, line)
	if err != nil {
		return c.die(1, err.Error())
	}
	_, _ = io.WriteString(c.stdout, logged+"\n")
	return 0
}

// interveneArg is args[i], or "" past its end.
func interveneArg(args []string, i int) string {
	if i < len(args) {
		return args[i]
	}
	return ""
}
