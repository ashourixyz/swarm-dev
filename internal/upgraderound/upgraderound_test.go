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

// If the bound gave up before UnansweredRounds reads or rounds, never gave up, or gave up on a round of
// no length, a row goes red; so does a reason that does not name the reads and the seconds.
func TestUnansweredGivesUpAfterTheBound(t *testing.T) {
	const round = 60000
	for _, c := range []struct {
		name           string
		first, now, ms int64
		reads          int
		over           bool
		why            string
	}{
		{"a round short of the bound", 0, (UnansweredRounds - 1) * round, round, 9, false, ""},
		{"a millisecond short", 0, UnansweredRounds*round - 1, round, 9, false, ""},
		{"a read short, however long", 0, 100 * round, round, UnansweredRounds - 1, false, ""},
		{"at the bound", 0, UnansweredRounds * round, round, UnansweredRounds, true, "its state read gave no answer 5 times in a row, over 300s"},
		{"past it", 1000, 1000 + 7*round, round, 7, true, "its state read gave no answer 7 times in a row, over 420s"},
		{"a round of no length", 0, 1 << 40, 0, 99, false, ""},
	} {
		over, why := Unanswered(c.first, c.now, c.ms, c.reads)
		if over != c.over || why != c.why {
			t.Errorf("%s: got %v %q, want %v %q", c.name, over, why, c.over, c.why)
		}
	}
}

// If Gone stopped skipping a builder, review agent or conductor whose story or epic has left the board,
// skipped one whose story is on it, matched a name by prefix instead of exactly, or skipped an agent
// with no story (a planner, the backlog's conductor), a row goes red.
func TestBoardGone(t *testing.T) {
	b := Board{
		Rows:         Rows([]Story{{Slug: "b1", Epic: "e"}, {Slug: "x1", Epic: "other"}, {Slug: "loose"}}),
		Epics:        []string{"e", "quiet"},
		Backlog:      "conduct-backlog-proj-abc123",
		BuilderRoles: []string{"code", "docs"},
	}
	for _, c := range []struct {
		name  string
		agent Agent
		gone  bool
	}{
		{"a builder of a story on the board", Agent{"b1", "code"}, false},
		{"a builder whose story left", Agent{"b3", "code"}, true},
		{"a builder named for a prefix of a story", Agent{"b", "docs"}, true},
		{"a review agent of a story on the board", Agent{"review-b1", "review"}, false},
		{"a review agent whose story left", Agent{"review-epic-guard-reader", "review"}, true},
		{"a fallback review agent whose story left", Agent{"review-b3", "review-fallback"}, true},
		{"a review agent named as a builder is no builder", Agent{"review-b1", "code"}, true},
		{"a conductor of an epic with a file", Agent{"conduct-quiet", "conduct"}, false},
		{"a conductor of an epic only a story names", Agent{"conduct-other", "conduct"}, false},
		{"a conductor whose epic left", Agent{"conduct-old", "conduct"}, true},
		{"the backlog's conductor", Agent{"conduct-backlog-proj-abc123", "conduct"}, false},
		{"an agent with no story", Agent{"hld-draft", "hld"}, false},
	} {
		if got := b.Gone(c.agent); got != c.gone {
			t.Errorf("%s: Gone(%+v) = %v, want %v", c.name, c.agent, got, c.gone)
		}
	}
}
