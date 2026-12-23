package main

import (
	"strconv"

	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/events"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/leadblock"
)

const (
	// escalateStoryName is the entry's name.
	escalateStoryName = "_escalate-story"
	// escalateStoryFailed is the exit of an escalation whose block failed, as lead_block's exit 1 was.
	escalateStoryFailed = 1
	// escalateStoryMinArgs and escalateStoryMaxArgs bound <slug> <attempt> [prs].
	escalateStoryMinArgs = 2
	escalateStoryMaxArgs = 3
)

func init() {
	// close's escalate fill (cmd/swarm/close.go) runs escalateStory in process; this entry (marker
	// bin/ported/_escalate-story) is its form by name, logging no line of its own (bin/readonly/_escalate-story).
	register(escalateStoryName, entry{needsFrame: true, run: escalateStoryRun})
}

// escalateStoryRun is `_escalate-story <slug> <attempt> [prs]`: escalateStory with set_fm's writer
// (SET_FM_KEYS checked, under the item's lock, its holder file named as _lead-block's named it). A
// failed block exits escalateStoryFailed with bash's die text, after the step's own error when a write
// failed (stateCause). With an empty slug or attempt, or other than two or three arguments, it exits
// exitUsage with one line, as the arm's ${1:?slug} and ${2:?attempt} refused them.
func escalateStoryRun(c *call) int {
	n := len(c.args)
	if n < escalateStoryMinArgs || n > escalateStoryMaxArgs || c.args[0] == "" || c.args[1] == "" {
		return c.die(exitUsage, escalateStoryName+" takes <slug> <attempt> [prs], and was given "+strconv.Itoa(n)+" argument(s)")
	}
	prs := ""
	if n == escalateStoryMaxArgs {
		prs = c.args[2]
	}
	wait, waitErr := stateLockWait()
	w := frontmatter.Writer{
		Reader:    frontmatter.Reader{Store: c.store, Board: c.frame.board, ProjectDir: c.frame.project},
		Lock:      c.stateLock(waitErr),
		Wait:      wait,
		CheckKeys: true,
	}
	if err := escalateStory(c, w, c.args[0], c.args[1], prs); err != nil {
		c.stateCause(stateSetName, err)
		return c.die(escalateStoryFailed, err.Error())
	}
	return 0
}

// escalateStory is escalate_story <slug> <attempt> <prs>: leadblock.Escalate over the frame's agents.tsv
// and events.tsv with writer w, its escalated line appended as record_event's (a failed append is
// dropped) and its line on stdout. It runs with TERM, HUP and INT ignored, as _lead-block's write ran,
// so a signal never leaves kind: lead without escalated_from:; they stay ignored after it, which ends
// only the run it is the last step of (close's counted attempt, or this entry).
func escalateStory(c *call, w frontmatter.Writer, slug, attempt, prs string) error {
	d := leadblock.Escalation{
		Writer: w, AgentsLog: c.frame.agentsLog, EventsLog: c.frame.eventsLog, Out: c.stdout,
		Record: func(command, target, outcome string) {
			_ = events.New(c.store, c.frame.project, c.frame.home, c.stderr).Append(clock.Real(), command, target, outcome)
		},
	}
	var err error
	ignoreStops(func() { err = leadblock.Escalate(d, slug, attempt, prs) })
	return err
}
