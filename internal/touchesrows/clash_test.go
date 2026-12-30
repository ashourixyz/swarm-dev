package touchesrows

import "testing"

// If Overlap stops skipping the list files, two stories that only add rows to docs/port/names.tsv
// or tests/speed_list.txt wait on each other again, and the first rows go red. If it skips more
// than the list files, or skips by part rather than by file, two stories that share a code part
// build at once, and the last rows go red.
func TestOverlapSkipsListFiles(t *testing.T) {
	for _, c := range []struct {
		name string
		a, b Entry
		want bool
	}{
		{"one port list, the same part", Entry{File: "docs/port/names.tsv", Part: "row x"}, Entry{File: "docs/port/names.tsv", Part: "row x"}, false},
		{"one port list, both bare", Entry{File: "docs/port/names.tsv"}, Entry{File: "docs/port/names.tsv"}, false},
		{"speed_list.txt, the same line", Entry{File: "tests/speed_list.txt", Part: "fx_a line"}, Entry{File: "tests/speed_list.txt", Part: "fx_a line"}, false},
		{"speed_list.txt, both bare", Entry{File: "tests/speed_list.txt"}, Entry{File: "tests/speed_list.txt"}, false},
		{"test-map.tsv, the same row", Entry{File: "scripts/test-map.tsv", Part: "x row"}, Entry{File: "scripts/test-map.tsv", Part: "x row"}, false},
		{"a list file in another repo", Entry{Repo: "r", File: "docs/port/locks.tsv"}, Entry{Repo: "r", File: "docs/port/locks.tsv"}, false},
		{"a .tsv below docs/port/ is no list file", Entry{File: "docs/port/x/a.tsv"}, Entry{File: "docs/port/x/a.tsv"}, true},
		{"a code file, the same part", Entry{File: "bin/swarm.sh", Part: "CONFIG_KEYS"}, Entry{File: "bin/swarm.sh", Part: "CONFIG_KEYS"}, true},
		{"a settings table, the same part", Entry{File: "docs/method.md", Part: "settings table"}, Entry{File: "docs/method.md", Part: "settings table"}, true},
		{"another _list.txt is no list file", Entry{File: "tests/other_list.txt"}, Entry{File: "tests/other_list.txt"}, true},
	} {
		if got := Overlap(c.a, c.b); got != c.want {
			t.Errorf("%s: Overlap(%v, %v) = %v, want %v", c.name, c.a, c.b, got, c.want)
		}
	}
}

// If Overlap goes back to comparing only a part's first word, two stories that change different
// sections of one doc (merge queue and merge base) wait on each other again, and the first row goes
// red. If it stops comparing parts at all, or lets a bare file clash with a part, the rows that want
// false go red; if two entries naming the same part stop clashing, the rows that want true do.
// A bare file clashes only with the bare file, as it has since a bare file stopped holding every
// part of it back: the story asked for a bare file to clash with both sections, and the user kept
// the bare rule as it is (2026-12-07), so the bare rows want false.
func TestOverlapComparesWholeParts(t *testing.T) {
	f := func(part string) Entry { return Entry{File: "f.md", Part: part} }
	for _, c := range []struct {
		name string
		a, b Entry
		want bool
	}{
		{"two sections that share a first word", f("merge queue"), f("merge base"), false},
		{"the same part", f("merge"), f("merge"), true},
		{"the same part past a section marker and an article", f("§ The merge queue"), f("merge queue"), true},
		{"a section and a part of it", f("merge"), f("merge queue"), true},
		{"a bare file and one section", f(""), f("merge queue"), false},
		{"a bare file and the other section", f(""), f("merge base"), false},
		{"the bare file twice", f(""), f(""), true},
	} {
		if got := Overlap(c.a, c.b); got != c.want {
			t.Errorf("%s: Overlap(%v, %v) = %v, want %v", c.name, c.a, c.b, got, c.want)
		}
	}
}
