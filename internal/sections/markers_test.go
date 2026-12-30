package sections

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// sectionsDir is bin/sections/ from this package's directory, where go test runs.
const sectionsDir = "../../bin/sections"

// sectionMarkerMismatch lists each section of table, fixtures aside, with no marker
// <dir>/<runner>/<name>, and each marker under dir with no section. A missing dir has no markers.
func sectionMarkerMismatch(table map[string]map[string]Section, dir string) ([]string, error) {
	markers := map[string]map[string]bool{}
	runners, err := os.ReadDir(dir)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	for _, r := range runners {
		names, err := os.ReadDir(filepath.Join(dir, r.Name()))
		if err != nil {
			return nil, err
		}
		markers[r.Name()] = map[string]bool{}
		for _, n := range names {
			markers[r.Name()][n.Name()] = true
		}
	}
	var bad []string
	for runner, secs := range table {
		for name, s := range secs {
			if !s.Fixture && !markers[runner][name] {
				bad = append(bad, "the section "+runner+" "+name+" has no marker "+filepath.Join(dir, runner, name))
			}
		}
	}
	for runner, names := range markers {
		for name := range names {
			if _, ok := table[runner][name]; !ok {
				bad = append(bad, "the marker "+filepath.Join(dir, runner, name)+" names no section")
			}
		}
	}
	slices.Sort(bad)
	return bad, nil
}

// If the Go sections and bin/sections/ name different sections, a runner skips a Go section or runs
// one the binary lacks: this goes red.
func TestSectionsMatchMarkers(t *testing.T) {
	bad, err := sectionMarkerMismatch(table, sectionsDir)
	if err != nil || len(bad) != 0 {
		t.Errorf("the sections and %s differ (%v):\n%s", sectionsDir, err, strings.Join(bad, "\n"))
	}
}

// If the check stops catching a section with no marker or a marker with no section, or counts a
// fixture or a missing directory against the sections, this goes red.
func TestSectionMarkerCheckCatchesEachSide(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "flow"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "flow", "marked"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	noop := func(Input) int { return 0 }
	sec, fix := Section{Run: noop}, Section{Fixture: true, Run: noop}
	cases := []struct {
		name  string
		table map[string]map[string]Section
		dir   string
		want  []string
	}{
		{"matched", map[string]map[string]Section{"flow": {"marked": sec, "fix": fix}}, dir, nil},
		{"section with no marker", map[string]map[string]Section{"flow": {"marked": sec, "new": sec}}, dir,
			[]string{"the section flow new has no marker " + filepath.Join(dir, "flow", "new")}},
		{"marker with no section", map[string]map[string]Section{}, dir,
			[]string{"the marker " + filepath.Join(dir, "flow", "marked") + " names no section"}},
		{"missing dir", map[string]map[string]Section{"flow": {"fix": fix}}, filepath.Join(dir, "none"), nil},
	}
	for _, tc := range cases {
		bad, err := sectionMarkerMismatch(tc.table, tc.dir)
		if err != nil || !slices.Equal(bad, tc.want) {
			t.Errorf("%s: sectionMarkerMismatch = %q (%v), want %q", tc.name, bad, err, tc.want)
		}
	}
}
