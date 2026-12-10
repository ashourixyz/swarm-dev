package main

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/herdr"
	"github.com/redscaresu/swarm-dev/internal/herdrwait"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/report"
	"github.com/redscaresu/swarm-dev/internal/sessions"
)

// pollLoopArgs is how many arguments _poll-loop takes: <socket> <pane> <name> <first-ms> <slice-ms>
// <deadline-ms> <since|-> <slug|-> <stall_minutes> <agents.tsv> <projects> <sessions> <idle|->.
const pollLoopArgs = 13

// pollLoopFailed is _poll-loop's exit code when herdr's event stream failed: it prints the
// milliseconds left of the slice, for the caller to wait out on herdr agent wait.
const pollLoopFailed = 2

// pollLoopNone is the argument that says there is no since or no story, or that the wait is no wait
// --idle.
const pollLoopNone = "-"

// pollLoopIdle is the last argument on a wait --idle.
const pollLoopIdle = "idle"

// The files _poll-loop reads under the project, as bash's EVENTS_LOG and PANE_DIR name them.
const (
	pollLoopEvents  = "/.swarm/events.tsv"
	pollLoopPaneDir = "/.swarm/panes/"
)

func init() {
	// bash's poll_loop (bin/lib/agents.sh) runs it as settle's wake-up.
	register("_poll-loop", entry{needsFrame: true, run: func(c *call) int { return pollLoopCmd(c, herdr.Runner{}) }})
}

// pollLoopCmd is the _poll-loop entry, `_poll-loop <socket> <pane> <name> <first-ms> <slice-ms>
// <deadline-ms> <since|-> <slug|-> <stall_minutes> <agents.tsv> <projects> <sessions> <idle|->`. It runs
// herdrwait.PollLoop on herdr's event stream at <socket> for <pane>: a first slice of <first-ms>, then
// slices of <slice-ms>, none past <deadline-ms> (epoch milliseconds), for as long as each slice is
// quiet. <name>'s session is the one <agents.tsv> records, its file in <sessions> and its logs under
// <projects>, a glob. <since> and <slug> are a wait --stall's start and story. On a wait --idle the
// loop also reads that session's log, the one _turn-over reads under <projects>, found again each slice. It exits 0 when a bash
// pass is due, printing PollEnd.Seen (epoch seconds) and PollEnd.Sum on one line when it has them,
// for pane_check, and nothing when not. When the stream fails it prints the
// milliseconds left of the slice, then on the same line what it saw of the screen as above, and exits
// pollLoopFailed. It writes no file. A wrong number of arguments, a number that is not one, or a last
// argument other than idle or -, fails with one line and exitUsage.
func pollLoopCmd(c *call, runner iface.AgentRunner) int {
	if len(c.args) != pollLoopArgs {
		return c.die(exitUsage, "_poll-loop takes <socket> <pane> <name> <first-ms> <slice-ms> <deadline-ms> "+
			"<since|-> <slug|-> <stall_minutes> <agents.tsv> <projects> <sessions> <idle|->, and was given "+
			strconv.Itoa(len(c.args))+" argument(s)")
	}
	a := c.args
	nums := make([]int64, 0, 4)
	for _, s := range []string{a[3], a[4], a[5], a[8]} { // outcome-scan: ok the entry's own arguments; a[4] is <slice-ms>, and no events.tsv row is read
		n, err := strconv.ParseInt(s, 10, 64)
		if err != nil {
			return c.die(exitUsage, "_poll-loop: '"+s+"' is not a whole number")
		}
		nums = append(nums, n)
	}
	if a[12] != pollLoopIdle && a[12] != pollLoopNone {
		return c.die(exitUsage, "_poll-loop: the last argument is idle or -, not '"+a[12]+"'")
	}
	name, log, projects := a[2], a[9], a[10]
	w := herdrwait.PollWatch{
		Session:      sessions.Sessions{Store: c.store, Projects: projects}.SessionID(log, name),
		Sessions:     a[11],
		PaneFile:     c.frame.project + pollLoopPaneDir + name,
		StallMinutes: int(nums[3]),
		Events:       c.frame.project + pollLoopEvents,
		Name:         name,
		Newest:       func() (int64, bool) { return sessionNewest(c, log, name, projects) },
	}
	if a[6] != pollLoopNone {
		w.Since = a[6]
	}
	if a[12] == pollLoopIdle {
		w.Log = func() string { return report.Logs{Store: c.store}.SessionLog(projects, w.Session, "") }
	}
	if a[7] != pollLoopNone {
		w.Slug, w.StoryFile = a[7], c.frame.board+"/stories/"+a[7]+".md"
	}
	loop := herdrwait.PollLoop{
		Runner: runner, Store: c.store, Socket: a[0], Pane: a[1],
		Slice: time.Duration(nums[1]) * time.Millisecond, Deadline: time.UnixMilli(nums[2]), Watch: w,
	}
	end, err := loop.Run(time.Duration(nums[0]) * time.Millisecond)
	if err != nil {
		// A stdout that fails to take the line leaves the caller its own slice, which it waits out
		// instead, and pane_check its own clock.
		_, _ = fmt.Fprintln(c.stdout, strings.TrimSpace(strconv.FormatInt(end.Left, 10)+" "+pollLoopSeen(end)))
		return pollLoopFailed
	}
	if line := pollLoopSeen(end); line != "" {
		// A stdout that fails to take the time leaves pane_check its own clock, now, as before the loop.
		_, _ = fmt.Fprintln(c.stdout, line)
	}
	return 0
}

// pollLoopSeen is end's Seen as epoch seconds and its Sum after it; "" with no Seen.
func pollLoopSeen(end herdrwait.PollEnd) string {
	if end.Seen.IsZero() {
		return ""
	}
	return strconv.FormatInt(end.Seen.Unix(), 10) + " " + end.Sum
}
