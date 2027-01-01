package next

// waitsince.go is swarm.sh waits --since's rules: the time it is given, and what events.tsv says merged, was held
// or was escalated from then on. What came to wait since is waits' own rows, which the command picks by their
// times; WaitSinceNote ends each of the three parts alike.

import (
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/eventsoutcome"
	"github.com/redscaresu/swarm-dev/internal/hold"
)

// WaitSinceMinute is how a local minute is given and printed.
const WaitSinceMinute = "2006-01-02T15:04"

// The events.tsv commands and outcome read here, beside holds.go's.
const (
	waitsinceReconcile = "reconcile"
	waitsinceFinished  = "ok (finished by its PR)" // how a merge the user made shows
	waitsinceEscalate  = "escalate"                // a step up to the next model
	waitsinceEscalated = "escalated"               // leadblock.Escalate's line
	waitsinceURL       = "https://"
)

// WaitSinceTime is the time text names at now: a duration back from it (8h, 90m), or a day or a minute in now's
// zone. It is false for any other text, and for a time after now.
func WaitSinceTime(text string, now time.Time) (time.Time, bool) {
	if back, err := time.ParseDuration(text); err == nil {
		return now.Add(-back), back > 0
	}
	for _, layout := range []string{time.DateOnly, WaitSinceMinute} {
		if at, err := time.ParseInLocation(layout, text, now.Location()); err == nil {
			return at, !at.After(now)
		}
	}
	return time.Time{}, false
}

// WaitSinceNote is the line that ends a part, which found says has rows: none since the time when it has not, and
// "" when it has. With a gap (WaitSinceGap) it says instead that the log cannot tell.
func WaitSinceNote(found bool, gap string, since time.Time) string {
	switch {
	case gap != "" && found:
		return "  there may be more: " + gap
	case gap != "":
		return "  not known: " + gap
	case found:
		return ""
	}
	return "  none since " + since.Format(WaitSinceMinute)
}

// WaitSinceGap is why events.tsv, read as events with readErr, cannot say all that happened since, "" when it can.
func WaitSinceGap(events []byte, readErr error, since time.Time) string {
	if readErr != nil {
		return "the log cannot be read: " + readErr.Error()
	}
	for _, row := range FrontEventRows(events) {
		if at := waitageRowTime(row); at.After(since) {
			return "the log starts at " + at.In(since.Location()).Format(WaitSinceMinute) + ", after the time asked for"
		} else if !at.IsZero() {
			return ""
		}
	}
	return "the log holds no line with a time"
}

// waitsinceLog is what a read of events.tsv, in order, has found.
type waitsinceLog struct {
	reviewed map[string]string // each item's PRs, from its newest ok review line
	landed   map[string]bool   // an ok merge line with no reconcile line after it yet
	merged   []string          // the items merged since, once each
	prs      map[string]string // the PRs each of merged had when it merged
	held     []string          // the stories whose lead hold was set or released since, once each
	steps    []string          // the step ups and the stories handed to the lead since, as rows
	pacing   int               // the conductors' holds since
}

// WaitSinceEvents is the rows events.tsv gives from since on: what merged, one an item, with its PR where a
// review line names it; the lead holds, step ups and stories handed to the lead; and the conductors' holds,
// which are their pacing, as one count, "" for none.
func WaitSinceEvents(events []byte, since time.Time) (merged, held []string, pacing string) {
	l := waitsinceLog{reviewed: map[string]string{}, landed: map[string]bool{}, prs: map[string]string{}}
	for _, row := range FrontEventRows(events) {
		l.read(row, !waitageRowTime(row).Before(since))
	}
	for _, item := range l.merged {
		merged = append(merged, strings.TrimRight("  "+item+" "+l.prs[item], " "))
	}
	for _, slug := range l.held {
		if why, on := hold.Why(events, slug); on {
			held = append(held, "  lead hold: "+slug+" ("+why+")")
		} else {
			held = append(held, "  lead hold released: "+slug)
		}
	}
	if l.pacing > 0 {
		pacing = "  holds by conductors to pace their builds: " + strconv.Itoa(l.pacing) + " (they lift no lead hold)"
	}
	return merged, append(held, l.steps...), pacing
}

// read takes in one row; in says it is no older than the time asked for.
func (l *waitsinceLog) read(row []string, in bool) {
	item, out := holdCol(row, holdColTarget), eventsoutcome.Outcome(row)
	ok := strings.HasPrefix(out, holdEvOK)
	switch cmd := holdCol(row, holdColCommand); {
	case cmd == holdEvReview && ok:
		l.reviewed[item] = waitsincePRs(out)
	case cmd == holdEvMerge && out == holdEvOK:
		l.landed[item] = true
		l.merge(item, in)
	case cmd == waitsinceReconcile && out == waitsinceFinished:
		// After an ok merge line this is that merge, which may have been before the time.
		l.merge(item, in && !l.landed[item])
		delete(l.landed, item)
	case !in:
	case cmd == hold.Command && ok:
		l.pacing++
	case cmd == hold.Command && (out == hold.Released || len(hold.Leads([]byte(strings.Join(row, "\t")))) > 0):
		if !slices.Contains(l.held, item) {
			l.held = append(l.held, item)
		}
	case cmd == waitsinceEscalate && ok:
		l.steps = append(l.steps, "  stepped up to a stronger model: "+item+strings.TrimPrefix(out, holdEvOK))
	case cmd == waitsinceEscalated && ok:
		l.steps = append(l.steps, "  handed to the lead, to reset or drop: "+item+strings.TrimPrefix(out, holdEvOK))
	}
}

// merge lists item as merged when in says so.
func (l *waitsinceLog) merge(item string, in bool) {
	if !in {
		return
	}
	if !slices.Contains(l.merged, item) {
		l.merged = append(l.merged, item)
	}
	l.prs[item] = l.reviewed[item]
}

// waitsincePRs is the PR URLs in a review line's outcome, a space between two.
func waitsincePRs(out string) string {
	return strings.Join(slices.DeleteFunc(strings.FieldsFunc(out, waitageURLSep), func(w string) bool {
		return !strings.HasPrefix(w, waitsinceURL)
	}), " ")
}
