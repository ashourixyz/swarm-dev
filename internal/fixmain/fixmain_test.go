package fixmain

import "testing"

// fixMainEvents is an events.tsv with one main-red line, for sha abc1234 and its full form, and lines
// that are not one: a main-red word in another column, and a main-red line too short to name a sha.
const fixMainEvents = "2026-12-01T09:00:00Z\tmerge\thttps://x/pull/1\tw:p1\tok\n" +
	"2026-12-01T09:01:00Z\tmain-red\tabc1234ffffffffffffffffffffffffffffffffff\tw:p1\tok\n" +
	"2026-12-01T09:02:00Z\tstory\tdef5678\tmain-red\tok\n" +
	"2026-12-01T09:03:00Z\tmain-red"

// The slug cases of tests/epic_overlap_test.sh (story --strict) and of board-pr open
// (TestBoardPRCasesChecks in internal/boardpr), and the edges of the slug shape and the log. If Wrote
// dropped the slug shape, read the sha from another column, matched it anywhere but the start, or took a
// planner's slug, a row goes red.
func TestWrote(t *testing.T) {
	for _, tc := range []struct {
		name, slug string
		events     []byte
		want       bool
	}{
		{"a fix-main slug fix_main wrote, its main-red line in events.tsv", "fix-main-abc1234", []byte(fixMainEvents), true},
		{"a fix-main-<short sha> slug no main-red line names", "fix-main-abc1235", []byte(fixMainEvents), false},
		{"a planner's fix-main slug", "fix-main-go", []byte(fixMainEvents), false},
		{"a plain slug", "plain-story", []byte(fixMainEvents), false},
		{"a sha in a story line's third column, under no main-red line", "fix-main-def5678", []byte(fixMainEvents), false},
		{"a sha that is not at the start of the main-red line's sha", "fix-main-bc1234f", []byte(fixMainEvents), false},
		{"eight hex digits, not seven", "fix-main-abc1234f", []byte(fixMainEvents), false},
		{"six hex digits, not seven", "fix-main-abc123", []byte(fixMainEvents), false},
		{"upper-case hex", "fix-main-ABC1234", []byte("t\tmain-red\tABC1234\n"), false},
		{"a slug with text before the prefix", "x-fix-main-abc1234", []byte(fixMainEvents), false},
		{"a missing log", "fix-main-abc1234", nil, false},
		{"an empty log", "fix-main-abc1234", []byte{}, false},
	} {
		if got := Wrote(tc.slug, tc.events); got != tc.want {
			t.Errorf("%s: Wrote(%q) = %v, want %v", tc.name, tc.slug, got, tc.want)
		}
	}
}

// Why's line is the one story --strict and board-pr open die with, written out here as the bash
// tests check it, so a change to its words goes red. A plain slug gets none; any fix-main- slug, one
// fix_main wrote too, gets the line, since board-pr refuses each untracked one.
func TestWhy(t *testing.T) {
	line := func(slug string) string {
		return slug + " starts with fix-main-, which swarm.sh keeps for its own fix-main-<short sha> stories: " +
			"git ignores the board's stories/fix-main-*.md, so git add skips it; give the story another slug"
	}
	for _, tc := range []struct{ slug, want string }{
		{"fix-main-go", line("fix-main-go")},
		{"fix-main-abc1234", line("fix-main-abc1234")},
		{"fix-main-", line("fix-main-")},
		{"plain-story", ""},
		{"fix-mains", ""},
		{"x-fix-main-go", ""},
	} {
		if got := Why(tc.slug); got != tc.want {
			t.Errorf("Why(%q) = %q, want %q", tc.slug, got, tc.want)
		}
	}
}
