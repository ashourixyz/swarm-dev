package dirlock

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// dirlockAt is the stopped clock's start, a whole second, so ages compare exactly.
var dirlockAt = time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)

// dirlockTakers is how many goroutines race for one lock.
const dirlockTakers = 8

// dirlockRig is a lock path in a fresh folder and a stopped clock that each pause moves on.
type dirlockRig struct {
	path string
	now  time.Time
	naps int
}

func newDirlockRig(t *testing.T) *dirlockRig {
	return &dirlockRig{path: filepath.Join(t.TempDir(), "agents-workspace.lock"), now: dirlockAt}
}

func (r *dirlockRig) deps() Deps {
	return Deps{Store: store.Files{}, Now: func() time.Time { return r.now },
		Sleep: func(d time.Duration) { r.now = r.now.Add(d); r.naps++ }}
}

// plant makes the lock folder as a holder left it, its mtime ago before the clock's start.
func (r *dirlockRig) plant(t *testing.T, ago time.Duration) {
	t.Helper()
	if err := os.Mkdir(r.path, 0o755); err != nil {
		t.Fatal(err)
	}
	when := dirlockAt.Add(-ago)
	if err := os.Chtimes(r.path, when, when); err != nil {
		t.Fatal(err)
	}
}

func dirlockIsDir(path string) bool {
	info, err := os.Lstat(path)
	return err == nil && info.IsDir()
}

// If Take counted a lock that was already there as taken, two agent starts would both hold the
// lead-agents workspace record and each make a workspace: this goes red.
func TestOneOfEightTakersHoldsTheLock(t *testing.T) {
	r := newDirlockRig(t)
	d := Deps{Store: store.Files{}, Now: func() time.Time { return dirlockAt }, Sleep: func(time.Duration) {}}
	start := make(chan struct{})
	errs := make([]error, dirlockTakers)
	var wg sync.WaitGroup
	for i := range errs {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			errs[i] = Take(d, Lock{Path: r.path})
		}(i)
	}
	close(start)
	wg.Wait()
	took := 0
	for i, err := range errs {
		switch {
		case err == nil:
			took++
		case !errors.Is(err, ErrHeld):
			t.Errorf("taker %d: Take = %v, want nil or an error wrapping ErrHeld", i, err)
		}
	}
	if took != 1 {
		t.Errorf("%d of %d takers took %s, want exactly 1", took, dirlockTakers, r.path)
	}
	if !dirlockIsDir(r.path) {
		t.Errorf("%s is not a folder after the race", r.path)
	}
}

// If the stale clear ran with no StaleAfter, or at or under its age, a live holder's lock would be
// removed and two takers would hold it; if it never ran, a killed holder's lock would block every
// later take; if a trailing slash put the .stale folder inside the lock, the lock could never be
// cleared: this goes red. Each take has no wait, so the stopped clock stays at the lock's age.
func TestTakeClearsOnlyALockPastItsStaleAge(t *testing.T) {
	cases := []struct {
		name       string
		ago, stale time.Duration
		takes      bool
	}{
		{"older than a minute is cleared", 61 * time.Second, time.Minute, true},
		{"older than a minute is cleared when named with a trailing slash", 61 * time.Second, time.Minute, true},
		{"exactly a minute is kept, as find -mmin +1 keeps it", time.Minute, time.Minute, false},
		{"younger than a minute is kept", 30 * time.Second, time.Minute, false},
		{"no stale age keeps even an old lock", time.Hour, 0, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := newDirlockRig(t)
			r.plant(t, c.ago)
			path := r.path
			if strings.Contains(c.name, "trailing slash") {
				path += "/"
			}
			err := Take(r.deps(), Lock{Path: path, StaleAfter: c.stale})
			if c.takes && err != nil {
				t.Errorf("Take over a lock %s old, stale after %s = %v, want nil", c.ago, c.stale, err)
			}
			if !c.takes && !errors.Is(err, ErrHeld) {
				t.Errorf("Take over a lock %s old, stale after %s = %v, want an error wrapping ErrHeld", c.ago, c.stale, err)
			}
			if !dirlockIsDir(r.path) {
				t.Errorf("%s is gone after Take; want it there, held by the old holder or by this take", r.path)
			}
		})
	}
}

// If Take gave up before its wait, a slow holder would fail a take that bash's loop would have
// made; if it never gave up, a start would hang on a lock that never goes; if its error left out the
// lock, the user could not tell which folder to remove: this goes red.
func TestTakeGivesUpAfterItsWaitNamingTheLock(t *testing.T) {
	r := newDirlockRig(t)
	r.plant(t, 0)
	wait := 2 * time.Second
	err := Take(r.deps(), Lock{Path: r.path, Wait: wait, StaleAfter: time.Minute})
	if !errors.Is(err, ErrHeld) || !strings.Contains(err.Error(), r.path) {
		t.Fatalf("Take over a held lock = %v, want an error wrapping ErrHeld that names %s", err, r.path)
	}
	if want := int(wait / Pause); r.naps != want || !r.now.Equal(dirlockAt.Add(wait)) {
		t.Errorf("Take slept %d times, to %v; want %d pauses of %s, to %v", r.naps, r.now, want, Pause, dirlockAt.Add(wait))
	}
}

