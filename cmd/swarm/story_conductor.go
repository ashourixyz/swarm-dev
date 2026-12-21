package main

// The _story-conductor entry: bash's story_conductor (bin/lib/build.sh), the conductor a review agent
// tells when it stops, through internal/review's Conductor. bash reaches it only through binary_run,
// for `_lead-reads conductor`; the _review-brief entry (cmd/swarm/review_brief.go) runs it in process.

import (
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/review"
)

// storyConductorEntry is the entry's name.
const storyConductorEntry = "_story-conductor"

func init() {
	register(storyConductorEntry, entry{needsFrame: true, run: storyConductorCmd})
}

// storyConductorCmd is `_story-conductor <slug>`: it prints the conductor's name and exits 0, with each
// read it went on without said on stderr. It exits 1 when the frame has no backlog conductor's name or
// the board cannot be read, and exitUsage with other than one slug.
func storyConductorCmd(c *call) int {
	if len(c.args) != 1 || c.args[0] == "" {
		return c.die(exitUsage, storyConductorEntry+" takes <slug>, and was given "+strconv.Itoa(len(c.args))+" argument(s)")
	}
	if _, err := c.frame.backlogConductor(); err != nil {
		return c.die(1, storyConductorEntry+": "+err.Error())
	}
	w, err := newNextWire(c, nextMode{})
	if err != nil {
		return c.die(1, storyConductorEntry+": "+err.Error())
	}
	defer w.close(false)
	name, err := review.Conductor(review.ConductorDeps{
		Epic: func(slug string) string {
			out, _, _ := w.reader.FM(c.frame.board+"/"+nextStories+"/"+slug+nextItemExt, storyConductorEpicKey)
			return strings.TrimRight(string(out), "\n")
		},
		NoteGroup:      w.holds().NoteGroup,
		GroupConductor: w.conduct().GroupConductor,
	}, c.args[0])
	w.warn(err)
	w.flush()
	return w.nextFormPrint([]string{name}, 0)
}

// storyConductorEpicKey is the story's front-matter key its epic is under.
const storyConductorEpicKey = "epic"
