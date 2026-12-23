package main

import (
	"errors"
	"fmt"
	"strconv"

	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/events"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/leadblock"
)

const (
	// heldStoryName is the entry's name.
	heldStoryName = "_held-story"
	// heldStoryFailed is the exit of a hold that failed, as lead_block's and set_fm's die exited.
	heldStoryFailed = 1
	// heldStoryMinArgs and heldStoryMaxArgs bound <slug> <cause> [prs].
	heldStoryMinArgs = 2
	heldStoryMaxArgs = 3
	// heldStoryUsage starts the line a call with the wrong arguments prints.
	heldStoryUsage = heldStoryName + " takes <slug> <cause> [prs], the slug and cause not empty"
)

func init() {
	// close (cmd/swarm/close.go) holds a paused or cleared-on-error build's story through heldStoryHold
	// in its own process; this entry runs the same hold alone. It stays read-only (bin/readonly/_held-story):
	// close logs the line.
	register(heldStoryName, entry{needsFrame: true, run: heldStoryRun})
}

// heldStoryRun is the _held-story entry, `_held-story <slug> <cause> [prs]`: heldStoryHold over the frame's
// board and project, each Set set_fm's (SET_FM_KEYS checked, under the item's lock). A failed hold exits
// heldStoryFailed with bash's die text, after the step's own error when a write failed (stateCause); a
// signal that came during it exits 128+N once the hold is done. With fewer than two arguments, more than
// three or an empty slug or cause it exits exitUsage with one line, where bash's ${1:?slug} stopped it.
func heldStoryRun(c *call) int {
	n := len(c.args)
	if n < heldStoryMinArgs || n > heldStoryMaxArgs || c.args[0] == "" || c.args[1] == "" {
		return c.die(exitUsage, heldStoryUsage+", and was given "+strconv.Itoa(n)+" argument(s)")
	}
	var prs string
	if n == heldStoryMaxArgs {
		prs = c.args[2]
	}
	wait, waitErr := stateLockWait()
	w := frontmatter.Writer{
		Reader:    frontmatter.Reader{Store: c.store, Board: c.frame.board, ProjectDir: c.frame.project},
		Lock:      c.stateLock(waitErr),
		Wait:      wait,
		CheckKeys: true,
	}
	err := heldStoryHold(c, w, c.args[0], c.args[1], prs)
	var stop *closeArmError
	if errors.As(err, &stop) {
		return stop.code
	}
	if err != nil {
		c.stateCause(stateSetName, err)
		return c.die(heldStoryFailed, err.Error())
	}
	return 0
}

// heldStoryHold is leadblock.Held over w, its held line in c's events.tsv and the line it gives on
// c.stdout. It runs with TERM, HUP and INT held (holdStops), so a signal never leaves kind: lead
// without escalated_from: or held_for:. One that came then ends the run once the hold is done: it gives a
// closeArmError with no line and exit 128+N, which close ends on as on an arm's exit. Held's error it
// gives as it is.
func heldStoryHold(c *call, w frontmatter.Writer, slug, cause, prs string) error {
	// record_event never fails the hold.
	record := func(command, target, outcome string) {
		_ = events.New(c.store, c.frame.project, c.frame.home, c.stderr).Append(clock.Real(), command, target, outcome)
	}
	var line string
	var err error
	sig := holdStops(func() { line, err = leadblock.Held(w, slug, cause, prs, record) })
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintln(c.stdout, line); err != nil {
		return err
	}
	for _, s := range stops {
		if s.sig == sig {
			return &closeArmError{code: signalsExitBase + int(s.sig)}
		}
	}
	return nil
}
