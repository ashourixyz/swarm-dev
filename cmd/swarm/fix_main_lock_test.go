package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// fixMainLockStore is the real store, which runs held after each try for the lock that finds it there.
type fixMainLockStore struct {
	store.Files
	lock string
	held func()
}

func (s fixMainLockStore) MakeDir(dir string) error {
	err := s.Files.MakeDir(dir)
	if dir == s.lock && err != nil {
		s.held()
	}
	return err
}

// If _fix-main or _clear-red-main went past a base's lock that a running process holds, or gave up on it, two
// runs would each judge the reds without the other's, and leave two stories for one red main, or none: this
// goes red.
func TestFixMainWaitsOnAHeldLock(t *testing.T) {
	w := fixMainTestSetup(t)
	lock := filepath.Join(w.proj, ".swarm", "fix-main.o-r-main.lock")
	// is fails the test unless the red's story is there when story says so, and events.tsv holds logged.
	is := func(when string, story bool, logged string) {
		t.Helper()
		if _, err := os.Stat(w.story); (err == nil) != story || w.logged(t) != logged {
			t.Errorf("%s: the story: %v, events.tsv %q; want the story %v and %q", when, err, w.logged(t), story, logged)
		}
	}
	// waits runs args while this process holds the lock, runs still at its second try for it, then frees it.
	waits := func(still func(), args ...string) {
		t.Helper()
		stateHeldLock(t, lock, os.Getpid(), "merge s")
		tries := 0
		code, out, errs := w.runOver(t, fixMainLockStore{lock: lock, held: func() {
			if tries++; tries == 2 {
				still()
				if err := os.RemoveAll(lock); err != nil {
					t.Error(err)
				}
			}
		}}, args...)
		if code != 0 || errs != "" || tries != 2 {
			t.Errorf("%s: exit %d after %d tries for the held lock, stdout %q, stderr %q; want 0 after 2", args[0], code, tries, out, errs)
		}
		w.noLock(t)
	}
	const red, green = "main-red " + fixMainTestRed, ", main-green " + fixMainTestGreen + ", fix-main fix-main-aaaaaaa"

	waits(func() { is("_fix-main while the lock is held", false, "") }, fixMainRunName, ".", "main", fixMainTestRed)
	is("_fix-main once it is freed", true, red)
	waits(func() { is("_clear-red-main while the lock is held", true, red) }, fixMainClearName, fixMainTestKey, fixMainTestGreen, "CI on main is green")
	is("_clear-red-main once it is freed", false, red+green)
}
