// Package hold is the lead's hold on a story. swarm.sh hold --lead <slug> <why> keeps the story out of
// every conductor's start, and out of a step-up, until swarm.sh hold --release <slug> lifts it. Both
// are hold lines in events.tsv, as a conductor's own hold line is. Their outcomes tell them apart: a
// conductor logs ok (<why>), the lead logs lead (<why>) and released. The story's last lead or released
// line says whether it is held, so a conductor's hold line, logged after the lead's, never lifts it.
// Each function takes the bytes the caller read; none reads a file.
package hold

import (
	"regexp"
	"sort"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/eventsoutcome"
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

// Hold is one story under a lead hold, and the why the lead gave.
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

// Line is how next and status name a lead hold: the slug, its why and the command that lifts it.
func Line(h Hold) string {
	return "lead-hold: " + h.Slug + " (" + h.Why + "): no conductor starts it and no step-up runs; swarm.sh hold --release " +
		h.Slug + " lifts it"
}

// leadWhy is the why in a lead outcome, lead (<why>), and whether outcome is one.
func leadWhy(outcome string) (string, bool) {
	if !strings.HasPrefix(outcome, leadOpen) || !strings.HasSuffix(outcome, leadClose) || len(outcome) < len(leadOpen)+len(leadClose) {
		return "", false
	}
	return outcome[len(leadOpen) : len(outcome)-len(leadClose)], true
}
