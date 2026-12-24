package main

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// The pids pidLockTestPS lists: a wait --lead, an upgrade and a process that is neither.
const (
	pidLockTestLead    = "4242"
	pidLockTestUpgrade = "4243"
	pidLockTestOther   = "4244"
)

// pidLockTestPS puts a ps on PATH whose process list (ps -A) names pidLockTestLead as a wait --lead,
// pidLockTestUpgrade as an upgrade and pidLockTestOther as neither, and fails any other read.
func pidLockTestPS(t *testing.T) {
	t.Helper()
	bin := t.TempDir()
	list := "  " + pidLockTestLead + " bash /x/bin/swarm.sh wait --lead 900\n " + pidLockTestUpgrade +
		" bash /x/bin/swarm.sh upgrade --foreground\n" + pidLockTestOther + " sleep 60\n"
	nextTestWrite(t, filepath.Join(bin, "ps"), "#!/bin/sh\n[ \"$*\" = \"-A -ww -o pid=,command=\" ] || exit 1\nprintf '%s' '"+list+"'\n")
	if err := os.Chmod(filepath.Join(bin, "ps"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
}

// pidLockTestRead is file's text, failing the test when it cannot be read.
func pidLockTestRead(t *testing.T, file string) string {
	t.Helper()
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// If take linked nothing, or left its temp file, no run would hold the pid file, or each would leave
// one behind; if a live holder's file were taken, two wait --leads would run; if a held lock and an
// error shared a code, upgrade would read a lock it cannot write as one held and exit 0: this goes
// red. A free file is taken with the line in it (0), a live wait --lead's is left (pidLockHeld), and a
// folder that cannot be written dies with 1 and `cannot write <tmp>`.
func TestPidLockTake(t *testing.T) {
	pidLockTestPS(t)
	dir := t.TempDir()
	file := filepath.Join(dir, "lead", "pid")
	tmp := file + "." + strconv.Itoa(os.Getpid())

	got := runFixture(t, lockFrame(dir), "", "_pid-lock", "take", file, "77", "lead")
	if got.code != 0 || got.stderr != "" {
		t.Errorf("take of a free file: code %d, stderr %q; want 0 and nothing", got.code, got.stderr)
	}
	if text := pidLockTestRead(t, file); text != "77\n" {
		t.Errorf("the taken file holds %q; want the line", text)
	}
	if _, err := os.Stat(tmp); !os.IsNotExist(err) {
		t.Errorf("stat %s = %v; want the temp file gone", tmp, err)
	}

	nextTestWrite(t, file, pidLockTestLead+"\n")
	got = runFixture(t, lockFrame(dir), "", "_pid-lock", "take", file, "78", "lead")
	if got.code != pidLockHeld || got.stderr != "" {
		t.Errorf("take of a live wait --lead's file: code %d, stderr %q; want %d and nothing", got.code, got.stderr, pidLockHeld)
	}
	if text := pidLockTestRead(t, file); text != pidLockTestLead+"\n" {
		t.Errorf("the live holder's file holds %q; want it left", text)
	}

	if os.Geteuid() == 0 {
		t.Skip("root writes into a folder whatever its mode")
	}
	locked := filepath.Join(dir, "locked")
	if err := os.Mkdir(locked, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(locked, 0o755) })
	want := "cannot write " + filepath.Join(locked, "upgrade.pid") + "." + strconv.Itoa(os.Getpid())
	got = runFixture(t, lockFrame(dir), "", "_pid-lock", "take", filepath.Join(locked, "upgrade.pid"), "1 - log", "upgrade")
	if got.code != 1 || got.stderr != "swarm: "+want+"\n" {
		t.Errorf("take in an unwritable folder: code %d, stderr %q; want 1 and %q", got.code, got.stderr, "swarm: "+want)
	}
	if die := pidLockTestRead(t, filepath.Join(dir, "die")); die != want+"\n" {
		t.Errorf("die file %q; want %q", die, want)
	}
}

// If holder printed a dead pid, wait --lead would signal a process that is not one; if it printed
// nothing for a live one, a newer run would never stop the older: this goes red. Each kind prints its
// live holder's line and nothing for a file whose pid runs something else or is gone, exiting 0.
func TestPidLockHolder(t *testing.T) {
	pidLockTestPS(t)
	dir := t.TempDir()
	lead, upgrade := filepath.Join(dir, "pid"), filepath.Join(dir, "upgrade.pid")
	for _, tc := range []struct {
		kind, file, text, want string
	}{
		{"lead", lead, pidLockTestLead + "\n", pidLockTestLead + "\n"},
		{"lead", lead, pidLockTestOther + "\n", ""},
		{"lead", lead, "9999\n", ""},
		{"upgrade", upgrade, pidLockTestUpgrade + " e1 /x/upgrade.log\n", "e1 pid " + pidLockTestUpgrade + ", log /x/upgrade.log\n"},
		{"upgrade", upgrade, pidLockTestLead + " - /x/upgrade.log\n", ""},
		{"upgrade", filepath.Join(dir, "none"), "", ""},
	} {
		if tc.text != "" {
			nextTestWrite(t, tc.file, tc.text)
		}
		got := runFixture(t, lockFrame(dir), "", "_pid-lock", "holder", tc.kind, tc.file)
		if got.code != 0 || got.stdout != tc.want {
			t.Errorf("%s holder of %q: code %d, printed %q; want 0 and %q", tc.kind, tc.text, got.code, got.stdout, tc.want)
		}
	}
}

// If the holder's ps read had no bound, a hung ps would hold wait --lead's take, and each of lead_gone's
// holder reads, for ever; if a read cut at its bound named a holder, a dead run's file could never be
// taken: this goes red. With ps hanging and the bound at 200 ms, holder prints nothing and exits 0
// within 5 s, and take takes the file, as bash's pid_lock does when lead_holder's ps is cut off.
func TestPidLockHungPs(t *testing.T) {
	bin := t.TempDir()
	nextTestWrite(t, filepath.Join(bin, "ps"), "#!/bin/sh\nexec sleep 30\n")
	if err := os.Chmod(filepath.Join(bin, "ps"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	old := pidLockPsBound
	pidLockPsBound = 200 * time.Millisecond
	t.Cleanup(func() { pidLockPsBound = old })
	dir := t.TempDir()
	file := filepath.Join(dir, "pid")
	nextTestWrite(t, file, pidLockTestLead+"\n")

	start := time.Now()
	got := runFixture(t, lockFrame(dir), "", "_pid-lock", "holder", "lead", file)
	if took := time.Since(start); got.code != 0 || got.stdout != "" || took > 5*time.Second {
		t.Errorf("holder under a hung ps: code %d, printed %q, took %v; want 0, nothing, within 5 s", got.code, got.stdout, took)
	}
	start = time.Now()
	got = runFixture(t, lockFrame(dir), "", "_pid-lock", "take", file, "77", "lead")
	if took := time.Since(start); got.code != 0 || took > 5*time.Second {
		t.Errorf("take under a hung ps: code %d, stderr %q, took %v; want 0 within 5 s", got.code, got.stderr, took)
	}
	if text := pidLockTestRead(t, file); text != "77\n" {
		t.Errorf("the file holds %q; want this take's line", text)
	}
}

// If a kind or a form it does not have ran, bash's pid_lock would read a typo as a held lock or a
// take: this goes red. Each exits exitUsage with one line.
func TestPidLockUsage(t *testing.T) {
	dir := t.TempDir()
	for _, args := range [][]string{
		{"take", filepath.Join(dir, "pid"), "1", "wait"},
		{"take", filepath.Join(dir, "pid"), "1"},
		{"holder", "lead"},
		{"release", "lead", filepath.Join(dir, "pid")},
		{},
	} {
		got := runFixture(t, lockFrame(dir), "", append([]string{"_pid-lock"}, args...)...)
		if got.code != exitUsage || !strings.Contains(got.stderr, pidLockUsage) {
			t.Errorf("args %q: code %d, stderr %q; want %d and the usage line", args, got.code, got.stderr, exitUsage)
		}
	}
}
