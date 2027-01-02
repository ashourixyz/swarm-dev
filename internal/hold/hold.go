// Package hold is a hold on a story: a conductor's, for one wave (Conductor), and the lead's. The
// lead's, swarm.sh hold --lead <slug> <why>, keeps the story out of every conductor's start, and out
// of a step-up, until swarm.sh hold --release <slug> lifts it. It also takes an active epic with no
// story (NamesEpic), whose plan next then never offers. Both are hold lines in events.tsv, as a
// conductor's own hold line is. Their outcomes tell them apart: a conductor logs ok (<why>), the lead
// logs lead (<why>) and released. The story's last lead or released line says whether it is held, so
// a conductor's hold line, logged after the lead's, never lifts it.
// Each lead function takes the bytes the caller read; none reads a file. Conductor reads through its
// Reader's store and writes through its Append.
package hold

import (
	"errors"
	"regexp"
	"sort"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/eventsoutcome"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
)

// Command is the events.tsv command of every hold line, the conductor's and the lead's.
const Command = "hold"

// Released is the outcome of the line hold --release logs.
const Released = "released"

// leadOpen and leadClose wrap the why in the outcome of the line hold --lead logs.
const (
	leadOpen  = "lead ("
	leadClose = ")"
)

// The columns of an events.tsv row that Leads reads: the command and the target.
const (
	commandCol = 1
	targetCol  = 2
)

// slugPattern is a story slug, as bash's hold checks it.
const slugPattern = `^[a-z0-9-]+$`

var slugShape = regexp.MustCompile(slugPattern)

// Hold is one story or epic under a lead hold, and the why the lead gave.
type Hold struct {
	Slug, Why string
}

// ValidSlug reports whether slug has a story slug's shape.
func ValidSlug(slug string) bool { return slugShape.MatchString(slug) }

// LeadOutcome is the outcome of the line hold --lead logs for why.
func LeadOutcome(why string) string { return leadOpen + why + leadClose }

// Leads is each story under a lead hold in events, the bytes of events.tsv, sorted by slug. A story is
// held when its last hold line with a lead or released outcome is a lead one; its why is that line's.
// Every other line, a conductor's hold line among them, leaves it as it was. Empty for a nil log.
func Leads(events []byte) []Hold {
	held := map[string]string{}
	for _, line := range strings.Split(string(events), "\n") {
		row := strings.Split(line, "\t")
		if len(row) <= targetCol || row[commandCol] != Command {
			continue
		}
		slug, outcome := row[targetCol], eventsoutcome.Outcome(row)
		if outcome == Released {
			delete(held, slug)
		} else if why, ok := leadWhy(outcome); ok {
			held[slug] = why
		}
	}
	out := make([]Hold, 0, len(held))
	for slug, why := range held {
		out = append(out, Hold{Slug: slug, Why: why})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Slug < out[j].Slug })
	return out
}

// Why is the why of slug's lead hold in events, and whether slug is under one (Leads).
func Why(events []byte, slug string) (string, bool) {
	for _, h := range Leads(events) {
		if h.Slug == slug {
			return h.Why, true
		}
	}
	return "", false
}

// Line is how next and status name a lead hold on a story: the slug, its why and the command that lifts it.
func Line(h Hold) string {
	return "lead-hold: " + h.Slug + " (" + h.Why + "): no conductor starts it and no step-up runs; swarm.sh hold --release " +
		h.Slug + " lifts it"
}

// EpicLine is Line for a hold on an epic (NamesEpic).
func EpicLine(h Hold) string {
	return "lead-hold: " + h.Slug + " (" + h.Why + "): no plan of this epic starts; swarm.sh hold --release " + h.Slug + " lifts it"
}

// NamesEpic reports whether a lead hold on slug is an epic's: an epic on r's board has the slug, and no
// story there does. One that both have is the story's.
func NamesEpic(r frontmatter.Reader, slug string) bool {
	if _, err := r.Store.Stat(r.Board + "/stories/" + slug + ".md"); err == nil {
		return false
	}
	_, err := r.Store.Stat(r.Board + "/epics/" + slug + ".md")
	return err == nil
}

// leadWhy is the why in a lead outcome, lead (<why>), and whether outcome is one.
func leadWhy(outcome string) (string, bool) {
	if !strings.HasPrefix(outcome, leadOpen) || !strings.HasSuffix(outcome, leadClose) || len(outcome) < len(leadOpen)+len(leadClose) {
		return "", false
	}
	return outcome[len(leadOpen) : len(outcome)-len(leadClose)], true
}

// The conductor's hold, swarm.sh hold <slug> <why>: a hold line, outcome ok (<why>), for a ready story
// a conductor does not start this wave.
const (
	conductorOpen  = "ok ("
	conductorClose = ")"
	// statusKey is the front-matter field Hold reads, and readyStatus the value it needs.
	statusKey   = "status"
	readyStatus = "ready"
	// reopened is last_event's answer for a story whose PR reconcile saw closed unmerged.
	reopened = "reconcile\tok (reopened)"
	// whySpace is what bash's [[:space:]] matches in the C locale: a why of only these is none.
	whySpace = " \t\n\v\f\r"
)

// Conductor logs a conductor's hold. Reader reads the story's status, EventsLog is events.tsv's path,
// LastEvent is last_event <slug> over it (boardstate.LastEvent, which imports this package through
// graph, so the caller hands it in), and Append writes one hold line for a target with an outcome.
type Conductor struct {
	Reader    frontmatter.Reader
	EventsLog string
	LastEvent func(slug string) (string, error)
	Append    func(target, outcome string) error
}

// Hold is swarm.sh hold <slug> <why>: it checks the slug's shape, that slug is a ready story on the
// board, that its last event (LastEvent) is not reconcile's reopen, which a hold line after
// it would hide from unblock --startable, and that why is not blank. Then it appends the hold line and
// gives the line to print. A failed check or write gives an error saying why, and nothing is logged.
func (c Conductor) Hold(slug, why string) (string, error) {
	if !ValidSlug(slug) {
		return "", errors.New("hold: bad slug '" + slug + "': swarm.sh hold <slug> <why>")
	}
	item := c.Reader.Board + "/stories/" + slug + ".md"
	if info, err := c.Reader.Store.Stat(item); err != nil || !info.Mode().IsRegular() {
		return "", errors.New("hold: " + slug + " is not a ready story on the board")
	}
	status, _, err := c.Reader.GetFM(item, statusKey)
	if err != nil {
		return "", errors.New("hold: cannot read " + slug + "'s status (" + err.Error() + "); nothing was logged")
	}
	if strings.TrimSuffix(string(status), "\n") != readyStatus {
		return "", errors.New("hold: " + slug + " is not a ready story on the board")
	}
	last, err := c.LastEvent(slug)
	if err != nil {
		return "", errors.New("hold: cannot read " + c.EventsLog + " (" + err.Error() + "), so whether " + slug +
			"'s PR was closed unmerged is not known; nothing was logged")
	}
	if last == reopened {
		return "", errors.New("hold: " + slug + "'s PR was closed unmerged; it is the lead's: list it in your report")
	}
	if strings.Trim(why, whySpace) == "" {
		return "", errors.New("hold: say why: swarm.sh hold " + slug + " '<why>'")
	}
	if err := c.Append(slug, conductorOpen+why+conductorClose); err != nil {
		return "", errors.New("hold: could not write " + c.EventsLog + "; nothing was logged")
	}
	return "logged: hold " + slug + ": " + why, nil
}
