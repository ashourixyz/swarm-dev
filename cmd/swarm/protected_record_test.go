package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/boardlock"
)

// protectedRecordURL is the PR the record's tests hold.
const protectedRecordURL = "https://github.com/o/r/pull/7"

// If protectedRecord wrote with no lock, took it at another path or for a pid that does not run (bash's
// state_lock would break it as stale and write beside it), or let go before its write, bash's take of
// the item's lock would not be held off while it writes; if its time were not the clock's epoch second,
// wait --lead's stale check would misread the hold: this goes red.
func TestProtectedRecordHoldsTheItemsLockWhileItWrites(t *testing.T) {
	dir, item, state, lock := stateProject(t)
	var holder []byte
	var takeCode int
	var takeErr bytes.Buffer
	st := &stateWatchStore{state: state, at: func() {
		holder, _ = os.ReadFile(filepath.Join(lock, boardlock.HolderName))
		// bash's state_lock, as it runs: _board-lock take for its own swarm.sh, waiting 0 s.
		bash := &call{stdin: strings.NewReader(""), stdout: &bytes.Buffer{}, stderr: &takeErr, frame: readFrame(lockFrame(dir)), store: store.Files{}}
		takeCode = run(entries, []string{"_board-lock", "take", lock, "0", "1", "review s"}, bash)
	}}
	var stderr bytes.Buffer
	c := &call{stdin: strings.NewReader(""), stdout: &bytes.Buffer{}, stderr: &stderr, frame: readFrame(lockFrame(dir)), store: st}
	before := time.Now().Unix()
	if err := c.protectedRecord(item, protectedRecordURL, "abc1234", "hooks/merge-guard.sh"); err != nil || stderr.Len() != 0 {
		t.Fatalf("protectedRecord = %v, stderr %q; want nil and nothing", err, stderr.String())
	}
	after := time.Now().Unix()
	if f := strings.Fields(string(holder)); len(f) < 1 || f[0] != strconv.Itoa(os.Getpid()) {
		t.Errorf("holder file during the write %q; want this process's pid %d", holder, os.Getpid())
	}
	if takeCode != boardLockHeld || takeErr.Len() != 0 {
		t.Errorf("bash's take during the write: code %d, stderr %q; want %d (held) and nothing", takeCode, takeErr.String(), boardLockHeld)
	}
	got := stateRead(t, state)
	entry, ok := strings.CutPrefix(got, "protected: "+protectedRecordURL+" abc1234 ")
	when, what, _ := strings.Cut(entry, " ")
	secs, err := strconv.ParseInt(when, 10, 64)
	if !ok || err != nil || secs < before || secs > after || what != "hooks/merge-guard.sh\nprotected@base:\n" {
		t.Errorf("state file %q; want the PR's entry at an epoch second from %d to %d, then protected@base:", got, before, after)
	}
	if _, err := os.Lstat(lock); !os.IsNotExist(err) {
		t.Errorf("after the write, lstat %s = %v; want the lock gone", lock, err)
	}
}

// If protectedRecord wrote through a lock a running writer holds, or broke it, it would lose that
// writer's keys; if it gave up with another text, merge's warning would not name the lock: this goes red.
func TestProtectedRecordWaitsOnAHeldLockThenFailsNamingIt(t *testing.T) {
	dir, item, state, lock := stateProject(t)
	stateHeldLock(t, lock, os.Getpid(), "review s")
	t.Setenv(stateLockWaitVar, "0")
	c := &call{stdin: strings.NewReader(""), stdout: &bytes.Buffer{}, stderr: &bytes.Buffer{}, frame: readFrame(lockFrame(dir)), store: store.Files{}}
	err := c.protectedRecord(item, protectedRecordURL, "abc1234", "hooks/")
	want := "board state: " + state + " is locked (" + lock + " is still there after 0s); if no swarm.sh is writing it, remove " + lock + " and run this again"
	if err == nil || err.Error() != want {
		t.Errorf("protectedRecord on a held lock = %v; want %q", err, want)
	}
	if s := stateRead(t, state); s != "" {
		t.Errorf("state file %q; want none written", s)
	}
	if _, err := os.Stat(filepath.Join(lock, boardlock.HolderName)); err != nil {
		t.Errorf("the holder's lock: %v; want it kept", err)
	}
}

// If protectedRecord refused with set_fm's name, or wrote beside a file that is not on the board, merge's
// warning would name the wrong step: this goes red.
func TestProtectedRecordRefusesAnItemNotOnTheBoard(t *testing.T) {
	dir, _, _, _ := stateProject(t)
	hld := filepath.Join(dir, "docs", "hld", "h.md")
	if err := os.MkdirAll(filepath.Dir(hld), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(hld, []byte("---\nstatus: agreed\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	c := &call{stdin: strings.NewReader(""), stdout: &bytes.Buffer{}, stderr: &bytes.Buffer{}, frame: readFrame(lockFrame(dir)), store: store.Files{}}
	err := c.protectedRecord(hld, protectedRecordURL, "abc1234", "hooks/")
	if want := "protected_record: " + hld + " is not a story or epic in " + dir + "/docs"; err == nil || err.Error() != want {
		t.Errorf("protectedRecord of an HLD = %v; want %q", err, want)
	}
	if _, err := os.Stat(filepath.Join(dir, ".swarm")); !os.IsNotExist(err) {
		t.Errorf("stat .swarm = %v; want nothing made", err)
	}
}
