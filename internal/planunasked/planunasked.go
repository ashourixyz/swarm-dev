// Package planunasked is bin/lib/board.sh's plan_unasked, which the binary's plan-unasked entry runs:
// the lead records, before it starts the /plan-epic next offered unasked, that the later epic has had
// its plan (unasked_plan: <date>, in board state), so next offers it no more and the gate says what to
// do with it; with --declined, that the user declined it (unasked_plan: declined <date>).
package planunasked

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/frontmatter"
)

const (
	// Usage is the command's form, which each refusal of its arguments names.
	Usage       = "swarm.sh plan-unasked [--declined] <epic>"
	flagDecline = "--declined"
	keyStatus   = "status"
	keyUnasked  = "unasked_plan"
	statusLater = "later"
	epicsDir    = "/epics/"
	itemSuffix  = ".md"
	declined    = "declined "
	plannedNote = "planned unasked "
)

// slugRE is plan_unasked's check of <epic>.
var slugRE = regexp.MustCompile(`^[a-z0-9-]+$`)

// PlanUnasked is plan_unasked over args, today the day as `date +%F` gives it. --declined counts in
// any place; a second epic is refused. Then it refuses a bad slug or no epic file, and an epic whose
// status (as fm reads it, board state first) is not later. It sets unasked_plan: to
// `[declined ]<today>` through w.Set, and gives the line that says so. Each error is bash's die text,
// without "swarm: ".
func PlanUnasked(w frontmatter.Writer, args []string, today string) (string, error) {
	v, e := "", ""
	for _, a := range args {
		if a == flagDecline {
			v = declined
			continue
		}
		if e != "" {
			return "", fmt.Errorf("plan-unasked: one epic only: %s", Usage)
		}
		e = a
	}
	r := w.Reader
	f := r.Board + epicsDir + e + itemSuffix
	if !slugRE.MatchString(e) || !r.Store.IsFile(f) {
		return "", fmt.Errorf("plan-unasked: no epic %s: %s", f, Usage)
	}
	status, _, err := r.FM(f, keyStatus)
	if err != nil {
		return "", err
	}
	if strings.TrimRight(string(status), "\n") != statusLater {
		return "", fmt.Errorf("plan-unasked: %s is not a later epic", e)
	}
	if err := w.Set(f, []frontmatter.Pair{{Key: keyUnasked, Value: v + today}}); err != nil {
		return "", err
	}
	note := v
	if note == "" {
		note = plannedNote
	}
	return fmt.Sprintf("plan-unasked: %s, %son %s", e, note, today), nil
}
