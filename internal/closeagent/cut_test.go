package closeagent

import (
	"slices"
	"testing"
)

// cutTestLong is a slug past CutLen, and cutTestCut its first CutLen characters, the name herdr
// lists it under.
const (
	cutTestLong = "skeptic-name-cut-a-long-story-slug-epx"
	cutTestCut  = "skeptic-name-cut-a-long-story-sl"
)

// cutTestBuilder is a builder's slug that starts with conduct- and runs past CutLen, and
// cutTestBuilderCut its cut.
const (
	cutTestBuilder    = "conduct-name-cut-builder-with-its-pane"
	cutTestBuilderCut = "conduct-name-cut-builder-with-it"
)

// TestCut holds tests/name_cut_test.sh's close_cut cases as Go cases. Each names what goes red.
func TestCut(t *testing.T) {
	if len(cutTestCut) != CutLen || cutTestLong[:CutLen] != cutTestCut || cutTestBuilder[:CutLen] != cutTestBuilderCut {
		t.Fatalf("the test's cuts are not %d characters of their names", CutLen)
	}
	for _, tc := range []struct {
		name string
		give string
		rec  Records
		want Result
	}{
		// If Cut stops checking for the name as given first, this goes red: it maps to the longer name.
		{"a full name of CutLen characters, also the cut of a longer recorded name, is itself",
			cutTestCut, Records{Tabs: []string{"w:p40 " + cutTestCut + "\nw:p41 " + cutTestLong}},
			Result{Name: cutTestCut}},
		// If Cut stops mapping a cut, this goes red: the close would be refused.
		{"a cut with one recorded name under it stands for that name",
			cutTestCut, Records{Tabs: []string{"w:p40 lead-epx\nw:p41 " + cutTestLong}},
			Result{Name: cutTestLong, Mapped: true}},
		// If Cut stops counting the names under the cut, this goes red: it takes the first or neither.
		{"a cut two recorded names share stands for none and names both",
			cutTestCut, Records{Tabs: []string{"w:p40 " + cutTestLong + "-two\nw:p41 " + cutTestLong}},
			Result{Name: cutTestCut, Shared: []string{cutTestLong, cutTestLong + "-two"}}},
		// If Cut stops checking the length, this goes red: the short name maps to Sk-Short, whose agent
		// name it is.
		{"a name shorter than the cut is itself, even as a recorded name's agent name",
			"sk-short", Records{Tabs: []string{"w:p41 Sk-Short"}},
			Result{Name: "sk-short"}},
		// If Cut maps a cut with no name under it, this goes red.
		{"a cut no recorded name has is itself",
			cutTestCut, Records{Tabs: []string{"w:p40 lead-epx"}, Files: []string{"other-story"}},
			Result{Name: cutTestCut}},
		// If Cut stops reading the briefs and stories, this goes red: the name stays as given.
		{"a brief's or story's name under the cut counts as recorded",
			cutTestCut, Records{Files: []string{cutTestLong}},
			Result{Name: cutTestLong, Mapped: true}},
		// If Cut drops its conduct- check, this goes red: a story's cut takes the close from close_epic.
		{"a conduct- cut whose one name has no pane line is left to close_epic, as given",
			"conduct-name-cut-story-not-a-con", Records{Tabs: []string{"w:p70 worker"},
				Files: []string{"conduct-name-cut-story-not-a-conductor"}},
			Result{Name: "conduct-name-cut-story-not-a-con"}},
		// If Cut skips every conduct- cut, this goes red: the builder's close is refused.
		{"a conduct- cut of a builder on its own pane line stands for it",
			cutTestBuilderCut, Records{Tabs: []string{"w:p70 conductor\nw:p71 " + cutTestBuilder},
				Files: []string{cutTestBuilder}},
			Result{Name: cutTestBuilder, Mapped: true}},
		// If Cut leaves every shared conduct- cut to close_epic, this goes red: it names neither.
		{"a conduct- cut of two builders on their own pane lines stands for none",
			cutTestBuilderCut, Records{Tabs: []string{"w:p70 conductor\nw:p71 " + cutTestBuilder + "\nw:p72 " + cutTestBuilder + "-two"}},
			Result{Name: cutTestBuilderCut, Shared: []string{cutTestBuilder, cutTestBuilder + "-two"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := Cut(tc.give, tc.rec)
			if got.Name != tc.want.Name || got.Mapped != tc.want.Mapped || !slices.Equal(got.Shared, tc.want.Shared) {
				t.Errorf("Cut(%q) = %+v, want %+v", tc.give, got, tc.want)
			}
		})
	}
}

// TestNames pins which lines and files cut_names reads. If a conductor's line, a line that is not
// shaped like a pane line, or a file name with a dot or a * put a name under a cut, this goes red.
func TestNames(t *testing.T) {
	rec := Records{
		Tabs: []string{
			"w:p1 b-name\nw:p2 conductor\nw:p3 a-name extra\nnot-a-pane c-name\nw:p4\tz-name\nw:p5 b-name",
			"", "w:p6  d-name  ",
		},
		Files: []string{"e-name", "held.findings", "*", ""},
	}
	want := []string{"b-name", "d-name", "e-name", "z-name"}
	if got := Names(rec); !slices.Equal(got, want) {
		t.Errorf("Names = %q, want %q", got, want)
	}
}
