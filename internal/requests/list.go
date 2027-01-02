package requests

// list.go is the words of the requests' part of swarm.sh work: a row for each request, and who led when.

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/leadfile"
)

// ListLedDays is how many days back the list of who led goes.
const ListLedDays = 30

// ListItem is what a request can point to on the board: a Story or an Epic, by its slug.
type ListItem struct {
	Kind Kind
	Slug string
}

// ListMoved is when an item last moved.
type ListMoved struct {
	At   time.Time // zero when it is not known
	Said string    // the time and the event, and what was not read, or why it is not known
}

// List is a row for each request in all: the open ones, then the ended ones, each part the longest ago first.
// An open one counts from the last movement of the story or epic it points to, which moved holds for each open
// one on the board, and else from when it was recorded. One whose movement is not known comes before them all.
// age is how long ago a time was, such as "3 h ago".
func List(all []Request, moved map[ListItem]ListMoved, age func(time.Time) string) []string {
	last := func(q Request) time.Time {
		if q.End != "" {
			return q.Ended
		}
		if m, ok := moved[ListItem{q.Points, q.PointsTo}]; ok {
			return m.At
		}
		return q.Opened
	}
	all = slices.Clone(all)
	slices.SortStableFunc(all, func(a, b Request) int {
		if (a.End == "") != (b.End == "") {
			if a.End == "" {
				return -1
			}
			return 1
		}
		return last(a).Compare(last(b))
	})
	var rows []string
	for _, q := range all {
		rows = append(rows, listRow(q, moved, age))
	}
	return rows
}

// listRow is one request's row. The request's own line comes last, as it was recorded.
func listRow(q Request, moved map[ListItem]ListMoved, age func(time.Time) string) string {
	row := "request " + strconv.FormatInt(q.ID, 10) + ": owner " + q.Owner
	if q.Standing {
		row += ", standing"
	}
	to := "nothing"
	if q.Points != "" {
		to = string(q.Points) + " " + q.PointsTo
	}
	row += ", points to " + to + "; recorded " + age(q.Opened) + " (" + listTime(q.Opened) + "), "
	m, open := moved[ListItem{q.Points, q.PointsTo}]
	switch {
	case q.End != "":
		row += string(q.End) + " " + age(q.Ended) + " (" + listTime(q.Ended) + ")"
	case open && m.At.IsZero():
		row += "last moved " + m.Said
	case open:
		row += "last moved " + age(m.At) + " (" + m.Said + ")"
	case q.Points == Story || q.Points == Epic:
		row += "last touched then, as " + to + " is not open on the board"
	default:
		row += "last touched then"
	}
	return strings.Join(strings.Fields(row), " ") + ": " + q.Line // a tool's error in Said can hold newlines
}

// ListLed is a row for each time a session led in the ListLedDays before now, by rows, the lead file's, then
// one that says since when that is known. It is one row that says so when rows is empty.
func ListLed(rows []leadfile.Row, now time.Time) []string {
	if len(rows) == 0 {
		return []string{"not known: no lead is recorded on this machine"}
	}
	var out []string
	for _, l := range leadfile.Led(rows, now.Add(-ListLedDays*24*time.Hour)) {
		if l.To.IsZero() {
			out = append(out, fmt.Sprintf("session %s: since %s", l.Session, listTime(l.From)))
		} else {
			out = append(out, fmt.Sprintf("session %s: from %s to %s", l.Session, listTime(l.From), listTime(l.To)))
		}
	}
	return append(out, "who led before "+listTime(rows[0].At)+" is not known: the lead file starts then")
}

// listTime is at in UTC, to the second.
func listTime(at time.Time) string { return at.UTC().Format(time.RFC3339) }
