package stepup

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// markerCallStore records each write and rename, so a test can tell a rename over the marker from a
// write in place.
type markerCallStore struct {
	iface.Store
	calls []string
}

func (s *markerCallStore) WriteFile(path string, data []byte) error {
	s.calls = append(s.calls, "write "+filepath.Base(path))
	return s.Store.WriteFile(path, data)
}

func (s *markerCallStore) Rename(oldpath, newpath string) error {
	s.calls = append(s.calls, "rename "+filepath.Base(oldpath)+" "+filepath.Base(newpath))
	return s.Store.Rename(oldpath, newpath)
}

// markerFile makes a marker holding old in a temp folder and returns its path.
func markerFile(t *testing.T) string {
	t.Helper()
	file := filepath.Join(t.TempDir(), "s.step-up")
	if err := os.WriteFile(file, []byte("old\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return file
}

// markerRead is file's bytes.
func markerRead(t *testing.T, file string) string {
	t.Helper()
	got, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	return string(got)
}

// TestMarkerForms: each of step_up_marker's three forms, the bytes recorded from the bash (with its pid
// in place of $$): the first line and pid, the same with closed, and a stalled one's reads with closed.
// The marker is written to <file>.tmp and renamed over a marker already there, and no .tmp is left.
// If someone writes the marker in place, the calls go red.
func TestMarkerForms(t *testing.T) {
	cases := []struct {
		name, first string
		closed      bool
		want        string
	}{
		{"open", "stalled code opus code", false, "stalled code opus code\npid 41479\n"},
		{"closed", "stalled code opus code", true, "stalled code opus code\npid 41479\nclosed\n"},
		{"stalled", "stalled code opus code bg=1 test=0 sign=1", true, "stalled code opus code bg=1 test=0 sign=1\npid 41479\nclosed\n"},
	}
	wantCalls := []string{"write s.step-up.tmp", "rename s.step-up.tmp s.step-up"}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			file := markerFile(t)
			st := &markerCallStore{Store: store.Files{}}
			if err := Marker(st, file, c.first, 41479, c.closed); err != nil {
				t.Fatal(err)
			}
			if got := markerRead(t, file); got != c.want {
				t.Errorf("marker = %q, want %q", got, c.want)
			}
			if !slices.Equal(st.calls, wantCalls) {
				t.Errorf("calls = %q, want %q", st.calls, wantCalls)
			}
			if _, err := os.Stat(file + ".tmp"); err == nil {
				t.Error("the .tmp is left")
			}
		})
	}
}

// TestMarkerWriteFails: a write that fails renames nothing, as the bash's && skips its mv, and the old
// marker stays as it was.
func TestMarkerWriteFails(t *testing.T) {
	file := markerFile(t)
	if err := os.Mkdir(file+".tmp", 0o700); err != nil {
		t.Fatal(err)
	}
	st := &markerCallStore{Store: store.Files{}}
	if err := Marker(st, file, "stalled code opus code", 1, true); err == nil {
		t.Error("Marker over a folder at .tmp gave no error")
	}
	if want := []string{"write s.step-up.tmp"}; !slices.Equal(st.calls, want) {
		t.Errorf("calls = %q, want %q", st.calls, want)
	}
	if got := markerRead(t, file); got != "old\n" {
		t.Errorf("marker = %q, want it as it was", got)
	}
}
