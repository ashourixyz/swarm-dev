package dirlock

import (
	"errors"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// pidlockDead is a pid no process has: past every system's pid_max, so kill(2) finds none.
const pidlockDead = math.MaxInt32

// pidlockPath is a step-up lock under a parent the take must make, in a fresh folder.
func pidlockPath(t *testing.T) string {
	return filepath.Join(t.TempDir(), "locks", "step-up-a")
}

// pidlockPlant makes the lock folder as a holder left it, its pid file holding text.
func pidlockPlant(t *testing.T, dir, text string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, pidlockFile), []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// pidlockHolds fails the test unless dir's pid file holds pid and a newline, as bash's echo "$$" writes it.
func pidlockHolds(t *testing.T, dir string, pid int) {
	t.Helper()
	got, err := os.ReadFile(filepath.Join(dir, pidlockFile))
	if want := strconv.Itoa(pid) + "\n"; err != nil || string(got) != want {
		t.Errorf("%s's pid file = %q, %v; want %q", dir, got, err, want)
	}
}

// If TakePid made no parent, or wrote no pid or another than the one given, a free step-up lock
// would fail its take or hold a pid later takers cannot read; if ReleasePid left the folder, the
// next take would be refused: this goes red.
func TestTakePidTakesAFreeLockAndWritesThePidGiven(t *testing.T) {
	dir := pidlockPath(t)
	if err := TakePid(store.Files{}, dir, 4242); err != nil {
		t.Fatalf("TakePid of a free lock = %v, want nil", err)
	}
	pidlockHolds(t, dir, 4242)
	if err := ReleasePid(store.Files{}, dir); err != nil {
		t.Fatalf("ReleasePid = %v, want nil", err)
	}
	if _, err := os.Lstat(dir); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("after ReleasePid, Lstat(%s) = %v; want it gone", dir, err)
	}
}

// If TakePid took over a lock whose pid runs, or one whose pid file is empty or missing (a holder
// between its mkdir and its pid write), two step-ups would run on one story; if it refused a lock
// whose pid has gone, a killed step-up would block every later one: this goes red.
func TestTakePidTakesOverOnlyALockWhosePidHasGone(t *testing.T) {
	live := strconv.Itoa(os.Getpid()) + "\n"
	cases := []struct {
		name  string
		text  string
		plant bool
		takes bool
	}{
		{"a live pid is refused", live, true, false},
		{"an empty pid file is refused", "", true, false},
		{"a missing pid file is refused", "", false, false},
		{"a dead pid is taken over", strconv.Itoa(pidlockDead) + "\n", true, true},
		{"a pid file that is no number is taken over, as kill -0 fails on it", "x\n", true, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := pidlockPath(t)
			if c.plant {
				pidlockPlant(t, dir, c.text)
			} else if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatal(err)
			}
			err := TakePid(store.Files{}, dir, 4242)
			if c.takes {
				if err != nil {
					t.Fatalf("TakePid over a lock holding %q = %v, want nil", c.text, err)
				}
				pidlockHolds(t, dir, 4242)
				return
			}
			if !errors.Is(err, ErrHeld) || !strings.Contains(err.Error(), dir) {
				t.Errorf("TakePid over a lock holding %q = %v, want an error wrapping ErrHeld that names %s", c.text, err, dir)
			}
			if got, _ := os.ReadFile(filepath.Join(dir, pidlockFile)); string(got) != c.text {
				t.Errorf("the refused take left the pid file holding %q, want %q as it was", got, c.text)
			}
		})
	}
}

// pidlockRaceStore is the real store with a hook run once, after its first RemoveAll of the lock:
// another taker making the lock between a take-over's removal and its remake.
type pidlockRaceStore struct {
	store.Files
	lock string
	hook func()
}

func (s *pidlockRaceStore) RemoveAll(path string) error {
	err := s.Files.RemoveAll(path)
	if path == s.lock && s.hook != nil {
		h := s.hook
		s.hook = nil
		h()
	}
	return err
}

// If the take-over's remake counted a folder already there as made, it would write its pid over
// the lock another taker made after the removal, and both would run: this goes red.
func TestTakePidRefusesALockMadeBetweenItsRemovalAndItsRemake(t *testing.T) {
	dir := pidlockPath(t)
	pidlockPlant(t, dir, strconv.Itoa(pidlockDead)+"\n")
	var other error
	st := &pidlockRaceStore{lock: dir}
	st.hook = func() { other = TakePid(store.Files{}, dir, 7777) }
	mine := TakePid(st, dir, 4242)
	if other != nil || !errors.Is(mine, ErrHeld) {
		t.Fatalf("the other taker's TakePid = %v and this one's = %v; want nil and an error wrapping ErrHeld", other, mine)
	}
	pidlockHolds(t, dir, 7777)
}
