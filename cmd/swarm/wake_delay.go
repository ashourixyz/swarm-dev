package main

import (
	"fmt"
	"strconv"
	"time"

	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/sections"
)

// wakeDelayArgs is how many arguments _wake-delay takes: <conductor> <agents.tsv> <events.tsv>
// <projects> <archive> <watch output>.
const wakeDelayArgs = 6

// wakeFloorKey is the setting _wake-delay reads: off, or a percent.
const wakeFloorKey = "wake_action_floor"

// wakeFloorOff is wakeFloorKey's off.
const wakeFloorOff = "off"

func init() {
	// bash's conductor_watch (bin/lib/lifecycle.sh) runs it on each line a conductor's watch returns.
	register("_wake-delay", entry{needsFrame: true, run: wakeDelay})
}

// wakeDelay is the _wake-delay entry: `_wake-delay <conductor> <agents.tsv> <events.tsv> <projects>
// <archive> <watch output>` prints `<seconds> <reason>`, how long the conductor's watch holds the
// output before it wakes the conductor, and the output's reason (sections.LineReason). The seconds are
// sections.Delay's, over the wakes and pace of the WakeWindowDays up to today, with the floor
// wake_action_floor sets; 0 with the floor off, and for a reason that needs action. A wrong number of
// arguments, or a clock that cannot be read, fails with one line.
func wakeDelay(c *call) int {
	if len(c.args) != wakeDelayArgs {
		return c.die(exitUsage, "_wake-delay takes <conductor> <agents.tsv> <events.tsv> <projects> <archive> <watch output>, and was given "+
			strconv.Itoa(len(c.args))+" argument(s)")
	}
	agent, output := c.args[0], c.args[5]
	reason := sections.LineReason("watch", output)
	floor := 0
	for _, s := range c.frame.settings {
		if s.key == wakeFloorKey && s.value != wakeFloorOff {
			floor, _ = strconv.Atoi(s.value)
		}
	}
	delay := 0.0
	if floor > 0 && !sections.NeedsAction(reason) {
		now, err := clock.Now()
		if err != nil {
			return c.die(1, "_wake-delay: "+err.Error())
		}
		until := now.Format(time.DateOnly)
		since := now.AddDate(0, 0, -sections.WakeWindowDays).Format(time.DateOnly)
		src := sections.WakeSource{Store: c.store, Agents: c.args[1], Events: c.args[2], Projects: c.args[3], Archive: c.args[4]} // outcome-scan: ok args[4] is the archive folder of session copies, not events.tsv
		wakes := src.Wakes(since, until, "")
		pace := sections.PaceOf(src.EventRows(since, until)).CIPace()
		delay = sections.Delay(reason, floor, sections.Counts(wakes), pace, sections.SinceLast(wakes, agent, reason, now))
	}
	_, _ = fmt.Fprintf(c.stdout, "%.0f %s\n", delay, reason)
	return 0
}
