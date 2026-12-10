package upgraderound

import (
	"reflect"
	"testing"
)

// If Rows stopped cutting names as bash's agent_name does (lower case, a dash for each byte outside
// [a-z0-9_-], 32 bytes at most), gave a story with no epic none in place of backlog, or let a tab
// split a row, a row goes red.
func TestRowsNameEachStorysAgents(t *testing.T) {
	long := "a-story-slug-that-runs-past-thirty-two-bytes"
	got := Rows([]Story{
		{Slug: "b1", Epic: "e"},
		{Slug: "x1"},
		{Slug: "Odd.Slug", Epic: "e\tf"},
		{Slug: long, Epic: "e"},
	})
	want := []Row{
		{Slug: "b1", Builder: "b1", Review: "review-b1", Epic: "e"},
		{Slug: "x1", Builder: "x1", Review: "review-x1", Epic: BacklogEpic},
		{Slug: "Odd.Slug", Builder: "odd-slug", Review: "review-odd-slug", Epic: "e f"},
		{Slug: long, Builder: long[:32], Review: ("review-" + long)[:32], Epic: "e"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Rows:\n got %q\nwant %q", got, want)
	}
}

// If the bound gave up before UnansweredRounds rounds, never gave up, or gave up on a round of no
// length, a row goes red; so does a reason that does not name the rounds and the seconds.
func TestUnansweredGivesUpAfterTheBound(t *testing.T) {
	const round = 60000
	for _, c := range []struct {
		name           string
		first, now, ms int64
		over           bool
		why            string
	}{
		{"a round short of the bound", 0, (UnansweredRounds - 1) * round, round, false, ""},
		{"a millisecond short", 0, UnansweredRounds*round - 1, round, false, ""},
		{"at the bound", 0, UnansweredRounds * round, round, true, "its state read gave no answer for 5 rounds (300s)"},
		{"past it", 1000, 1000 + 7*round, round, true, "its state read gave no answer for 5 rounds (420s)"},
		{"a round of no length", 0, 1 << 40, 0, false, ""},
	} {
		over, why := Unanswered(c.first, c.now, c.ms)
		if over != c.over || why != c.why {
			t.Errorf("%s: got %v %q, want %v %q", c.name, over, why, c.over, c.why)
		}
	}
}
