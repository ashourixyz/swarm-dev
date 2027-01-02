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
	"github.com/redscaresu/swarm-dev/internal/graph"
	"github.com/redscaresu/swarm-dev/internal/hold"
	"github.com/redscaresu/swarm-dev/internal/leadstop"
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

// holdEpicActive is the one status: of an epic that --lead holds.
const holdEpicActive = "active"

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
		Reader:    c.holdReader(),
		EventsLog: c.frame.eventsLog,
		LastEvent: func(slug string) (string, error) { return boardstate.LastEvent(c.store, c.frame.eventsLog, slug) },
		Append: func(target, outcome string) error {
			return appender.Append(clock.Real(), hold.Command, target, outcome)
		},
	}
}

// holdReader reads this project's board.
func (c *call) holdReader() frontmatter.Reader {
	return frontmatter.Reader{Store: c.store, Board: c.frame.board, ProjectDir: c.frame.project}
}

// holdList prints next's line for each lead hold (hold.Line, or hold.EpicLine for an epic's), one a line,
// and exits 0. A missing events.tsv holds none; one that cannot be read for any other reason exits
// holdFailed, so next never takes it for none.
func holdList(c *call) int {
	holds, code := c.holdRead()
	if code != 0 {
		return code
	}
	for _, h := range holds {
		line := hold.Line(h)
		if hold.NamesEpic(c.holdReader(), h.Slug) {
			line = hold.EpicLine(h)
		}
		if code := c.holdPrint(line); code != 0 {
			return code
		}
	}
	return 0
}

// holdLeadForm is hold --lead <slug> <why>: it checks that slug names a story on the board, or an epic it
// can hold (holdEpicRefusal), and that why is not blank, then appends one hold line, outcome lead (<why>),
// to events.tsv and says so.
func (c *call) holdLeadForm(slug, why string) int {
	if !hold.ValidSlug(slug) {
		return c.die(holdFailed, "hold --lead: bad slug '"+slug+"': "+holdUsage)
	}
	epic := hold.NamesEpic(c.holdReader(), slug)
	if epic {
		if why := c.holdEpicRefusal(slug); why != "" {
			return c.die(holdFailed, "hold --lead: "+why+"; nothing was logged")
		}
	} else if _, err := c.store.Stat(c.frame.board + "/stories/" + slug + ".md"); err != nil {
		return c.die(holdFailed, "hold --lead: "+slug+" is not a story or an epic on the board; nothing was logged")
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
	if epic {
		return c.holdPrint("held by the lead: " + slug + " (" + why + "): next offers no plan of this epic until " +
			"swarm.sh hold --release " + slug + ". A plan already running goes on")
	}
	return c.holdPrint("held by the lead: " + slug + " (" + why + "): no conductor starts it and no step-up runs until " +
		"swarm.sh hold --release " + slug + ". A builder already running goes on: swarm.sh close " + slug +
		" stops it, counting no attempt and starting no step-up")
}

// holdEpicRefusal is why the lead cannot hold the epic slug, "" when it can: only an active epic with no
// story on the board, an after: lead story counting too, waits for a plan.
func (c *call) holdEpicRefusal(slug string) string {
	r := c.holdReader()
	out, _, err := r.FM(r.Board+"/epics/"+slug+".md", "status")
	if err != nil {
		return "cannot read epic " + slug + "'s status (" + err.Error() + ")"
	}
	if status := strings.TrimRight(string(out), "\n"); status != holdEpicActive {
		return "epic " + slug + " is not active (its status: is '" + status + "'), so no plan of it starts"
	}
	g := graph.Graph{Reader: r}
	stories, serr := g.EpicStories(slug)
	after, aerr := g.EpicHasAfter(slug)
	if err := errors.Join(serr, aerr); err != nil {
		return "cannot read whether epic " + slug + " has stories (" + err.Error() + ")"
	}
	if len(stories) > 0 || after {
		return "epic " + slug + " has stories on the board: hold its stories instead"
	}
	return ""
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
		if hold.NamesEpic(c.holdReader(), slug) {
			return c.holdPrint("released: " + slug + " (held for: " + h.Why + "): next offers this epic's plan again once nothing it depends on holds it")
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

// holdAppend appends the hold line for slug with outcome to events.tsv, or gives holdFailed. Then it removes
// the step the lead's Stop hook keeps (leadstop.StepPath), which the hold may have changed: the hook sees
// only a change on the board. A step it cannot remove goes stale in leadstop.CacheSeconds by itself.
func (c *call) holdAppend(slug, outcome string) int {
	err := events.New(c.store, c.frame.project, c.frame.home, c.stderr).Append(clock.Real(), hold.Command, slug, outcome)
	if err != nil {
		return c.die(holdFailed, "hold: could not write "+events.LogFile+" ("+err.Error()+"); nothing was logged")
	}
	_ = c.store.Remove(leadstop.StepPath(c.frame.project))
	return 0
}

// holdPrint writes line and a newline on stdout, or gives holdFailed when stdout fails to take it.
func (c *call) holdPrint(line string) int {
	if _, err := io.WriteString(c.stdout, line+"\n"); err != nil {
		return c.die(holdFailed, "hold: cannot write to stdout: "+err.Error())
	}
	return 0
}
