// Package notify decides which of the things that wait on the user to show as a desktop notification,
// makes at most one post for them, and records what it sent in .swarm/notified.tsv, so each wait
// notifies once. The list, the post, the interval and the quiet hours come from the caller: this package
// reads no board, starts nothing and prints nothing.
//
//   - item.go is one waiting item: its class and its key.
//   - record.go is notified.tsv, and the one helper every write of it goes through.
//   - send.go is Send, the one function a sender calls.
package notify

import (
	"strings"
	"time"
	"unicode"

	"github.com/redscaresu/swarm-dev/internal/next"
)

// The kinds that are not next's: what the user is asked outside the board's own rows.
const (
	Question next.WaitKind = "question" // an agent stopped on a question only the user can answer
	Login    next.WaitKind = "login"    // an expired login, which stopped an agent or a build's start
	BoardPR  next.WaitKind = "board PR" // an open board PR of no stage or HLD
)

// The kinds of a lead that no longer drives the board. internal/outsidecheck finds them.
const (
	LeadGone  next.WaitKind = "lead gone"  // the lead's session has ended
	LeadQuiet next.WaitKind = "lead quiet" // the lead runs, with no wait --lead and no sign of work
)

// Item is one thing that waits on the user. One PR is one Item, so a story with two PRs to merge gives two.
//
//   - Slug is what waits: a story, epic or HLD, a stage's version, the agent for a question or a login, the
//     login that stopped a build's start, or the lead's session.
//   - Link is the PR's URL, its branch when nothing names its URL, the board file, the pane for a question or an
//     agent's login, what renews a login that stopped a start, or the lead's pid.
//   - Since is when it began to wait. Only a question's, a login's and a lead's are part of the key. An agent's
//     login has none.
//   - Decision and HoldsUp are next.WaitItem's.
//   - Head is the head a PR's review or its hold names in the board's own records, "" when none does. A refused
//     merge's is no part of the key.
//   - Unchecked says the check of a PR could not run. Only Deps.Check sets it.
type Item struct {
	Kind      next.WaitKind
	Slug      string
	Link      string
	Since     time.Time
	Decision  bool
	HoldsUp   []string
	Head      string
	Unchecked bool
}

// class is when an item is sent.
type class int

const (
	grouped class = iota // with the others, at most once an interval
	urgent               // at once, as it stops a build, a merge or a start
	never                // not at all, as the user has nothing to do
)

// classes is each kind's class. A grouped one that is a decision something waits on is urgent (class).
// A kind missing here is grouped, so a new one still reaches the user.
var classes = map[next.WaitKind]class{
	Question: urgent,
	Login:    urgent,
	BoardPR:  urgent,

	LeadGone:  urgent,
	LeadQuiet: urgent,

	next.WaitMerge:    urgent,
	next.WaitRefused:  urgent,
	next.WaitStagePR:  urgent,
	next.WaitPlanPR:   urgent,
	next.WaitFinishPR: urgent,

	next.WaitReady:        grouped,
	next.WaitLaterStory:   grouped,
	next.WaitKept:         grouped,
	next.WaitLaterEpic:    grouped,
	next.WaitDraftEpic:    grouped,
	next.WaitDraftHLD:     grouped,
	next.WaitUnplannedHLD: grouped,

	next.WaitBlocked:     never,
	next.WaitStagedEpic:  never,
	next.WaitMergeUnread: never,
}

// class gives when it is sent. A draft epic that is no decision is the lead's to set active.
func (it Item) class() class {
	c := classes[it.Kind]
	switch {
	case it.Kind == next.WaitDraftEpic && !it.Decision:
		return never
	case c == grouped && it.Decision && len(it.HoldsUp) > 0:
		return urgent
	}
	return c
}

// ofLead reports whether it is about the lead itself.
func (it Item) ofLead() bool { return it.Kind == LeadGone || it.Kind == LeadQuiet }

// ForUser reports whether it is something the user can act on, and not about the lead. Merge rows that
// could not be read count, as they may hide a PR.
func (it Item) ForUser() bool {
	return it.Kind == next.WaitMergeUnread || (it.class() != never && !it.ofLead())
}

// keySep parts a key's fields, and a row's.
const keySep = "\t"

// key is what makes it one wait: its kind, slug and link, then a PR's head or when a question, a login's
// refusal or a lead's stop began. It never holds a row's text, which changes each minute.
// A refused merge has no head in it, as a new head leaves it waiting on the same yes.
func (it Item) key() string {
	mark := it.Head
	if it.Kind == next.WaitRefused {
		mark = ""
	}
	if (it.Kind == Question || it.Kind == Login || it.ofLead()) && !it.Since.IsZero() {
		mark = it.Since.UTC().Format(time.RFC3339Nano)
	}
	return strings.Join([]string{clean(string(it.Kind)), clean(it.Slug), clean(it.Link), clean(mark)}, keySep)
}

// clean is s without its control characters, so no value breaks a row or reaches the screen as one.
func clean(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, s)
}
