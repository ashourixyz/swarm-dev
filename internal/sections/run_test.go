package sections

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// globStore is a Store whose Glob returns paths as given, in that order, for one folder and pattern,
// and nothing for any other.
type globStore struct {
	iface.Store
	dir, pattern string
	paths        []string
}

func (s globStore) Glob(dir, pattern string) ([]string, error) {
	if dir != s.dir || pattern != s.pattern {
		return nil, nil
	}
	return s.paths, nil
}

// If Markers stops sorting the names itself, reads another folder or pattern, or returns paths in
// place of names, retro's sections run out of name order or not at all: this goes red. The store
// hands the paths back unsorted, so the order comes from Markers alone.
func TestMarkersAreSortedNames(t *testing.T) {
	dir := filepath.Join("/plugin", "bin", "sections", RetroRunner)
	store := globStore{dir: dir, pattern: "*", paths: []string{
		filepath.Join(dir, "b"), filepath.Join(dir, "c"), filepath.Join(dir, "a"), filepath.Join(dir, "B"),
	}}
	got, err := Markers(store, "/plugin", RetroRunner)
	if want := []string{"B", "a", "b", "c"}; err != nil || !slices.Equal(got, want) {
		t.Errorf("Markers: %q, %v; want %q, nil", got, err, want)
	}
	if got, err := Markers(globStore{}, "/plugin", RetroRunner); err != nil || len(got) != 0 {
		t.Errorf("Markers with no markers: %q, %v; want none, nil", got, err)
	}
}
