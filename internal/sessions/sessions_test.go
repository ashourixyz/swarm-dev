package sessions

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// If a range whose end is below its start matched anything, left either end as a member, or the !
// it uncovers at the front of a class did not negate it, a case here would go red. Python 3.9 raises
// on such a range, so the comparison cannot hold these: each want is what Python 3.14's
// fnmatch.fnmatchcase gives.
func TestMatchDropsEmptyRanges(t *testing.T) {
	for _, c := range []struct {
		pattern, name string
		want          bool
	}{
		{"[z-a]", "m", false},
		{"[!z-a]", "m", true},
		{"[a-cz-b]", "b", true},
		{"[a-cz-b]", "z", false},
		{"[a-cz-b]", "-", false},
		{"[z-a!x]", "a", true},
		{"[z-a!x]", "x", false},
		{"[z-a!]", "x", true},
		{"[z-a!-x]", "-", false},
		{"[z-a!-x]", "!", true},
		{"[!z-a!x]", "!", false},
		{"[z-ab!x]", "!", true},
		{"[z-ab!x]", "a", false},
	} {
		if got := compileMatch(c.pattern).match(c.name); got != c.want {
			t.Errorf("match(%q, %q) = %v, want %v", c.pattern, c.name, got, c.want)
		}
	}
}

// If glob handed a level of . or .. after a wildcard level to Store.Glob, which refuses it, or let
// a wildcard level that does not start with a dot match a dot name, a case here would go red. Each
// want is what Python's glob.glob gives over the same folder.
func TestGlobLevelsAfterAWildcard(t *testing.T) {
	root := t.TempDir()
	for _, f := range []string{"x", "pa/.dot"} {
		path := filepath.Join(root, f)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	s := Sessions{Store: store.Files{}}
	for _, c := range []struct {
		pattern string
		want    []string
	}{
		{root + "/p[a]/../x", []string{root + "/pa/../x"}},
		{root + "/p[a]//.*", []string{root + "/pa/.dot"}},
		{root + "/p[a]/*", nil},
		{pyJoin(root, "*", "/abs/none"), nil},
	} {
		if got := s.glob(c.pattern); !slices.Equal(got, c.want) {
			t.Errorf("glob(%q) = %q, want %q", c.pattern, got, c.want)
		}
	}
}

// If cutTime did not take the slack off back across a day, a month and a year, the cut here would
// differ from Python's.
func TestCutTimeCarriesBackOverAYear(t *testing.T) {
	got, ok := cutTime("2026-01-01T00:00:10Z", 30)
	if want := "2025-12-31T23:59:40"; !ok || got != want {
		t.Errorf("cutTime = %q, %v, want %q, true", got, ok, want)
	}
}

// If globEscape rewrote a byte that is not UTF-8, TurnSince would search another folder than the
// one panes.py's glob.escape names. macOS refuses such a folder name, so the comparison cannot
// hold this case.
func TestGlobEscapeKeepsEveryByte(t *testing.T) {
	if got, want := globEscape("proj-\xff[x]*?"), "proj-\xff[[]x][*][?]"; got != want {
		t.Errorf("globEscape = %q, want %q", got, want)
	}
}
