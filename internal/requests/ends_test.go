package requests

import (
	"strings"
	"testing"
	"time"
)

// endsTestAt is when each request of these tests was pointed: late in a second, as events.tsv has none of it.
var endsTestAt = time.Date(2027, 1, 2, 3, 4, 5, 999_000_000, time.UTC)

// endsTestEvents is an events.tsv with a line for each of lines, "<seconds from endsTestAt> <command> <target>
// <outcome>", the last with the tail that every line has.
func endsTestEvents(t *testing.T, lines ...string) []byte {
	t.Helper()
	var log strings.Builder
	for _, l := range lines {
		f := strings.SplitN(l, " ", 4)
		after, err := time.ParseDuration(f[0] + "s")
		if err != nil || len(f) != 4 {
			t.Fatalf("the line %q: %v", l, err)
		}
		log.WriteString(endsTestAt.Add(after).Format("2006-01-02T15:04:05Z") + "\t" + f[1] + "\t" + f[2] + "\t-\t" + f[3] + " ~~ version=1.0.0\n")
	}
	return []byte(log.String())
}

// If a story passed for finished on its missing file alone, on a line from before it was pointed, on another
// item's or on one that says no finish, or if a line of the pointing's own second were left out, this goes
// red. So it does if an epic needed a line of its own.
func TestEndsHasItem(t *testing.T) {
	for _, tc := range []struct {
		name    string
		points  Kind
		onBoard bool
		events  []string
		want    bool
	}{
		{name: "a story with no line", points: Story},
		{name: "a finished story", points: Story, events: []string{"9 finish x ok"}, want: true},
		{name: "a story its PR finished", points: Story, events: []string{"9 reconcile x ok (finished by its PR)"}, want: true},
		{name: "a story marked done", points: Story, events: []string{"9 reconcile x ok (finished)"}, want: true},
		{name: "a finished story still on the board", points: Story, onBoard: true, events: []string{"9 finish x ok"}},
		{name: "a finish in the same second", points: Story, events: []string{"0 finish x ok"}, want: true},
		{name: "a finish a second before", points: Story, events: []string{"-1 finish x ok", "-1 reconcile x ok (finished)"}},
		{name: "another story's finish", points: Story, events: []string{"9 finish xy ok", "9 finish y ok"}},
		{name: "a finish that failed", points: Story, events: []string{"9 finish x finish: gh failed", "9 finish x interrupted"}},
		{name: "a reopened story", points: Story, events: []string{"9 reconcile x ok (reopened)"}},
		{name: "another command's ok", points: Story, events: []string{"9 story x ok", "9 merge x ok (finished)"}},
		{name: "a dropped story", points: Story, events: []string{"9 drop x ok (too big)"}},
		{name: "a slug that finished, came back and was dropped", points: Story, events: []string{"1 finish x ok", "9 drop x ok (too big)"}},
		{name: "a finish after a drop that did not land", points: Story, events: []string{"1 drop x ok (too big)", "9 finish x ok"}, want: true},
		{name: "an epic with no line", points: Epic, want: true},
		{name: "a finished epic", points: Epic, events: []string{"9 finish x ok"}, want: true},
		{name: "an epic on the board", points: Epic, onBoard: true},
		{name: "a dropped epic", points: Epic, events: []string{"9 drop x ok (too big)"}},
		{name: "an epic whose drop failed", points: Epic, events: []string{"9 drop x drop: no story x"}, want: true},
		{name: "an epic and a drop from before", points: Epic, events: []string{"-1 drop x ok (too big)"}, want: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := Ends{Events: append([]byte("short\tline\nno time\tdrop\tx\t-\tok (a)\n"), endsTestEvents(t, tc.events...)...),
				OffBoard: func(kind Kind, slug string) bool {
					if kind != tc.points || slug != "x" {
						t.Errorf("the board was asked for the %s %q, want the %s x", kind, slug, tc.points)
					}
					return !tc.onBoard
				}}
			if got := e.Has(Request{Points: tc.points, PointsTo: "x", Pointed: endsTestAt}); got != tc.want {
				t.Errorf("Has gives %v, want %v", got, tc.want)
			}
		})
	}
}

// If a PR that has not merged passed for an end, or a request that has ended, a standing one or one that points
// to nothing could end, this goes red.
func TestEndsHasPR(t *testing.T) {
	merged := Request{Points: PR, PointsTo: "merged", Pointed: endsTestAt}
	ended, standing := merged, merged
	ended.End, standing.Standing = Dropped, true
	e := Ends{OffBoard: func(Kind, string) bool { return true }, Merged: func(url string) bool { return url == "merged" }}
	for name, tc := range map[string]struct {
		q    Request
		want bool
	}{
		"a merged PR":           {merged, true},
		"another PR":            {Request{Points: PR, PointsTo: "open", Pointed: endsTestAt}, false},
		"an ended request":      {ended, false},
		"a standing request":    {standing, false},
		"one that points to no": {Request{}, false},
	} {
		if got := e.Has(tc.q); got != tc.want {
			t.Errorf("%s: Has gives %v, want %v", name, got, tc.want)
		}
	}
}
