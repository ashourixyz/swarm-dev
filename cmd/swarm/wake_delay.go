package main

import (
	"strconv"
	"time"

	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/sections"
)

// wakeFloorKey is the setting wakeDelayFor reads: off, or a percent.
const wakeFloorKey = "wake_action_floor"

// wakeDelayFor is how long a conductor's watch holds output, the line it found, before it wakes the
// conductor, and the output's reason (sections.LineReason): sections.Delay's seconds, over every
// conductor's wakes in agents.tsv, events.tsv, the Claude projects and the sessions archive (the
// frame's) and the repo's pace in the WakeWindowDays up to today, with the floor wake_action_floor sets
// and the age the output's no-checks line gives. They are 0 with the floor off (a value that is no
// number reads as off), for a reason that needs action, and for output with no age. The watch entry
// (watch.go) runs it on the first line a scoped watch returns. A clock that cannot be read is an error.
func wakeDelayFor(c *call, output string) (float64, string, error) {
	reason := sections.LineReason("watch", output)
	floor, _ := strconv.Atoi(c.frame.setting(wakeFloorKey))
	age, aged := sections.LineAge(output)
	if floor <= 0 || !aged || sections.NeedsAction(reason) {
		return 0, reason, nil
	}
	now, err := clock.Now()
	if err != nil {
		return 0, reason, err
	}
	until := now.Format(time.DateOnly)
	since := now.AddDate(0, 0, -sections.WakeWindowDays).Format(time.DateOnly)
	f := c.frame
	src := sections.WakeSource{Store: c.store, Agents: f.agentsLog, Events: f.eventsLog, Projects: f.claudeProjects, Archive: f.sessionsDir}
	pace := sections.PaceOf(src.EventRows(since, until)).CIPace()
	return sections.Delay(reason, floor, sections.Counts(src.Wakes(since, until, "")), pace, age), reason, nil
}
