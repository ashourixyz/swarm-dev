package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/pidlock"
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

// pidLockTestCall is a call whose store is the disk, for pidLockReads.
func pidLockTestCall() *call { return &call{store: store.Files{}} }

// If a holder read named a dead pid, wait --lead would signal a process that is not one; if it named
// nothing for a live one, a newer run would never stop the older, and status would miss a running
// upgrade: this goes red. Each kind gives its live holder's line over pidLockReads, and nothing for a
// file whose pid runs something else or is gone.
func TestPidLockHolder(t *testing.T) {
	pidLockTestPS(t)
	dir := t.TempDir()
	lead, upgrade := filepath.Join(dir, "pid"), filepath.Join(dir, "upgrade.pid")
	holders := map[string]pidlock.Holder{
		"lead":    func(d pidlock.Deps, file string) (string, error) { return pidlock.LeadHolder(d, file), nil },
		"upgrade": pidlock.UpgradeHolder,
	}
	for _, tc := range []struct {
		kind, file, text, want string
	}{
		{"lead", lead, pidLockTestLead + "\n", pidLockTestLead},
		{"lead", lead, pidLockTestOther + "\n", ""},
		{"lead", lead, "9999\n", ""},
		{"upgrade", upgrade, pidLockTestUpgrade + " e1 /x/upgrade.log\n", "e1 pid " + pidLockTestUpgrade + ", log /x/upgrade.log"},
		{"upgrade", upgrade, pidLockTestLead + " - /x/upgrade.log\n", ""},
		{"upgrade", filepath.Join(dir, "none"), "", ""},
	} {
		if tc.text != "" {
			nextTestWrite(t, tc.file, tc.text)
		}
		if got, err := holders[tc.kind](pidLockReads(pidLockTestCall()), tc.file); got != tc.want || err != nil {
			t.Errorf("%s holder of %q: %q, %v; want %q", tc.kind, tc.text, got, err, tc.want)
		}
	}
}

// If the holder's ps read had no bound, a hung ps would hold each holder read (wait --lead's take,
// status's Upgrade lines) for ever; if a read cut at its bound named a wait --lead, a dead run's file
// could never be taken; if it gave no error for an upgrade, a second upgrade would take a live one's pid
// file: this goes red. With ps hanging and the bound at 200 ms, each read names no holder within 5 s,
// and the upgrade's gives an error.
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
	file := filepath.Join(t.TempDir(), "pid")
	nextTestWrite(t, file, pidLockTestLead+"\n")

	start := time.Now()
	got := pidlock.LeadHolder(pidLockReads(pidLockTestCall()), file)
	if took := time.Since(start); got != "" || took > 5*time.Second {
		t.Errorf("holder under a hung ps: %q, took %v; want nothing within 5 s", got, took)
	}

	nextTestWrite(t, file, pidLockTestUpgrade+" - /x/upgrade.log\n")
	start = time.Now()
	got, err := pidlock.UpgradeHolder(pidLockReads(pidLockTestCall()), file)
	if took := time.Since(start); got != "" || err == nil || took > 5*time.Second {
		t.Errorf("upgrade holder under a hung ps: %q, %v, took %v; want an error within 5 s", got, err, took)
	}
}
