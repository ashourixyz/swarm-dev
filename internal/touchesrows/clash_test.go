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
		{"nopy_list.txt, both bare", Entry{File: "tests/nopy_list.txt"}, Entry{File: "tests/nopy_list.txt"}, false},
		{"test-map.tsv, the same row", Entry{File: "scripts/test-map.tsv", Part: "x row"}, Entry{File: "scripts/test-map.tsv", Part: "x row"}, false},
		{"a list file in another repo", Entry{Repo: "r", File: "docs/port/tests.tsv"}, Entry{Repo: "r", File: "docs/port/tests.tsv"}, false},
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
