package main

import (
	"fmt"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/reset"
)

const (
	// resetName is the entry's name, the command swarm.sh runs it for.
	resetName = "reset"
	// resetFailed is the exit of a reset that failed or was refused, as bash's die exits.
	resetFailed = 1
)

func init() {
	// bin/swarm.sh's dispatch runs it for `swarm.sh reset <slug> <reason>` (marker bin/ported/reset).
	// main still logs its events.tsv line, reset:held for a story held when it started.
	register(resetName, entry{needsFrame: true, run: resetRun})
}

// resetRun is the reset entry: reset.Reset over the frame's board, project and events.tsv, <slug> its
// first argument and <reason> the rest joined by spaces, as `reset_story "${1:-}" "${*:2}"` took them.
// Each Set is set_fm's: SET_FM_KEYS checked, under the item's lock, whose holder file names the
// command, as set_fm handed CALL_LINE over, and no TERM, HUP or INT cuts the waits and writes
// (ignoreStops): one that comes ends the run once they are done. It prints reset's line, or exits resetFailed with its die text, after the step's own
// error when a write failed (stateCause).
func resetRun(c *call) int {
	slug, reason := "", ""
	if len(c.args) > 0 {
		slug, reason = c.args[0], strings.Join(c.args[1:], " ")
	}
	wait, waitErr := stateLockWait()
	holder := strings.Join(append([]string{resetName}, c.args...), " ")
	d := reset.Deps{
		Writer: frontmatter.Writer{
			Reader:    frontmatter.Reader{Store: c.store, Board: c.frame.board, ProjectDir: c.frame.project},
			Lock:      c.stateLockAs(waitErr, holder),
			Wait:      wait,
			CheckKeys: true,
		},
		EventsLog: c.frame.eventsLog,
	}
	var line string
	var err error
	ignoreStops(func() { line, err = reset.Reset(d, slug, reason) })
	if err != nil {
		// A failed write says its step's own error first, as set_fm's _state-set did.
		c.stateCause(stateSetName, err)
		return c.die(resetFailed, err.Error())
	}
	_, _ = fmt.Fprintln(c.stdout, line)
	return 0
}
