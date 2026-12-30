package main

import (
	"errors"
	"io"
	"io/fs"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/boardstate"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/events"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/hold"
)

// The lead's two forms of swarm.sh hold.
const (
	holdLead    = "--lead"    // --lead <slug> <why>: log a lead hold
	holdRelease = "--release" // --release <slug>: log its release
)

// holdUsage is the usage line of the lead's two forms.
const holdUsage = "usage: swarm.sh hold --lead <slug> <why> | swarm.sh hold --release <slug>"

// holdRefused is the hold entry's exit when a conductor's hold, or a --release with no one slug, is
// refused, the 1 of the die bash's hold ran.
const holdRefused = 1

// The exit codes of the lead's two forms past 0. holdNotHeld is --release's for a slug under no lead hold.
// holdFailed is for an events.tsv that cannot be read or written, or a check that refuses.
const (
	holdFailed  = 3
	holdNotHeld = 4
)

func init() {
	register("hold", entry{needsFrame: true, run: holdPublicCmd})
}

// holdPublicCmd is the hold entry, swarm.sh hold. --lead <slug> <why> and --release <slug> are the
// lead's; <slug> <why> is a conductor's (hold.Conductor). The words after the
// slug are the why, joined by spaces. A --release with other than one slug, and a conductor's hold a
// check refuses or that events.tsv does not take, exit holdRefused and log nothing.
func holdPublicCmd(c *call) int {
	arg := func(i int) string {
		if i < len(c.args) {
			return c.args[i]
		}
		return ""
	}
	rest := func(from int) string {
		if from < len(c.args) {
			return strings.Join(c.args[from:], " ")
		}
		return ""
	}
	switch arg(0) {
	case holdLead:
		return c.holdLeadForm(arg(1), rest(2))
	case holdRelease:
		if len(c.args) != 2 {
			return c.die(holdRefused, "hold --release: takes one slug (swarm.sh hold --release <slug>)")
		}
		return c.holdReleaseForm(arg(1))
	}
	line, err := c.holdConductor().Hold(arg(0), rest(1))
	if err != nil {
		return c.die(holdRefused, err.Error())
	}
	return c.holdPrint(line)
}

// holdConductor is hold.Conductor over this project's board and events.tsv.
func (c *call) holdConductor() hold.Conductor {
	appender := events.New(c.store, c.frame.project, c.frame.home, c.stderr)
	return hold.Conductor{
		Reader:    frontmatter.Reader{Store: c.store, Board: c.frame.board, ProjectDir: c.frame.project},
		EventsLog: c.frame.eventsLog,
		LastEvent: func(slug string) (string, error) { return boardstate.LastEvent(c.store, c.frame.eventsLog, slug) },
		Append: func(target, outcome string) error {
			return appender.Append(clock.Real(), hold.Command, target, outcome)
		},
	}
}

// holdList prints next's line for each lead hold (hold.Line), one a line, and exits 0. A missing events.tsv
// holds none; one that cannot be read for any other reason exits holdFailed, so next never takes it for none.
func holdList(c *call) int {
	holds, code := c.holdRead()
	if code != 0 {
		return code
	}
	for _, h := range holds {
		if code := c.holdPrint(hold.Line(h)); code != 0 {
			return code
		}
	}
	return 0
}

// holdLeadForm is hold --lead <slug> <why>: it checks that slug names a story on the board and that why is
// not blank, then appends one hold line, outcome lead (<why>), to events.tsv and says so.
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

// holdReleaseForm is hold --release <slug>: it appends one hold line, outcome released, for a slug under a
// lead hold and says so, and refuses any other.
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
