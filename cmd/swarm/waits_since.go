package main

// waits_since.go is swarm.sh waits --since <time>: what merged, what was held or escalated and what came to wait
// on the user from a time on. The first two parts are events.tsv's (next.WaitSinceEvents); the third is waits' own
// rows, by their times. It asks GitHub nothing.

import (
	"strconv"
	"time"

	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/next"
)

const (
	waitsSinceFlag  = "--since"
	waitsSinceUsage = "usage: swarm.sh waits --since <time>: a duration back from now (8h, 90m), a day (2027-01-01) " +
		"or a local minute (2027-01-01T18:00), and no time in the future"
	// waitsSinceEnd is the line under the rows that came to wait.
	waitsSinceEnd = "  swarm.sh waits lists everything that waits on you"
)

func init() {
	registerWaits(waitsSinceFlag, waitsForm{usage: waitsSinceFlag + " <time>", run: waitsSince})
}

// waitsSince is the form: another count of arguments than one, or no time, exits exitUsage before any read.
func waitsSince(c *call, args []string) int {
	if len(args) != 1 {
		return c.die(exitUsage, waitsSinceUsage)
	}
	since, ok := next.WaitSinceTime(args[0], clock.Real())
	if !ok {
		return c.die(exitUsage, waitsSinceUsage)
	}
	log, err := c.store.ReadFile(c.frame.eventsLog)
	gap := next.WaitSinceGap(log, err, since)
	merged, held, pacing := next.WaitSinceEvents(log, since)
	at := " since " + since.Format(next.WaitSinceMinute)
	heading := waitsSincePart("Merged"+at, append(merged, next.WaitSinceNote(len(merged) > 0, gap, since))) +
		waitsSincePart("Held or escalated"+at, append(held, next.WaitSinceNote(len(held) > 0, gap, since), pacing)) +
		"Came to wait on you" + at
	return waitsReport(c, heading, func(rows []waitsRow) []waitsRow { return waitsSinceRows(rows, gap, since) })
}

// waitsSincePart is a part of the report: its heading, its lines but for the empty ones, and an empty line.
func waitsSincePart(heading string, lines []string) string {
	for _, l := range lines {
		if l != "" {
			heading += "\n" + l
		}
	}
	return heading + "\n\n"
}

// waitsSinceRows is the rows whose wait began at since or after it, then a count of those whose age is not
// known, each read that failed, and the line that names the whole list.
func waitsSinceRows(rows []waitsRow, gap string, since time.Time) []waitsRow {
	var kept, unread []waitsRow
	unknown := 0
	for _, r := range rows {
		switch {
		case r.Since.IsZero() && r.Said: // what could not be read, which is no row of an unknown age
			unread = append(unread, r)
		case r.Since.IsZero():
			unknown++
		case !r.Since.Before(since):
			kept = append(kept, r)
		}
	}
	said := func(line string) { kept = append(kept, waitsRow{Text: line, Said: true}) }
	if note := next.WaitSinceNote(len(kept) > 0, gap, since); note != "" {
		said(note)
	}
	if unknown > 0 {
		said("  age not known, so they may be new: " + strconv.Itoa(unknown))
	}
	kept = append(kept, unread...)
	said(waitsSinceEnd)
	return kept
}
