package main

import (
	"fmt"
	"strconv"

	"github.com/redscaresu/swarm-dev/internal/review"
)

func init() {
	// tell's Go reads it through the bridge (cmd/swarm/tell.go).
	register("_review-round", entry{needsFrame: true, run: reviewRoundsRound})
}

// reviewRoundsRound is `_review-round <slug>`: review.Round over the frame's events.tsv, on its own line.
func reviewRoundsRound(c *call) int {
	if len(c.args) != 1 {
		return reviewRoundsUsage(c, "_review-round", "<slug>")
	}
	return reviewRoundsPrint(c, "_review-round", strconv.Itoa(review.Round(c.store, c.frame.eventsLog, c.args[0])))
}

// reviewRoundsUsage stops name, which takes want, in one line with exitUsage.
func reviewRoundsUsage(c *call, name, want string) int {
	return c.die(exitUsage, name+" takes "+want+", and was given "+strconv.Itoa(len(c.args))+" argument(s)")
}

// reviewRoundsPrint prints line and a newline for name, exiting 0, or 1 when stdout cannot take it.
func reviewRoundsPrint(c *call, name, line string) int {
	if _, err := fmt.Fprintln(c.stdout, line); err != nil {
		return c.die(1, name+": cannot print: "+err.Error())
	}
	return 0
}
