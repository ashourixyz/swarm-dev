package touchesrows

import "strings"

// touches_overlap's rule (bin/lib/build.sh): which of Rows' stories hold a start back, and the line
// story and story --strict say for each. Overlap is taken by the entry clash (text.go), so the check
// is OverlapCheck.

// The builder states OverlapCheck reads, as builder_state gives them.
const (
	overlapOpen    = "open"
	overlapUnknown = "unknown"
)

// The row statuses that hold a start back: review and held are open, ready is open only while its
// builder is.
const (
	overlapReview = "review"
	overlapHeld   = held
	overlapReady  = "ready"
)

// OverlapDeps is what OverlapCheck reads: Rows is touches_rows for the slug started; Builder is
// builder_state of a ready story (open, none or unknown); CostsMoney is whether money_walk of an open
// story gave a line, which it does too when the walk failed (graph_failed's money line).
type OverlapDeps struct {
	Rows       func() ([]Row, error)
	Builder    func(slug string) string
	CostsMoney func(slug string) bool
}

// OverlapStart is the start OverlapCheck checks: Slug, Strict (--strict) and Skip, the story Slug
// stacks on (clash_parent), which never holds it back ("" for none).
type OverlapStart struct {
	Slug, Skip string
	Strict     bool
}

// OverlapResult is touches_overlap's output: Warnings, each a stderr line, and Refusal, the die line
// (Slug, a colon, then why) with Strict, "" when the start may go on.
type OverlapResult struct {
	Warnings []string
	Refusal  string
}

// OverlapCheck is touches_overlap. For each row but s.Skip's, in Rows' order: a story in review or held
// is open; a ready one is as its builder is (Builder, asked of no other status); any other status is
// passed over. An open one says it touches the entries and to start after it merges, with
// " (costs money)" when CostsMoney says its merge waits on the user. An unknown builder says herdr
// cannot tell. Without s.Strict each is a warning; with it the first is the refusal and nothing after
// it is read. When Rows fails, it cannot tell: a warning, or with s.Strict the refusal.
func OverlapCheck(d OverlapDeps, s OverlapStart) OverlapResult {
	var out OverlapResult
	say := func(msg string) bool {
		if s.Strict {
			out.Refusal = s.Slug + ": " + msg
			return true
		}
		out.Warnings = append(out.Warnings, "warning: "+msg)
		return false
	}
	rows, err := d.Rows()
	if err != nil {
		say("cannot read the board's touches, so cannot tell whether another epic's open story overlaps " +
			s.Slug + "; retry " + s.Slug + " once they can be read")
		return out
	}
	for _, r := range rows {
		if s.Skip != "" && r.Slug == s.Skip {
			continue
		}
		msg := overlapLine(d, s.Slug, r)
		if msg != "" && say(msg) {
			return out
		}
	}
	return out
}

// overlapLine is touches_overlap's line for row r of the start of slug, or "" when r holds nothing back.
func overlapLine(d OverlapDeps, slug string, r Row) string {
	var state string
	switch r.Status {
	case overlapReview, overlapHeld:
		state = overlapOpen
	case overlapReady:
		state = d.Builder(r.Slug)
	default:
		return ""
	}
	entry := strings.Join(r.Entries, ", ")
	switch state {
	case overlapOpen:
		msg := r.Slug + " (epic " + r.Epic + ") is open and touches " + entry + "; start " + slug + " after it merges"
		if d.CostsMoney(r.Slug) {
			msg += " (costs money)"
		}
		return msg
	case overlapUnknown:
		return "cannot tell whether the builder of " + r.Slug + " (epic " + r.Epic + "), which touches " + entry +
			", is open (herdr cannot list its agents); retry " + slug
	}
	return ""
}
