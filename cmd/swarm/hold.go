package main

import (
	"errors"
	"io"
	"io/fs"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/events"
	"github.com/redscaresu/swarm-dev/internal/hold"
)

// The forms of _hold. bash's hold (bin/swarm.sh) runs the first two for swarm.sh hold --lead and
// --release; its lead_held, unblock_startable and next run the other three.
const (
	holdLead    = "--lead"    // --lead <slug> <why>: log a lead hold
	holdRelease = "--release" // --release <slug>: log its release
	holdWhy     = "--why"     // --why <slug>: print the why of slug's lead hold
	holdSlugs   = "--slugs"   // --slugs: each held slug, one a line
	holdList    = "--list"    // --list: next's line for each lead hold (hold.Line)
)

// holdUsage is _hold's usage line, the user's two forms.
const holdUsage = "usage: swarm.sh hold --lead <slug> <why> | swarm.sh hold --release <slug>"

// The exit codes of _hold past 0. holdNotHeld is --why's and --release's for a slug under no lead
// hold, apart from 1, a die of bash's binary_run when there is no binary, so lead_held never takes that
// for no hold. holdFailed is any form's when events.tsv cannot be read or written, or a check refuses.
// exitUsage (main.go) is the code of a wrong number of arguments.
const (
	holdFailed  = 3
	holdNotHeld = 4
)

func init() {
	register("_hold", entry{needsFrame: true, run: holdCmd})
}

// holdCmd is the _hold entry. --lead checks the slug names a story on the board and the why is not
// blank, then appends one hold line, outcome lead (<why>), to events.tsv. --release appends one,
// outcome released, for a slug under a lead hold, and refuses any other. Each prints one line saying
// what it did. --why, --slugs and --list only read events.tsv, which a missing log leaves empty: a log
// that cannot be read for any other reason fails them with holdFailed, so no caller takes it for none.
func holdCmd(c *call) int {
	form := ""
	if len(c.args) > 0 {
		form = c.args[0]
	}
	switch {
	case form == holdLead && len(c.args) == 3:
		return c.holdLeadForm(c.args[1], c.args[2])
	case form == holdRelease && len(c.args) == 2:
		return c.holdReleaseForm(c.args[1])
	case form == holdWhy && len(c.args) == 2:
		holds, code := c.holdRead()
		if code != 0 {
			return code
		}
		for _, h := range holds {
			if h.Slug == c.args[1] {
				return c.holdPrint(h.Why)
			}
		}
		return holdNotHeld
	case (form == holdSlugs || form == holdList) && len(c.args) == 1:
		holds, code := c.holdRead()
		if code != 0 {
			return code
		}
		for _, h := range holds {
			line := h.Slug
			if form == holdList {
				line = hold.Line(h)
			}
			if code := c.holdPrint(line); code != 0 {
				return code
			}
		}
		return 0
	}
	return c.die(exitUsage, holdUsage)
}

// holdLeadForm is _hold --lead <slug> <why>.
func (c *call) holdLeadForm(slug, why string) int {
	if !hold.ValidSlug(slug) {
		return c.die(holdFailed, "hold --lead: bad slug '"+slug+"': "+holdUsage)
	}
	if _, err := c.store.Stat(c.frame.board + "/stories/" + slug + ".md"); err != nil {
		return c.die(holdFailed, "hold --lead: "+slug+" is not a story on the board; nothing was logged")
	}
	if strings.Trim(why, fieldSpace) == "" {
		return c.die(holdFailed, "hold --lead: say why: swarm.sh hold --lead "+slug+" '<why>'; nothing was logged")
	}
	if _, code := c.holdRead(); code != 0 {
		return code
	}
	if code := c.holdAppend(slug, hold.LeadOutcome(why)); code != 0 {
		return code
	}
	return c.holdPrint("held by the lead: " + slug + " (" + why + "): no conductor starts it and no step-up runs until " +
		"swarm.sh hold --release " + slug + ". A builder already running goes on: swarm.sh close " + slug +
		" stops it, counting no attempt and starting no step-up")
}

// holdReleaseForm is _hold --release <slug>.
func (c *call) holdReleaseForm(slug string) int {
	holds, code := c.holdRead()
	if code != 0 {
		return code
	}
	for _, h := range holds {
		if h.Slug != slug {
			continue
		}
		if code := c.holdAppend(slug, hold.Released); code != 0 {
			return code
		}
		return c.holdPrint("released: " + slug + " (held for: " + h.Why + "): the next unblock --startable prints it once it is ready")
	}
	return c.die(holdNotHeld, "hold --release: "+slug+" is not under a lead hold; nothing was logged")
}

// holdRead is the lead holds in events.tsv, none when it does not exist. A log that cannot be read
// for any other reason gives holdFailed, said on stderr.
func (c *call) holdRead() ([]hold.Hold, int) {
	data, err := c.store.ReadFile(c.frame.project + "/" + events.LogFile)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, c.die(holdFailed, "hold: cannot read "+events.LogFile+" ("+err.Error()+"), so the lead's holds are not known")
	}
	return hold.Leads(data), 0
}

// holdAppend appends the hold line for slug with outcome to events.tsv, or gives holdFailed.
func (c *call) holdAppend(slug, outcome string) int {
	err := events.New(c.store, c.frame.project, c.frame.home, c.stderr).Append(clock.Real(), hold.Command, slug, outcome)
	if err != nil {
		return c.die(holdFailed, "hold: could not write "+events.LogFile+" ("+err.Error()+"); nothing was logged")
	}
	return 0
}

// holdPrint writes line and a newline on stdout, or gives holdFailed when stdout fails to take it.
func (c *call) holdPrint(line string) int {
	if _, err := io.WriteString(c.stdout, line+"\n"); err != nil {
		return c.die(holdFailed, "hold: cannot write to stdout: "+err.Error())
	}
	return 0
}
