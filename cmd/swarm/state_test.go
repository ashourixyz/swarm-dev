package main

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/boardlock"
)

// stateProject is a project at a temp dir with lockFrame's board, holding story s with status blocked
// and kind code. It returns the dir, s's file, its state file and its lock.
func stateProject(t *testing.T) (dir, item, state, lock string) {
	t.Helper()
	dir = t.TempDir()
	item = filepath.Join(dir, "docs", "stories", "s.md")
	if err := os.MkdirAll(filepath.Dir(item), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(item, []byte("---\nstatus: blocked\nkind: code\n---\n# s\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	state = filepath.Join(dir, ".swarm", "board-state", "stories", "s")
	return dir, item, state, state + ".lock"
}

// stateRead is the state file's text, "" when it is not there.
func stateRead(t *testing.T, state string) string {
	t.Helper()
	b, err := os.ReadFile(state)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return string(b)
}

// stateHeldLock makes lock as a writer holding it leaves it: the folder and a holder file naming pid.
func stateHeldLock(t *testing.T, lock string, pid int, command string) {
	t.Helper()
	if err := os.MkdirAll(lock, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(lock, boardlock.HolderName), []byte(strconv.Itoa(pid)+" 2026-12-08T09:08:00Z "+command+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

// stateWatchStore is the real store, which runs at, once, as the state file's write starts: while
// _state-set holds the item's lock.
type stateWatchStore struct {
	store.Files
	state string
	at    func()
}

func (s *stateWatchStore) WriteAtomic(path string, data []byte) error {
	if path == s.state && s.at != nil {
		s.at()
		s.at = nil
	}
	return s.Files.WriteAtomic(path, data)
}

// If _state-set wrote with no lock, took it at another path, held it for a pid that does not run (bash's
// state_lock would break it as stale and write beside it) or let go before its write, bash's take of
// the item's lock would not be held off while it writes; if its holder file dropped the swarm.sh command
// bash hands over, a lock a killed write left would not say which command left it: this goes red.
func TestStateSetHoldsTheItemsLockForItselfWhileItWrites(t *testing.T) {
	dir, item, state, lock := stateProject(t)
	const callLine = "review s https://github.com/o/r/pull/1"
	t.Setenv(stateCallLineVar, callLine)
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
	if code := run(entries, []string{stateSetName, item, "status", "ready"}, c); code != 0 || stderr.Len() != 0 {
		t.Fatalf("_state-set: code %d, stderr %q; want 0 and nothing", code, stderr.String())
	}
	if f := strings.Fields(string(holder)); len(f) < 3 || f[0] != strconv.Itoa(os.Getpid()) || strings.Join(f[2:], " ") != callLine {
		t.Errorf("holder file during the write %q; want this process's pid %d, the time and %q", holder, os.Getpid(), callLine)
	}
	if takeCode != boardLockHeld || takeErr.Len() != 0 {
		t.Errorf("bash's take during the write: code %d, stderr %q; want %d (held) and nothing", takeCode, takeErr.String(), boardLockHeld)
	}
	if got, want := stateRead(t, state), "status: ready\nstatus@base: blocked\n"; got != want {
		t.Errorf("state file %q; want %q", got, want)
	}
	if _, err := os.Lstat(lock); !os.IsNotExist(err) {
		t.Errorf("after the write, lstat %s = %v; want the lock gone", lock, err)
	}
}

// If the holder's command were empty with no call line handed over (_state-set run by hand), a lock it
// left would name no command at all: this goes red.
func TestStateHolderCommandFallsBackToTheEntry(t *testing.T) {
	t.Setenv(stateCallLineVar, "")
	if got := stateHolderCommand(); got != stateSetName {
		t.Errorf("stateHolderCommand() with no %s = %q; want %q", stateCallLineVar, got, stateSetName)
	}
}

// If _state-set wrote through a lock a running writer holds, or broke it, it would lose that writer's
// keys; if it gave up with another text, bash's callers and tests that name the lock would not: this
// goes red.
func TestStateSetWaitsOnAHeldLockThenDiesNamingIt(t *testing.T) {
	dir, item, state, lock := stateProject(t)
	stateHeldLock(t, lock, os.Getpid(), "review s")
	t.Setenv(stateLockWaitVar, "0")
	got := runFixture(t, lockFrame(dir), "", stateSetName, item, "status", "ready")
	want := "swarm: board state: " + state + " is locked (" + lock + " is still there after 0s); if no swarm.sh is writing it, remove " + lock + " and run this again\n"
	if got.code != stateFailed || got.stderr != want {
		t.Errorf("_state-set on a held lock: code %d, stderr %q; want %d and %q", got.code, got.stderr, stateFailed, want)
	}
	if s := stateRead(t, state); s != "" {
		t.Errorf("state file %q; want none written", s)
	}
	if _, err := os.Stat(filepath.Join(lock, boardlock.HolderName)); err != nil {
		t.Errorf("the holder's lock: %v; want it kept", err)
	}
}

// If _state-set took its lock with no stale clear, a lock a killed writer left would stop every
// write to the item until a person removed it; if it broke one silently, nobody would know which
// writer died holding it: this goes red.
func TestStateSetBreaksALockADeadWriterLeftAndSaysSo(t *testing.T) {
	dir, item, state, lock := stateProject(t)
	gone := math.MaxInt32
	stateHeldLock(t, lock, gone, "review s")
	t.Setenv(stateLockWaitVar, "0")
	got := runFixture(t, lockFrame(dir), "", stateSetName, item, "status", "ready")
	want := "swarm: board-lock: removed " + lock + ", left by pid " + strconv.Itoa(gone) + ", swarm.sh review s, which no longer runs, and took it\n"
	if got.code != 0 || got.stderr != want {
		t.Errorf("_state-set on a dead writer's lock: code %d, stderr %q; want 0 and %q", got.code, got.stderr, want)
	}
	if s := stateRead(t, state); s != "status: ready\nstatus@base: blocked\n" {
		t.Errorf("state file %q; want status ready over blocked", s)
	}
	events, _ := os.ReadFile(filepath.Join(dir, ".swarm", "events.tsv"))
	if f := strings.Split(strings.TrimSuffix(string(events), "\n"), "\t"); len(f) != 5 || f[1] != boardLockEvent || f[2] != lock ||
		f[4] != "stale (pid "+strconv.Itoa(gone)+", swarm.sh review s)" {
		t.Errorf("events.tsv %q; want one board-lock line naming the lock and its dead holder", events)
	}
}

// If --fm stopped checking keys, set_fm would write a key no reader takes from state; if the check ran
// without it, state_set's callers that write other keys would fail; if a last key with no value were
// dropped, state_set's odd call would lose it: this goes red.
func TestStateSetChecksKeysOnlyWithFMAndGivesALastKeyNoValue(t *testing.T) {
	dir, item, state, _ := stateProject(t)
	got := runFixture(t, lockFrame(dir), "", stateSetName, stateFMFlag, item, "nokey", "x")
	if got.code != stateFailed || got.stderr != "swarm: set_fm: nokey is not in SET_FM_KEYS\n" || stateRead(t, state) != "" {
		t.Errorf("_state-set --fm with a key not in SET_FM_KEYS: code %d, stderr %q, state %q; want %d, set_fm's refusal and nothing written",
			got.code, got.stderr, stateRead(t, state), stateFailed)
	}
	got = runFixture(t, lockFrame(dir), "", stateSetName, item, "nokey", "x", "kind")
	if want := "nokey: x\nnokey@base:\nkind:\nkind@base: code\n"; got.code != 0 || got.stderr != "" || stateRead(t, state) != want {
		t.Errorf("_state-set with any key and a last key alone: code %d, stderr %q, state %q; want 0, nothing and %q", got.code, got.stderr, stateRead(t, state), want)
	}
	for _, args := range [][]string{{stateSetName}, {stateSetName, stateFMFlag}} {
		if got := runFixture(t, lockFrame(dir), "", args...); got.code != exitUsage || !strings.HasPrefix(got.stderr, "swarm: "+stateSetUsage) {
			t.Errorf("%q: code %d, stderr %q; want %d and the usage", args, got.code, got.stderr, exitUsage)
		}
	}
}

// If a bad SWARM_LOCK_WAIT were read as no wait, or as the default, a typo would change how long every
// write waits without a word: this goes red.
func TestStateSetRefusesABadLockWait(t *testing.T) {
	dir, item, state, lock := stateProject(t)
	t.Setenv(stateLockWaitVar, "1.5")
	got := runFixture(t, lockFrame(dir), "", stateSetName, item, "status", "ready")
	want := "swarm: _state-set: SWARM_LOCK_WAIT is a whole number of seconds up to 86400, not '1.5'\nswarm: board state: cannot take " + lock + "\n"
	if got.code != stateFailed || got.stderr != want || stateRead(t, state) != "" {
		t.Errorf("_state-set with SWARM_LOCK_WAIT=1.5: code %d, stderr %q; want %d, %q and nothing written", got.code, got.stderr, stateFailed, want)
	}
}

// If a failed write exited 0, or said only bash's line and not why, or kept the lock, a caller would
// carry on as if the key were set, or the next writer would wait on a lock nobody holds: this goes red.
func TestStateSetSaysWhyAWriteFailedAndLetsGo(t *testing.T) {
	dir, item, state, lock := stateProject(t)
	// A folder at the state file's path: the rename over it fails.
	if err := os.MkdirAll(filepath.Join(state, "x"), 0o755); err != nil {
		t.Fatal(err)
	}
	got := runFixture(t, lockFrame(dir), "", stateSetName, item, "status", "ready")
	lines := strings.Split(strings.TrimSuffix(got.stderr, "\n"), "\n")
	if got.code != stateFailed || len(lines) != 2 || !strings.HasPrefix(lines[0], "swarm: "+stateSetName+": rename ") ||
		lines[1] != "swarm: board state: cannot write "+state {
		t.Errorf("_state-set over a folder: code %d, stderr %q; want %d, the rename's error, then bash's die line", got.code, got.stderr, stateFailed)
	}
	if _, err := os.Lstat(lock); !os.IsNotExist(err) {
		t.Errorf("after the failed write, lstat %s = %v; want the lock gone", lock, err)
	}
}

// If _state-write took the item's lock, protected_record, which holds it, would wait on itself and
// die; if it read <pairs> otherwise than state_write's awk, the protected: line would differ: this goes
// red.
func TestStateWriteWritesUnderItsCallersLock(t *testing.T) {
	dir, item, state, lock := stateProject(t)
	stateHeldLock(t, lock, os.Getpid(), "merge u")
	if err := os.MkdirAll(filepath.Dir(state), 0o755); err != nil {
		t.Fatal(err)
	}
	got := runFixture(t, lockFrame(dir), "", stateWriteName, item, state, "protected\thttps://github.com/o/r/pull/1 abc 1 what\tnext\nno tab here\n")
	if want := "protected: https://github.com/o/r/pull/1 abc 1 what\tnext\nprotected@base:\n"; got.code != 0 || got.stderr != "" || stateRead(t, state) != want {
		t.Errorf("_state-write under a held lock: code %d, stderr %q, state %q; want 0, nothing and %q", got.code, got.stderr, stateRead(t, state), want)
	}
	if _, err := os.Stat(filepath.Join(lock, boardlock.HolderName)); err != nil {
		t.Errorf("the caller's lock: %v; want it kept", err)
	}
	if err := os.Remove(state); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(state, "x"), 0o755); err != nil {
		t.Fatal(err)
	}
	got = runFixture(t, lockFrame(dir), "", stateWriteName, item, state, "protected\tx\n")
	if got.code != stateFailed || strings.Count(got.stderr, "\n") != 1 || !strings.HasPrefix(got.stderr, "swarm: "+stateWriteName+": rename ") {
		t.Errorf("_state-write over a folder: code %d, stderr %q; want %d and one line, the rename's error", got.code, got.stderr, stateFailed)
	}
	if got := runFixture(t, lockFrame(dir), "", stateWriteName, item, state); got.code != exitUsage || !strings.HasPrefix(got.stderr, "swarm: "+stateWriteUsage) {
		t.Errorf("_state-write with two arguments: code %d, stderr %q; want %d and the usage", got.code, got.stderr, exitUsage)
	}
}
