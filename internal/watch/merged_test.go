package watch

import (
	"slices"
	"testing"
)

// mergedTestWatch is epic e's watch of o/svc, for stories a, b, c and a fix-main story.
var mergedTestWatch = MergeWatch{Repo: "o/svc", Scope: "e", Heads: []string{"-", "story/a", "story/b", "story/c", "story/fix-main-abc1234"}}

// mergedStates answers a read from states, and counts the reads in reads; a PR it has no state for
// is a failed read.
func mergedStates(states map[int]string, reads map[int]int) func(int) (string, bool) {
	return func(n int) (string, bool) {
		reads[n]++
		s, ok := states[n]
		return s, ok
	}
}

// If Merged stops saying a recorded PR that left the list and merged, a conductor waiting on it sleeps
// through the merge again, and the merged case goes red. If it stops at the first merge of a poll, the two-merge case does. If it says one already recorded merged, or
// reads it again, the reported case does. If it reads a PR still on the list, the open case reads it.
// If it says a PR closed unmerged, or reads one already recorded closed, the closed cases go red.
func TestMergedSaysEachMergeOnce(t *testing.T) {
	for _, c := range []struct {
		name      string
		rows      []MergeRow
		seen      []string
		states    map[int]string
		wantLines []string
		wantAdd   []string
		wantReads []int
	}{
		{
			name:      "a PR that merged since the last poll is said and recorded",
			seen:      []string{"opened o/svc#1", "open o/svc#1 a e"},
			states:    map[int]string{1: MergedStateMerged},
			wantLines: []string{"merged: a https://github.com/o/svc/pull/1"},
			wantAdd:   []string{"merged o/svc#1"},
			wantReads: []int{1},
		},
		{
			name:      "two PRs that merged since the last poll are each said, in the order recorded",
			seen:      []string{"open o/svc#2 b e", "open o/svc#1 a e"},
			states:    map[int]string{1: MergedStateMerged, 2: MergedStateMerged},
			wantLines: []string{"merged: b https://github.com/o/svc/pull/2", "merged: a https://github.com/o/svc/pull/1"},
			wantAdd:   []string{"merged o/svc#2", "merged o/svc#1"},
			wantReads: []int{1, 2},
		},
		{
			name:   "a PR already recorded merged is neither said nor read",
			seen:   []string{"open o/svc#1 a e", "merged o/svc#1"},
			states: map[int]string{1: MergedStateMerged},
		},
		{
			name: "a PR still on the list is not read, and its record is not added twice",
			rows: []MergeRow{{1, "story/a"}},
			seen: []string{"open o/svc#1 a e"},
		},
		{
			name:      "a PR closed unmerged is recorded closed and not said",
			seen:      []string{"open o/svc#3 c e"},
			states:    map[int]string{3: MergedStateClosed},
			wantAdd:   []string{"closed o/svc#3"},
			wantReads: []int{3},
		},
		{
			name: "a PR already recorded closed is not read again",
			seen: []string{"open o/svc#3 c e", "closed o/svc#3"},
		},
	} {
		reads := map[int]int{}
		lines, add := Merged(mergedTestWatch, c.rows, c.seen, mergedStates(c.states, reads))
		if !slices.Equal(lines, c.wantLines) || !slices.Equal(add, c.wantAdd) {
			t.Errorf("%s: Merged = lines %q, add %q, want lines %q, add %q", c.name, lines, add, c.wantLines, c.wantAdd)
		}
		if got := mergedReadList(reads); !slices.Equal(got, c.wantReads) {
			t.Errorf("%s: read PRs %v, want %v", c.name, got, c.wantReads)
		}
	}
}

// mergedReadList is the PRs reads counts, each once, in order; a PR read twice is listed twice.
func mergedReadList(reads map[int]int) []int {
	var got []int
	for n := 1; n <= 10; n++ {
		for i := 0; i < reads[n]; i++ {
			got = append(got, n)
		}
	}
	return got
}

// If Merged stops recording the listed PRs of its heads, a merge made while no watch ran is never said,
// and the record row goes red. If it records another epic's PR or a fix-main story's, which every
// conductor's heads hold, one conductor takes the line from the one that waits on it, and the record
// row lists them.
func TestMergedRecordsOnlyItsOwnListedPRs(t *testing.T) {
	rows := []MergeRow{{1, "story/a"}, {2, "story/other"}, {4, "story/fix-main-abc1234"}, {5, "epic/e"}}
	lines, add := Merged(mergedTestWatch, rows, []string{"opened o/svc#1"}, mergedStates(nil, map[int]int{}))
	if len(lines) != 0 || !slices.Equal(add, []string{"open o/svc#1 a e"}) {
		t.Errorf("Merged = lines %q, add %q, want no lines, add [open o/svc#1 a e]", lines, add)
	}
}

// If Merged reads another scope's records, or another repo's, a watch of epic other says epic e's
// merge (or o/svc2's watch says o/svc's), and the line goes to a conductor that does not wait on it.
// If it reads its own scope's record only while the branch is in its heads, a merge whose story file
// is gone is never said, and the gone row goes red.
func TestMergedKeepsToItsScopeAndRepo(t *testing.T) {
	seen := []string{"open o/svc#2 c e", "open o/svc2#2 c e", "open o/svc#7 x other"}
	states := map[int]string{2: MergedStateMerged, 7: MergedStateMerged}
	reads := map[int]int{}
	other := MergeWatch{Repo: "o/svc", Scope: "other", Heads: []string{"-", "story/y"}}
	lines, _ := Merged(other, nil, seen[:2], mergedStates(states, reads))
	if len(lines) != 0 || len(reads) != 0 {
		t.Errorf("another epic's watch: lines %q, reads %v, want none", lines, reads)
	}
	gone := MergeWatch{Repo: "o/svc", Scope: "e", Heads: []string{"-", "story/a"}}
	lines, add := Merged(gone, nil, seen, mergedStates(states, reads))
	if !slices.Equal(lines, []string{"merged: c https://github.com/o/svc/pull/2"}) || !slices.Equal(add, []string{"merged o/svc#2"}) {
		t.Errorf("its own scope, c's story file gone: lines %q, add %q, want c's merge alone", lines, add)
	}
}

// If Merged takes a failed read, or an answer it does not know, as closed, the PR's merge is lost for
// good: the row adds a closed record. If it stops reading such a PR again, a merge seen after a rate
// limit is never said.
func TestMergedTriesAFailedReadAgain(t *testing.T) {
	seen := []string{"open o/svc#1 a e", "open o/svc#2 b e"}
	reads := map[int]int{}
	lines, add := Merged(mergedTestWatch, nil, seen, mergedStates(map[int]string{2: "open"}, reads))
	if len(lines) != 0 || len(add) != 0 || reads[1] != 1 || reads[2] != 1 {
		t.Errorf("Merged = lines %q, add %q, reads %v, want nothing said or added, each read once", lines, add, reads)
	}
}

// If MergeRows takes a line that is not a PR row (an empty line, a number with a sign or a leading
// zero), Merged would record or read a PR that does not exist.
func TestMergeRowsReadsPRRowsAlone(t *testing.T) {
	got := MergeRows("1 head1 story/a 30\n\n+2 head2 story/b 0\n03 head3 story/c\n4 head4\n5 head5 story/d 0 MERGEABLE 1 0")
	want := []MergeRow{{1, "story/a"}, {5, "story/d"}}
	if !slices.Equal(got, want) {
		t.Errorf("MergeRows = %v, want %v", got, want)
	}
}