// If Take waited out a mkdir that fails for a missing parent, a take under a removed .swarm would
// hang for its whole wait and then blame a holder that does not exist: this goes red.
func TestTakeUnderAMissingFolderFailsAtOnce(t *testing.T) {
	r := newDirlockRig(t)
	path := filepath.Join(filepath.Dir(r.path), "gone", "x.lock")
	if err := Take(r.deps(), Lock{Path: path, Wait: time.Second}); !errors.Is(err, fs.ErrNotExist) || r.naps != 0 {
		t.Errorf("Take under a missing folder = %v after %d pauses, want an error wrapping fs.ErrNotExist and none", err, r.naps)
	}
}

// If Release left the folder, the next take would wait out its whole wait; if it removed a folder
// that holds something, it would take what another put there: this goes red.
func TestReleaseRemovesOnlyAnEmptyLock(t *testing.T) {
	r := newDirlockRig(t)
	if err := Take(r.deps(), Lock{Path: r.path}); err != nil {
		t.Fatal(err)
	}
	if err := Release(store.Files{}, r.path); err != nil || dirlockIsDir(r.path) {
		t.Errorf("Release(%s) = %v; want nil and the folder gone", r.path, err)
	}
	r.plant(t, 0)
	if err := os.WriteFile(filepath.Join(r.path, "f"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Release(store.Files{}, r.path); err == nil || !dirlockIsDir(r.path) {
		t.Errorf("Release of a folder that holds a file = %v; want an error and the folder kept", err)
	}
}

// dirlockRaceStore is the real store with a hook run once, at its first Lstat of the lock: another
// taker acting between a take's first look at a stale lock and its removal.
type dirlockRaceStore struct {
	store.Files
	lock string
	hook func()
}

func (s *dirlockRaceStore) Lstat(path string) (fs.FileInfo, error) {
	info, err := s.Files.Lstat(path)
	if path == s.lock && s.hook != nil {
		h := s.hook
		s.hook = nil
		h()
	}
	return info, err
}

// If a take removed a lock it saw as stale without looking again under its .stale folder, it
// would remove the fresh lock another taker made after clearing the same stale one, and both
// would hold it: this goes red.
func TestTwoTakersOfOneStaleLockNeverBothHoldIt(t *testing.T) {
	r := newDirlockRig(t)
	r.plant(t, time.Hour)
	l := Lock{Path: r.path, StaleAfter: time.Minute}
	var other error
	st := &dirlockRaceStore{lock: r.path}
	st.hook = func() { other = Take(r.deps(), l) }
	d := r.deps()
	d.Store = st
	mine := Take(d, l)
	if other != nil || !errors.Is(mine, ErrHeld) {
		t.Errorf("of two takers of one stale lock, the other's Take = %v and this one's = %v; want nil and an error wrapping ErrHeld", other, mine)
	}
	if !dirlockIsDir(r.path) || dirlockIsDir(r.path+StaleSuffix) {
		t.Errorf("after both takes: lock there %v, %s there %v; want the other's lock kept and no %s left", dirlockIsDir(r.path), StaleSuffix, dirlockIsDir(r.path+StaleSuffix), StaleSuffix)
	}
}

// If a taker removed a .stale folder it did not make, it could remove one another taker had just
// made, and two stale clears would run at once; if the give-up error left out a .stale folder a
// killed taker left, the user could not tell what blocks the clear: this goes red.
func TestALeftStaleFolderIsKeptAndNamed(t *testing.T) {
	r := newDirlockRig(t)
	r.plant(t, time.Hour)
	guard := r.path + StaleSuffix
	if err := os.Mkdir(guard, 0o755); err != nil {
		t.Fatal(err)
	}
	when := dirlockAt.Add(-time.Hour)
	if err := os.Chtimes(guard, when, when); err != nil {
		t.Fatal(err)
	}
	err := Take(r.deps(), Lock{Path: r.path, Wait: time.Second, StaleAfter: time.Minute})
	if !errors.Is(err, ErrHeld) || !strings.Contains(err.Error(), guard) {
		t.Errorf("Take over a stale lock with a left %s folder = %v, want an error wrapping ErrHeld that names %s", StaleSuffix, err, guard)
	}
	if !dirlockIsDir(guard) || !dirlockIsDir(r.path) {
		t.Errorf("after the take: %s there %v, lock there %v; want both kept", guard, dirlockIsDir(guard), dirlockIsDir(r.path))
	}
}
