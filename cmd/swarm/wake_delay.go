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
// conductor, and the output's reason (sections.LineReason): wakeDelay's seconds for that reason, with the
// age the output's no-checks line gives. They are 0 for output with no age. The watch entry (watch.go)
// runs it on the first line a scoped watch returns. A clock that cannot be read is an error.
func wakeDelayFor(c *call, output string) (float64, string, error) {
	reason := sections.LineReason("watch", output)
	age, aged := sections.LineAge(output)
	if !aged {
		return 0, reason, nil
	}
	delay, err := wakeDelay(c, reason, age)
	return delay, reason, err
}

// wakeDelay is how long a conductor's wake for reason is held, age seconds after what it is for began:
// sections.Delay's seconds, over every conductor's wakes in agents.tsv, events.tsv, the Claude projects
// and the sessions archive (the frame's) and the repo's pace in the WakeWindowDays up to today, with the
// floor wake_action_floor sets. It is 0 with the floor off (a value that is no number reads as off) and
// for a reason that needs action, with nothing read. The wait entry (wait.go) runs it on a conductor's
// wait that reached its deadline busy. A clock that cannot be read is an error.
func wakeDelay(c *call, reason string, age float64) (float64, error) {
	floor := wakeFloor(c)
	if floor <= 0 || sections.NeedsAction(reason) {
		return 0, nil
	}
	now, err := clock.Now()
	if err != nil {
		return 0, err
	}
	until := now.Format(time.DateOnly)
	since := now.AddDate(0, 0, -sections.WakeWindowDays).Format(time.DateOnly)
	f := c.frame
	src := sections.WakeSource{Store: c.store, Agents: f.agentsLog, Events: f.eventsLog, Projects: f.claudeProjects, Archive: f.sessionsDir}
	pace := sections.PaceOf(src.EventRows(since, until)).CIPace()
	return sections.Delay(reason, floor, sections.Counts(src.Wakes(since, until, "")), pace, age), nil
}

// wakeFloor is wake_action_floor's percent, 0 for off or a value that is no number.
func wakeFloor(c *call) int {
	floor, _ := strconv.Atoi(c.frame.setting(wakeFloorKey))
	return floor
}
