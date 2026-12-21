package main

import (
	"fmt"
	"strconv"

	"github.com/redscaresu/swarm-dev/internal/review"
)

// reviewRoundsUnread is _decline-only-round's exit code when the story's .head is there and cannot be
// read: decline_only_round's return 1, with nothing printed.
const reviewRoundsUnread = 1

func init() {
	// bash's review_round, review_rounds and decline_only_round (bin/lib/build.sh) each run one, and
	// tell's Go reads _review-round through the bridge (cmd/swarm/tell.go).
	register("_review-round", entry{needsFrame: true, run: reviewRoundsRound})
	register("_review-rounds", entry{needsFrame: true, run: reviewRoundsBoth})
	register("_decline-only-round", entry{needsFrame: true, run: reviewRoundsDeclineOnly})
}

// reviewRoundsRound is `_review-round <slug>`: review.Round over the frame's events.tsv, on its own line.
func reviewRoundsRound(c *call) int {
	if len(c.args) != 1 {
		return reviewRoundsUsage(c, "_review-round", "<slug>")
	}
	return reviewRoundsPrint(c, "_review-round", strconv.Itoa(review.Round(c.store, c.frame.eventsLog, c.args[0])))
}

// reviewRoundsBoth is `_review-rounds <slug>`: review.Rounds over the frame's events.tsv, as
// "<round> <started>" on one line.
func reviewRoundsBoth(c *call) int {
	if len(c.args) != 1 {
		return reviewRoundsUsage(c, "_review-rounds", "<slug>")
	}
	round, started := review.Rounds(c.store, c.frame.eventsLog, c.args[0])
	return reviewRoundsPrint(c, "_review-rounds", fmt.Sprintf("%d %d", round, started))
}

// reviewRoundsDeclineOnly is `_decline-only-round <slug> <sha>`: review.DeclineOnlyRound over the
// frame's events.tsv and project, on its own line, or nothing when it is 0. A .head that cannot be read
// exits reviewRoundsUnread, printing nothing.
func reviewRoundsDeclineOnly(c *call) int {
	if len(c.args) != 2 {
		return reviewRoundsUsage(c, "_decline-only-round", "<slug> <sha>")
	}
	n, err := review.DeclineOnlyRound(c.store, c.frame.eventsLog, c.frame.project, c.args[0], c.args[1])
	if err != nil {
		return reviewRoundsUnread
	}
	if n == 0 {
		return 0
	}
	return reviewRoundsPrint(c, "_decline-only-round", strconv.Itoa(n))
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
