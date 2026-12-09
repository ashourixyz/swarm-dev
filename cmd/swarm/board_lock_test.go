package main

import (
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/boardlock"
)

// lockFrame is a frame as bash hands it over, for a project at dir with a die file there.
func lockFrame(dir string) []string {
	return []string{"PATH=/usr/bin", "SWARMDEV_HOME=" + dir, "SWARMDEV_PROJECT=" + dir, "SWARMDEV_BOARD=" + dir + "/docs",
		"SWARMDEV_DIE_FILE=" + filepath.Join(dir, "die"), "SWARMDEV_FIELDS_FILE="}
}

// If take held the lock for any pid but the one bash names (the binary's own exits at once, so the
// next writer would break every lock as stale), or release left the folder, the next write would
// break or wait on it wrongly: this goes red.
func TestBoardLockTakeHoldsForTheCallerAndReleaseLetsGo(t *testing.T) {
	dir := t.TempDir()
	lock := filepath.Join(dir, "s.lock")
	// pid 1 runs, and is neither this test's pid nor the binary's, so a take that held for its own pid
	// would show.
	holder, own := "1", strconv.Itoa(os.Getpid())
	got := runFixture(t, lockFrame(dir), "", "_board-lock", "take", lock, "10", holder, "reconcile")
	if got.code != 0 || got.stdout != "" || got.stderr != "" {
		t.Fatalf("take of a free lock: code %d, stdout %q, stderr %q; want 0 and nothing printed", got.code, got.stdout, got.stderr)
	}
	data, err := os.ReadFile(filepath.Join(lock, boardlock.HolderName))
	if f := strings.Fields(string(data)); err != nil || len(f) != 3 || f[0] != holder || f[2] != "reconcile" {
		t.Errorf("holder file %q, %v; want the pid bash named, %s, the time and the command", data, err, holder)
	}
	if got := runFixture(t, lockFrame(dir), "", "_board-lock", "release", lock, own); got.code != boardLockFailed || got.stderr == "" {
		t.Errorf("release by pid %s of pid %s's lock: code %d, stderr %q; want %d and why, the lock kept", own, holder, got.code, got.stderr, boardLockFailed)
	}
	if got := runFixture(t, lockFrame(dir), "", "_board-lock", "release", lock, holder); got.code != 0 || got.stderr != "" {
		t.Errorf("release: code %d, stderr %q; want 0 and nothing", got.code, got.stderr)
	}
	if _, err := os.Stat(lock); !os.IsNotExist(err) {
		t.Errorf("after release, stat %s = %v; want it gone", lock, err)
	}
}

// If a held lock exited 1, a binary that failed another way would read as a held lock in bash; if a
// stale one were broken with no events.tsv line and no stderr line, or with ones that left out the
// command that held it, nobody would know which writer had died holding it: this goes red.
func TestBoardLockSaysHeldAndLogsAStaleBreak(t *testing.T) {
	dir := t.TempDir()
	lock := filepath.Join(dir, "s.lock")
	if err := os.Mkdir(lock, 0o755); err != nil {
		t.Fatal(err)
	}
	holder := filepath.Join(lock, boardlock.HolderName)
	if err := os.WriteFile(holder, []byte(strconv.Itoa(os.Getpid())+" t\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := runFixture(t, lockFrame(dir), "", "_board-lock", "take", lock, "0", "1", ""); got.code != boardLockHeld || got.stderr != "" {
		t.Errorf("take of a lock a live pid holds: code %d, stderr %q; want %d and nothing, as bash says why", got.code, got.stderr, boardLockHeld)
	}
	gone := strconv.Itoa(math.MaxInt32)
	if err := os.WriteFile(holder, []byte(gone+" 2026-12-08T09:08:00Z wait --lead\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	got := runFixture(t, lockFrame(dir), "", "_board-lock", "take", lock, "0", "1", "")
	want := "swarm: board-lock: removed " + lock + ", left by pid " + gone + ", swarm.sh wait --lead, which no longer runs, and took it\n"
	if got.code != 0 || got.stderr != want {
		t.Errorf("take of a dead pid's lock: code %d, stderr %q; want 0 and %q", got.code, got.stderr, want)
	}
	// A breaker killed mid-break left its .clear: the stale lock stays, and the held take names the .clear.
	if err := os.WriteFile(holder, []byte(gone+" t\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(lock+boardlock.ClearSuffix), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(lock+boardlock.ClearSuffix, boardlock.OwnerName), []byte(gone+" t\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	left := runFixture(t, lockFrame(dir), "", "_board-lock", "take", lock, "0", "1", "")
	if left.code != boardLockHeld || !strings.Contains(left.stderr, lock+boardlock.ClearSuffix+" was left by pid "+gone+", which no longer runs") {
		t.Errorf("take of a stale lock behind a left .clear: code %d, stderr %q; want %d and a line naming the .clear", left.code, left.stderr, boardLockHeld)
	}
	events, _ := os.ReadFile(filepath.Join(dir, ".swarm", "events.tsv"))
	if cols := strings.Split(strings.TrimSuffix(string(events), "\n"), "\t"); len(cols) != 5 ||
		cols[1] != boardLockEvent || cols[2] != lock || cols[4] != "stale (pid "+gone+", swarm.sh wait --lead)" {
		t.Errorf("events.tsv = %q; want one board-lock line for %s, outcome stale (pid %s, swarm.sh wait --lead)", events, lock, gone)
	}
}

// If a failed release wrote the die file, a trap that ignores the failure (reconcile's) would still
// turn the command's outcome into this line; if bad arguments ran a take, bash calling it wrong would
// take or break a lock it never named: this goes red.
func TestBoardLockFailuresAndUsage(t *testing.T) {
	dir := t.TempDir()
	got := runFixture(t, lockFrame(dir), "", "_board-lock", "release", filepath.Join(dir, "gone.lock"), "1")
	if got.code != boardLockFailed || !strings.HasPrefix(got.stderr, "swarm: board-lock: cannot let go of ") || len(got.writes) != 0 {
		t.Errorf("release of a lock that is gone: code %d, stderr %q, writes %v; want %d, one line, no die file",
			got.code, got.stderr, got.writes, boardLockFailed)
	}
	for _, args := range [][]string{{}, {"take", "x", "1", "1"}, {"take", "x", "1s", "1", ""}, {"take", "x", "-1", "1", ""},
		{"take", "x", "99999999", "1", ""}, {"take", "x", "1", "0", ""}, {"take", "x", "1", "p1", ""}, {"take", "x", "1", "2147483648", ""},
		{"release", "x"}, {"release", "x", "0"}, {"hold", "x", "1"}} {
		got := runFixture(t, lockFrame(dir), "", append([]string{"_board-lock"}, args...)...)
		if got.code != exitUsage || strings.Count(got.stderr, "\n") != 1 {
			t.Errorf("_board-lock %v: code %d, stderr %q; want %d and one line", args, got.code, got.stderr, exitUsage)
		}
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 1 || entries[0].Name() != "die" {
		t.Errorf("after the refusals %s holds %v; want only the die file, and no lock taken", dir, entries)
	}
}
