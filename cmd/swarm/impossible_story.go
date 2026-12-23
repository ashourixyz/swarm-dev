package main

import (
	"fmt"
	"strconv"

	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/leadblock"
)

const (
	// impossibleStoryName is the entry's name.
	impossibleStoryName = "_impossible-story"
	// impossibleStoryFailed is the exit of a block that failed, as lead_block's exit 1.
	impossibleStoryFailed = 1
	// impossibleStoryMinArgs and impossibleStoryMaxArgs bound <slug> <listed> [prs].
	impossibleStoryMinArgs = 2
	impossibleStoryMaxArgs = 3
	// impossibleStoryListed is <listed> when the close listed the story's PRs.
	impossibleStoryListed = "1"
	// impossibleStoryUsage starts the line a call with the wrong arguments prints.
	impossibleStoryUsage = impossibleStoryName + " takes <slug> <listed> [prs], the first two not empty"
)

func init() {
	// bin/swarm.sh's dispatch runs it for `swarm.sh _impossible-story <slug> <listed> [prs]` (marker
	// bin/ported/_impossible-story); close calls impossibleStoryWrite itself. bin/readonly/_impossible-story
	// keeps it out of events.tsv, as the arm it replaced was.
	register(impossibleStoryName, entry{needsFrame: true, run: impossibleStoryRun})
}

// impossibleStoryRun is the _impossible-story entry: impossibleStoryWrite over the frame's board and
// project, its Sets set_fm's (SET_FM_KEYS checked, under the item's lock, whose holder file names
// the command bash handed over, as lead_block handed CALL_LINE over). A failed block exits impossibleStoryFailed with bash's die text, after
// the step's own error when a write failed (stateCause); a signal held through the write exits 128+N.
// With other than two or three arguments, or an empty slug or <listed>, it exits exitUsage with one line.
func impossibleStoryRun(c *call) int {
	n := len(c.args)
	if n < impossibleStoryMinArgs || n > impossibleStoryMaxArgs || c.args[0] == "" || c.args[1] == "" {
		return c.die(exitUsage, impossibleStoryUsage+", and was given "+strconv.Itoa(n)+" argument(s)")
	}
	in := leadblock.ImpossibleInput{Slug: c.args[0], Listed: c.args[1] == impossibleStoryListed}
	if n == impossibleStoryMaxArgs {
		in.PRs = c.args[2]
	}
	wait, waitErr := stateLockWait()
	w := frontmatter.Writer{
		Reader:    frontmatter.Reader{Store: c.store, Board: c.frame.board, ProjectDir: c.frame.project},
		Lock:      c.stateLock(waitErr),
		Wait:      wait,
		CheckKeys: true,
	}
	code, err := impossibleStoryWrite(c, w, in)
	if err != nil {
		c.stateCause(stateSetName, err)
		return c.die(impossibleStoryFailed, err.Error())
	}
	return code
}

// impossibleStoryWrite is impossible_story: leadblock.Impossible over w and the frame's events log, with
// TERM, HUP and INT held while it writes (holdStops), so none leaves kind: lead without escalated_from:,
// then its line on c.stdout. A signal that came during the write gives 128+N and prints no line, as
// bash's shell stopped once lead_block's write returned. It gives 0 otherwise, or Impossible's error.
func impossibleStoryWrite(c *call, w frontmatter.Writer, in leadblock.ImpossibleInput) (int, error) {
	var line string
	var err error
	sig := holdStops(func() { line, err = leadblock.Impossible(w, c.frame.eventsLog, in) })
	if err != nil {
		return 0, err
	}
	for _, s := range stops {
		if s.sig == sig {
			return signalsExitBase + int(s.sig), nil
		}
	}
	_, _ = fmt.Fprintln(c.stdout, line) // as lead_block's count, a line stdout cannot take is lost
	return 0, nil
}

// impossibleStoryClose is close's ImpossibleStory: impossibleStoryWrite over close's writer, whose
// lock's holder file names the close's command. A signal held through the write ends the close with 128+N once
// the block is written (a closeArmError with no line, as the bridged arm's exit was), so it clears
// nothing.
func impossibleStoryClose(c *call, w frontmatter.Writer, in leadblock.ImpossibleInput) error {
	code, err := impossibleStoryWrite(c, w, in)
	if err == nil && code != 0 {
		return &closeArmError{code: code}
	}
	return err
}
