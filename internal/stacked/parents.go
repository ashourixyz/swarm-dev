// Package stacked holds the rules for stacked builds: a story that starts on the branches of the
// stories it depends on, in place of waiting for their merge.
//
// Parents is stacked_parents (bin/lib/merge.sh) in Go: the parents the child's current build
// stacked on, read from events.tsv's rows. It reads nothing and writes nothing: the caller passes
// the rows.
package stacked

import (
	"strings"

	"github.com/redscaresu/swarm-dev/internal/eventsoutcome"
)

// ParentsMode says which of a build's parents Parents gives.
type ParentsMode string

const (
	// ParentsNone gives every parent: those merged in, then those left out. A handover's Merge
	// after names them all.
	ParentsNone ParentsMode = ""
	// ParentsOn gives those merged in, whose branches the child holds.
	ParentsOn ParentsMode = "on"
	// ParentsLeft gives those left out, whose code reaches the child only through the base.
	ParentsLeft ParentsMode = "left"
)

// The events.tsv columns Parents reads, and the words in them.
const (
	parentsEventCol  = 1
	parentsTargetCol = 2

	parentsStackedEvent = "stacked"
	parentsStoryEvent   = "story"

	// parentsOnPrefix starts the outcome of the stacked event stack_start writes:
	// `ok (on <merged>)`, with `; left <p>: conflicts with <q> in <files>` before the `)` for each
	// parent it left out.
	parentsOnPrefix = "ok (on "
	// parentsLeftSep starts each left-out parent in that outcome.
	parentsLeftSep = "; left "
	// parentsLeftEnd ends a left-out parent's name in it.
	parentsLeftEnd = ":"
	// parentsOKPrefix starts the outcome of a story row that succeeded.
	parentsOKPrefix = "ok"
)

// parentsEndEvents are the events that end a build: a close or a reset, with or without a `:` suffix.
var parentsEndEvents = []string{"close", "reset"}

// parentsField is column col of row, "" for a row too short to have it, as awk reads a field.
func parentsField(row []string, col int) string {
	if col < len(row) {
		return row[col]
	}
	return ""
}

// parentsEndsBuild reports whether event is a close or a reset: the word alone, or followed by `:`.
func parentsEndsBuild(event string) bool {
	for _, end := range parentsEndEvents {
		if event == end || strings.HasPrefix(event, end+":") {
			return true
		}
	}
	return false
}

// parentsOf reads one stacked event's outcome, which starts parentsOnPrefix: the parents merged in
// and the parents left out, each a space-separated list. The outcome's last character is cut as
// the `)` it should be, whatever it is, as the bash cuts it.
func parentsOf(outcome string) (merged, left string) {
	end := max(len(parentsOnPrefix), len(outcome)-1)
	parts := strings.Split(outcome[len(parentsOnPrefix):end], parentsLeftSep)
	names := make([]string, 0, len(parts)-1)
	for _, part := range parts[1:] {
		name, _, _ := strings.Cut(part, parentsLeftEnd)
		names = append(names, name)
	}
	return parts[0], strings.Join(names, " ")
}

// Parents is the parents the child's current build stacked on, space-separated, or "" for none.
//
// It takes the child's `stacked` event whose outcome starts `ok (on `, read without its key=value
// tail. The event counts once an ok `story` row of the child follows it, which main logs when the
// build is done, or while no story row follows yet, a build still starting. A story row that
// failed, a close or a reset (with or without a `:` suffix) drops it: that was a failed or
// abandoned start. A later ok story row with no stacked event before it, a build from the base,
// has no parents. Rows of other children are skipped.
func Parents(rows [][]string, child string, mode ParentsMode) string {
	var current, pending string
	waiting := false // a stacked event waits for its story row, even one that names no parent
	for _, row := range rows {
		if parentsField(row, parentsTargetCol) != child {
			continue
		}
		event, outcome := parentsField(row, parentsEventCol), eventsoutcome.Outcome(row)
		switch {
		case event == parentsStackedEvent && strings.HasPrefix(outcome, parentsOnPrefix):
			merged, left := parentsOf(outcome)
			waiting = true
			switch mode {
			case ParentsOn:
				pending = merged
			case ParentsLeft:
				pending = left
			default:
				pending = merged
				if left != "" {
					pending += " " + left
				}
			}
		case event == parentsStoryEvent && strings.HasPrefix(outcome, parentsOKPrefix):
			current, pending, waiting = pending, "", false
		case event == parentsStoryEvent || parentsEndsBuild(event):
			pending, waiting = "", false
		}
	}
	if waiting {
		return pending
	}
	return current
}
