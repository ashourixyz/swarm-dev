package listfile

import "testing"

// If Set loses a list file, gains one, or Has starts matching a file in a folder below docs/port/ or
// a path that only resembles a list file, a row's answer changes and this goes red. The rows are
// the paths bash's union_file case statement answered before it asked the binary, less the lists since
// deleted, which are no list files now.
func TestIsMatchesMergesUnionRule(t *testing.T) {
	for _, c := range []struct {
		path string
		want bool
	}{
		{"docs/port/names.tsv", true},
		{"docs/port/locks.tsv", true},
		{"docs/port/.tsv", true},
		{"tests/speed_list.txt", false},
		{"scripts/test-map.tsv", true},
		{"docs/port/sub/names.tsv", false},
		{"docs/port/README.md", false},
		{"docs/port/names.tsv.bak", false},
		{"docs/port.tsv", false},
		{"docs/portnames.tsv", false},
		{"./docs/port/names.tsv", false},
		{"tests/other_list.txt", false},
		{"scripts/test-map.tsv.orig", false},
		{"x/scripts/test-map.tsv", false},
		{"scripts/test-map.tsv/x", false},
		{"bin/swarm.sh", false},
		{"", false},
	} {
		if got := Is(c.path); got != c.want {
			t.Errorf("Is(%q) = %v, want %v", c.path, got, c.want)
		}
	}
}

// If Is stops reading Set, so a test or a later change to Set leaves it behind, this goes red.
func TestIsReadsSet(t *testing.T) {
	old := Set
	t.Cleanup(func() { Set = old })
	Set = Rule{Names: []string{"x/new.txt"}, Dirs: []Dir{{Dir: "rows/", Ext: ".csv"}}}
	for path, want := range map[string]bool{
		"x/new.txt": true, "rows/a.csv": true, "rows/a/b.csv": false, "scripts/test-map.tsv": false, "docs/port/names.tsv": false,
	} {
		if got := Is(path); got != want {
			t.Errorf("with Set changed, Is(%q) = %v, want %v", path, got, want)
		}
	}
}
