package main

import (
	"testing"

	"github.com/redscaresu/swarm-dev/internal/listfile"
	"github.com/redscaresu/swarm-dev/internal/touchesrows"
)

// If the entry stops asking listfile, answers 0 for a file that is no list file (merge would then
// keep both sides of a code conflict), or starts printing or writing, a row goes red.
func TestUnionFileAnswers(t *testing.T) {
	for path, want := range map[string]int{
		"docs/port/names.tsv": 0, "tests/nopy_list.txt": 0, "tests/speed_list.txt": 0, "scripts/test-map.tsv": 0,
		"docs/port/x/a.tsv": unionFileNo, "bin/y.sh": unionFileNo, "tests/other_list.txt": unionFileNo,
	} {
		got := runFixture(t, handoff("", ""), "", "_union-file", path)
		if got.code != want || got.stdout != "" || got.stderr != "" || len(got.writes) != 0 {
			t.Errorf("_union-file %s: code %d, stdout %q, stderr %q, writes %v; want %d and nothing else",
				path, got.code, got.stdout, got.stderr, got.writes, want)
		}
	}
}

// If the entry is called with no path or two (bash calling it wrong), it must stop in one line with
// exitUsage rather than answer: exiting 0 there would let merge keep both sides of any file.
func TestUnionFileUsage(t *testing.T) {
	for _, args := range [][]string{{}, {"a", "b"}} {
		got := runFixture(t, handoff("", ""), "", append([]string{"_union-file"}, args...)...)
		if got.code != exitUsage || got.stdout != "" || got.stderr == "" {
			t.Errorf("_union-file %v: code %d, stdout %q, stderr %q; want %d and one line on stderr", args, got.code, got.stdout, got.stderr, exitUsage)
		}
	}
}

// The list-file set has one home, listfile.Set, and both rules read it: merge's union (this entry)
// and the clash rule (touchesrows.Overlap). If either keeps a copy of its own, changing Set here
// leaves that one behind and its row goes red.
func TestUnionAndClashFollowOneSet(t *testing.T) {
	old := listfile.Set
	t.Cleanup(func() { listfile.Set = old })
	listfile.Set = listfile.Rule{Names: []string{"x/new_list.txt"}}

	both := func(file string) touchesrows.Entry { return touchesrows.Entry{File: file, Part: "row"} }
	for _, c := range []struct {
		file  string
		union int
		clash bool
	}{
		{"x/new_list.txt", 0, false},
		{"tests/nopy_list.txt", unionFileNo, true},
	} {
		if got := runFixture(t, handoff("", ""), "", "_union-file", c.file); got.code != c.union {
			t.Errorf("with Set changed, _union-file %s exits %d, want %d", c.file, got.code, c.union)
		}
		if got := touchesrows.Overlap(both(c.file), both(c.file)); got != c.clash {
			t.Errorf("with Set changed, two entries on %s clash: %v, want %v", c.file, got, c.clash)
		}
	}
}
