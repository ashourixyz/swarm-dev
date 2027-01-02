package work

// list.go is the list swarm.sh work prints: which items it has, what of cmd/swarm's reads each row takes,
// the order of the rows and their words.

import (
	"cmp"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/eventsoutcome"
	"github.com/redscaresu/swarm-dev/internal/hold"
	"github.com/redscaresu/swarm-dev/internal/stalls"
)

// The words of a row.
const (
	listStory      = "story "
	listEpic       = "epic "
	listNotKnown   = "not known"
	listNoEvent    = "no counted event was found"
	listUnreadSep  = "; "
	listHoldOpen   = "ok ("
	listHoldClose  = ")"
	listBuildStart = "story" // the events.tsv command of a build's start
)

// The columns of an events.tsv row that ListHolds reads.
const (
	listColCommand = 1
	listColTarget  = 2
)

// ListOwners is every owner a row can name.
var ListOwners = []OwnerRole{OwnerUser, OwnerLead, OwnerConductor, OwnerBuilder, OwnerReviewAgent, OwnerNotKnown}

// ListRow is one open story or epic.
type ListRow struct {
	Item   OwnerItem
	Owner  Owner
	Moved  Movement
	Unread []string // what else of it was not read, and why, beside Owner.Why and Moved.Unread
}

// ListItems is each story and epic on b that is not done, later, draft and split ones included.
func ListItems(b stalls.Board) []OwnerItem {
	var out []OwnerItem
	for _, s := range slices.Sorted(maps.Keys(b.Stories)) {
		if b.Stories[s].FM["status"] != ownerStatusDone {
			out = append(out, OwnerItem{Slug: s})
		}
	}
	for _, e := range slices.Sorted(maps.Keys(b.Epics)) {
		if b.Epics[e] != ownerStatusDone {
			out = append(out, OwnerItem{Epic: true, Slug: e})
		}
	}
	return out
}

// ListHasPR reports whether the story slug may have a PR by what the board and git say, before GitHub is
// asked: its prs: names one, it is in review or under review, its build started, or its branch holds a
// commit of its own (branched). Its owner is not known while its PR could not be read.
func ListHasPR(b stalls.Board, slug string, branched bool) bool {
	st := b.Stories[slug]
	return branched || st.FM["prs"] != "" || st.FM["status"] == "review" || st.Briefed || b.Started(slug)
}

// ListPR is what GitHub says of one story's PRs: the one its owner turns on, when they moved, and why they
// were not read, or a red check may be missing, which leaves the owner not known.
type ListPR struct {
	PR     OwnerPR
	Moved  Movement
	Unread string
}

// ListPRs is facts by story at now. Of a story's open PRs the owner turns on a red one, else a pending one,
// else any, and on a merged one only with none open. A head with no check yet is pending, since it is not
// green.
func ListPRs(facts []PRsFacts, now time.Time) map[string]ListPR {
	out := map[string]ListPR{}
	for _, f := range facts {
		m := MovedPR{Opened: f.Opened, Head: f.Committed, Review: f.Reviewed, Check: f.Checked, Merged: f.Merged}.Movement(now)
		pr := OwnerPR{URL: f.URL, Head: f.Head, Merged: f.State == PRsMerged, Queued: f.Queued, Red: len(f.Red) > 0,
			Pending: f.State == PRsOpen && (len(f.Pending) > 0 || f.Checks == 0)}
		why := ""
		if f.Err != nil {
			why = f.Err.Error()
			m.unread(why)
		}
		if f.MoreChecks {
			some := f.URL + ": only some of its checks, as it has more than one read gives"
			m.unread(some)
			if !pr.Red { // one of the rest may be, and then the owner is another
				why = cmp.Or(why, some)
			}
		}
		if f.MoreReviews {
			m.unread(f.URL + ": only some of its reviews, as it has more than one read gives")
		}
		for _, slug := range f.Slugs {
			l := out[slug]
			l.Moved, l.Unread = Last(l.Moved, m), cmp.Or(l.Unread, why)
			if f.State != PRsClosed && listRank(pr) > listRank(l.PR) {
				l.PR = pr
			}
			out[slug] = l
		}
	}
	return out
}

// listRank orders a story's PRs by how much they need someone: 0 for none.
func listRank(p OwnerPR) int {
	switch {
	case p.URL == "":
		return 0
	case p.Merged:
		return 1
	case p.Red:
		return 4
	case p.Pending:
		return 3
	}
	return 2
}

// ListHolds is the why of each story's newest hold line in events, events.tsv's bytes, and the lead's while
// the lead holds it. A conductor holds a story for one wave, so a build that started since ends its hold.
func ListHolds(events []byte) map[string]string {
	out := map[string]string{}
	for l := range strings.Lines(string(events)) {
		row := strings.Split(strings.TrimSuffix(l, "\n"), "\t")
		if len(row) != movedColumns {
			continue
		}
		slug, outcome := row[listColTarget], eventsoutcome.Outcome(row)
		switch row[listColCommand] {
		case hold.Command:
			if why, ok := strings.CutPrefix(outcome, listHoldOpen); ok {
				out[slug] = strings.TrimSuffix(why, listHoldClose)
			}
		case listBuildStart:
			if outcome == movedOK {
				delete(out, slug)
			}
		}
	}
	for _, h := range hold.Leads(events) {
		out[h.Slug] = h.Why
	}
	return out
}

// ListOwner is OwnerOf, but not known, with why, when why says a read the owner turns on failed.
func ListOwner(b stalls.Board, it OwnerItem, f OwnerFacts, why string) Owner {
	if why != "" {
		return Owner{Role: OwnerNotKnown, Why: why}
	}
	return OwnerOf(b, it, f)
}

// ListSort orders rows by their last movement, the longest quiet first. One whose last movement is not known
// comes before them all, since its time is zero.
func ListSort(rows []ListRow) {
	slices.SortStableFunc(rows, func(a, b ListRow) int { return a.Moved.At.Compare(b.Moved.At) })
}

// Line is the row, on one line: the item, its owner, what it waits on, when it last moved and by what event,
// and each read that failed. age is how long ago Moved.At was. With a read of its movements missing, it may
// have moved since, so the age is "or less".
func (r ListRow) Line(age string) string {
	l := listStory
	if r.Item.Epic {
		l = listEpic
	}
	l += r.Item.Slug + ": owner " + string(r.Owner.Role) + ", waits on " + r.Owner.Wait.words() + "; last moved "
	switch {
	case !r.Moved.At.IsZero():
		l += age + " ago"
		if len(r.Moved.Unread) > 0 {
			l += " or less"
		}
		l += " (" + r.Moved.At.UTC().Format(time.RFC3339) + ", " + r.Moved.Event + ")"
	case len(r.Moved.Unread) > 0:
		l += listNotKnown
	default:
		l += listNotKnown + ": " + listNoEvent
	}
	if why := r.unread(); len(why) > 0 {
		l += "; not read: " + strings.Join(why, listUnreadSep)
	}
	return strings.Join(strings.Fields(l), " ") // a tool's error can hold newlines
}

// unread is each reason the row gives, once.
func (r ListRow) unread() []string {
	var out []string
	for _, why := range slices.Concat([]string{r.Owner.Why}, r.Moved.Unread, r.Unread) {
		if why != "" && !slices.Contains(out, why) {
			out = append(out, why)
		}
	}
	return out
}

// words is the wait as a row says it.
func (w OwnerWait) words() string {
	switch {
	case w.Kind == "":
		return listNotKnown
	case w.Name == "":
		return string(w.Kind)
	}
	return string(w.Kind) + ": " + w.Name
}
