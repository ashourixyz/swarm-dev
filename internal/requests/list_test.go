package requests

import (
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/leadfile"
)

// listTestDay is noon of day n of a month.
func listTestDay(n int) time.Time { return time.Date(2026, 12, n, 12, 0, 0, 0, time.UTC) }

// If a request were left out, an ended one came before an open one, a part were in another order than the
// longest ago first, an item's movement were not taken, or a request's own line were changed, this goes red.
func TestList(t *testing.T) {
	at := listTestDay
	all := []Request{
		{ID: 1, Owner: OwnerLead, Line: "dropped", Opened: at(1), Ended: at(9), End: Dropped},
		{ID: 2, Owner: OwnerLead, Line: "done", Opened: at(2), Points: PR, PointsTo: "https://github.com/o/r/pull/7", Pointed: at(3), Ended: at(8), End: Done},
		{ID: 3, Owner: OwnerLead, Line: "two  spaces: kept", Opened: at(7)},
		{ID: 4, Owner: OwnerLead, Line: "a standing one", Standing: true, Opened: at(6)},
		{ID: 5, Owner: OwnerLead, Line: "a story's", Opened: at(1), Points: Story, PointsTo: "x", Pointed: at(1)},
		{ID: 6, Owner: OwnerLead, Line: "an epic's", Opened: at(5), Points: Epic, PointsTo: "x", Pointed: at(5)},
		{ID: 7, Owner: OwnerLead, Line: "a finished story's", Opened: at(4), Points: Story, PointsTo: "gone", Pointed: at(4)},
		{ID: 8, Owner: OwnerLead, Line: "a PR's", Opened: at(3), Points: PR, PointsTo: "https://github.com/o/r/pull/8", Pointed: at(3)},
	}
	moved := map[ListItem]ListMoved{{Story, "x"}: {At: at(10), Said: "day 10, commit"}, {Epic, "x"}: {Said: "not known: git\nbroke"}}
	age := func(at time.Time) string { return at.Format("2") + " days in" }
	want := `request 6: owner lead, points to epic x; recorded 5 days in (2026-12-05T12:00:00Z), last moved not known: git broke: an epic's
request 8: owner lead, points to pr https://github.com/o/r/pull/8; recorded 3 days in (2026-12-03T12:00:00Z), last touched then: a PR's
request 7: owner lead, points to story gone; recorded 4 days in (2026-12-04T12:00:00Z), last touched then, as story gone is not open on the board: a finished story's
request 4: owner lead, standing, points to nothing; recorded 6 days in (2026-12-06T12:00:00Z), last touched then: a standing one
request 3: owner lead, points to nothing; recorded 7 days in (2026-12-07T12:00:00Z), last touched then: two  spaces: kept
request 5: owner lead, points to story x; recorded 1 days in (2026-12-01T12:00:00Z), last moved 10 days in (day 10, commit): a story's
request 2: owner lead, points to pr https://github.com/o/r/pull/7; recorded 2 days in (2026-12-02T12:00:00Z), done 8 days in (2026-12-08T12:00:00Z): done
request 1: owner lead, points to nothing; recorded 1 days in (2026-12-01T12:00:00Z), dropped 9 days in (2026-12-09T12:00:00Z): dropped`
	if got := strings.Join(List(all, moved, age), "\n"); got != want {
		t.Errorf("List gives\n%s\nwant\n%s", got, want)
	}
	if all[0].ID != 1 {
		t.Error("List changed the order of what it was given")
	}
}

// If the list went back another time than 30 days, left out who led before the last lead, or gave no date
// from which that is known, this goes red.
func TestListLed(t *testing.T) {
	now := listTestDay(31)
	row := func(session string, at time.Time) leadfile.Row {
		return leadfile.Row{Kind: leadfile.KindClaim, Session: session, Start: leadfile.NoStart, At: at}
	}
	rows := []leadfile.Row{row("old", now.AddDate(0, 0, -50)), row("a", now.AddDate(0, 0, -40)), row("b", listTestDay(20))}
	want := `session a: from 2026-12-01T12:00:00Z to 2026-12-20T12:00:00Z
session b: since 2026-12-20T12:00:00Z
who led before 2026-11-11T12:00:00Z is not known: the lead file starts then`
	if got := strings.Join(ListLed(rows, now), "\n"); got != want {
		t.Errorf("ListLed gives\n%s\nwant\n%s", got, want)
	}
	if got := strings.Join(ListLed(nil, now), "\n"); got != "not known: no lead is recorded on this machine" {
		t.Errorf("ListLed of no rows gives %q", got)
	}
}
