package panes

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// readsOnly is the real store, but a read of any file but the one it names fails.
type readsOnly struct {
	store.Files
	path string
}

func (r readsOnly) ReadFile(path string) ([]byte, error) {
	if path != r.path {
		return nil, errUnreadable
	}
	return r.Files.ReadFile(path)
}

// TestFirstRecord pins that FirstRecord stops at the first file that holds the pane, as the Python's
// next() over the generator does. If it read every file, as PaneRecords does, the unreadable file
// after t1 would fail swarm.sh where for an agent it can place, and the first check goes red. A pane
// in no record is not found, and an unreadable file before the match is still an error.
func TestFirstRecord(t *testing.T) {
	state := t.TempDir()
	for name, data := range map[string]string{"t1": "w1:p2\nw1:p1 a\n", "t2": "w1:p1 b\nw1:p3 c\n"} {
		if err := os.WriteFile(filepath.Join(state, name), []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	only := readsOnly{path: filepath.Join(state, "t1")}
	if rec, found, err := FirstRecord(only, state, "w1:p1"); err != nil || !found || rec != (Record{"t1", "w1:p1", "a"}) {
		t.Errorf("FirstRecord(w1:p1) with t2 unreadable = %v, %v, %v; want t1's record", rec, found, err)
	}
	if rec, found, err := FirstRecord(store.Files{}, state, "w1:p9"); err != nil || found {
		t.Errorf("FirstRecord(w1:p9) = %v, %v, %v; want none", rec, found, err)
	}
	if _, _, err := FirstRecord(only, state, "w1:p3"); !errors.Is(err, errUnreadable) {
		t.Errorf("FirstRecord(w1:p3) with t2 unreadable = %v; want the read's error", err)
	}
}
