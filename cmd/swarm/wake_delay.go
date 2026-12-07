package main

import (
	"fmt"
	"strconv"
	"time"

	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/sections"
)

// wakeDelayArgs is how many arguments _wake-delay takes: <agents.tsv> <events.tsv> <projects>
// <archive> <watch output>.
const wakeDelayArgs = 5

// wakeFloorKey is the setting _wake-delay reads: off, or a percent.
const wakeFloorKey = "wake_action_floor"

func init() {
	// bash's conductor_watch (bin/lib/lifecycle.sh) runs it on the line a conductor's watch returns.
	register("_wake-delay", entry{needsFrame: true, run: wakeDelay})
}

// wakeDelay is the _wake-delay entry: `_wake-delay <agents.tsv> <events.tsv> <projects> <archive>
// <watch output>` prints `<seconds> <reason>`: how long the conductor's watch holds the output before it
// wakes the conductor, and the output's reason (sections.LineReason). The seconds are sections.Delay's,
// over every conductor's wakes and the repo's pace in the WakeWindowDays up to today, with the floor
// wake_action_floor sets and the age the output's no-checks line gives. They are 0 with the floor off
// (a value that is no number reads as off), for a reason that needs action, and for output with no age.
// A wrong number of arguments, or a clock that cannot be read, fails with one line.
func wakeDelay(c *call) int {
	if len(c.args) != wakeDelayArgs {
		return c.die(exitUsage, "_wake-delay takes <agents.tsv> <events.tsv> <projects> <archive> <watch output>, and was given "+
			strconv.Itoa(len(c.args))+" argument(s)")
	}
	output := c.args[4] // outcome-scan: ok args[4] is the watch output, not events.tsv
	reason := sections.LineReason("watch", output)
	floor, _ := strconv.Atoi(c.frame.setting(wakeFloorKey))
	age, aged := sections.LineAge(output)
	delay := 0.0
	if floor > 0 && aged && !sections.NeedsAction(reason) {
		now, err := clock.Now()
		if err != nil {
			return c.die(1, "_wake-delay: "+err.Error())
		}
		until := now.Format(time.DateOnly)
		since := now.AddDate(0, 0, -sections.WakeWindowDays).Format(time.DateOnly)
		src := sections.WakeSource{Store: c.store, Agents: c.args[0], Events: c.args[1], Projects: c.args[2], Archive: c.args[3]}
		pace := sections.PaceOf(src.EventRows(since, until)).CIPace()
		delay = sections.Delay(reason, floor, sections.Counts(src.Wakes(since, until, "")), pace, age)
	}
	_, _ = fmt.Fprintf(c.stdout, "%.0f %s\n", delay, reason)
	return 0
}
