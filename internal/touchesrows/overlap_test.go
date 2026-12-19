package touchesrows

import (
	"errors"
	"slices"
	"testing"
)

// overlapRows are touches_rows' rows for the start of s: o1 held, o2 in review and costing money, o3
// ready with its builder open, o4 ready with none, o5 ready with herdr unable to tell, o6 blocked, and
// p, the story s stacks on, in review.
var overlapRows = []Row{
	{Slug: "o1", Epic: "e2", Status: "held", Entries: []string{"a.sh"}},
	{Slug: "o2", Epic: "none", Status: "review", Entries: []string{"a.sh:f", "b.sh"}},
	{Slug: "o3", Epic: "e3", Status: "ready", Entries: []string{"c.sh"}},
	{Slug: "o4", Epic: "e3", Status: "ready", Entries: []string{"c.sh"}},
	{Slug: "o5", Epic: "e4", Status: "ready", Entries: []string{"d.sh"}},
	{Slug: "o6", Epic: "e4", Status: "-", Entries: []string{"d.sh"}},
	{Slug: "p", Epic: "e5", Status: "review", Entries: []string{"a.sh"}},
}

// overlapAsked records which stories OverlapCheck asked the builder state and the money walk of.
type overlapAsked struct{ builder, money []string }

// overlapDeps answers over overlapRows (or err from Rows), recording what was asked in a.
func overlapDeps(a *overlapAsked, err error) OverlapDeps {
	states := map[string]string{"o3": "open", "o4": "none", "o5": "unknown"}
	return OverlapDeps{
		Rows: func() ([]Row, error) { return overlapRows, err },
		Builder: func(slug string) string {
			a.builder = append(a.builder, slug)
			return states[slug]
		},
		CostsMoney: func(slug string) bool {
			a.money = append(a.money, slug)
			return slug == "o2"
		},
	}
}

// The lines bash's touches_overlap printed for overlapRows' stories, after "warning: " or "s: ".
const (
	overlapO1 = "o1 (epic e2) is open and touches a.sh; start s after it merges"
	overlapO2 = "o2 (epic none) is open and touches a.sh:f, b.sh; start s after it merges (costs money)"
	overlapO3 = "o3 (epic e3) is open and touches c.sh; start s after it merges"
	overlapO5 = "cannot tell whether the builder of o5 (epic e4), which touches d.sh, is open (herdr cannot list its agents); retry s"
	overlapNo = "cannot read the board's touches, so cannot tell whether another epic's open story overlaps s; retry s once they can be read"
)

// TestOverlapCheckPlain holds touches_overlap without --strict: a warning for the held, in-review,
// ready-with-builder and unknown stories, in row order, none for a ready story with no builder, a
// blocked one or the skipped parent, and the start goes on. The builder state is asked of ready
// stories alone, the money walk of open ones alone.
func TestOverlapCheckPlain(t *testing.T) {
	var a overlapAsked
	got := OverlapCheck(overlapDeps(&a, nil), OverlapStart{Slug: "s", Skip: "p"})
	want := []string{"warning: " + overlapO1, "warning: " + overlapO2, "warning: " + overlapO3, "warning: " + overlapO5}
	if !slices.Equal(got.Warnings, want) || got.Refusal != "" {
		t.Errorf("OverlapCheck = %q, refusal %q; want %q, no refusal", got.Warnings, got.Refusal, want)
	}
	if want := []string{"o3", "o4", "o5"}; !slices.Equal(a.builder, want) {
		t.Errorf("builder state asked of %q, want %q", a.builder, want)
	}
	if want := []string{"o1", "o2", "o3"}; !slices.Equal(a.money, want) {
		t.Errorf("money walk asked of %q, want %q", a.money, want)
	}
}

// TestOverlapCheckStrict holds --strict: the first story that holds the start back is the refusal, and
// nothing after it is read. Each case keeps only the rows from its first hit on, so held, review with
// its money, a ready story's open builder, and unknown each refuse. With unknown read as none, the
// unknown case passes the start and goes red.
func TestOverlapCheckStrict(t *testing.T) {
	cases := []struct {
		from int
		want string
	}{{0, overlapO1}, {1, overlapO2}, {2, overlapO3}, {3, overlapO5}}
	for _, c := range cases {
		var a overlapAsked
		d := overlapDeps(&a, nil)
		d.Rows = func() ([]Row, error) { return overlapRows[c.from:], nil }
		got := OverlapCheck(d, OverlapStart{Slug: "s", Skip: "p", Strict: true})
		if got.Refusal != "s: "+c.want || len(got.Warnings) != 0 {
			t.Errorf("rows from %d: refusal %q, warnings %q; want %q, none", c.from, got.Refusal, got.Warnings, "s: "+c.want)
		}
	}
	var a overlapAsked
	d := overlapDeps(&a, nil)
	d.Rows = func() ([]Row, error) { return []Row{overlapRows[3], overlapRows[5], overlapRows[6]}, nil }
	if got := OverlapCheck(d, OverlapStart{Slug: "s", Skip: "p", Strict: true}); got.Refusal != "" || len(got.Warnings) != 0 {
		t.Errorf("no builder, blocked and the skipped parent: refusal %q, warnings %q; want neither", got.Refusal, got.Warnings)
	}
	if got := OverlapCheck(d, OverlapStart{Slug: "s", Strict: true}); got.Refusal != "s: p (epic e5) is open and touches a.sh; start s after it merges" {
		t.Errorf("the parent unskipped: refusal %q, want p's line", got.Refusal)
	}
}

// TestOverlapCheckUnread holds the board whose touches cannot be read: a warning without --strict, the
// refusal with it, and no row's state asked either way.
func TestOverlapCheckUnread(t *testing.T) {
	var a overlapAsked
	d := overlapDeps(&a, errors.New("unreadable"))
	if got := OverlapCheck(d, OverlapStart{Slug: "s"}); !slices.Equal(got.Warnings, []string{"warning: " + overlapNo}) || got.Refusal != "" {
		t.Errorf("plain: warnings %q, refusal %q; want the one warning", got.Warnings, got.Refusal)
	}
	if got := OverlapCheck(d, OverlapStart{Slug: "s", Strict: true}); got.Refusal != "s: "+overlapNo || len(got.Warnings) != 0 {
		t.Errorf("strict: refusal %q, warnings %q; want the refusal", got.Refusal, got.Warnings)
	}
	if len(a.builder)+len(a.money) != 0 {
		t.Errorf("asked builder %q and money %q of an unread board, want nothing", a.builder, a.money)
	}
}
