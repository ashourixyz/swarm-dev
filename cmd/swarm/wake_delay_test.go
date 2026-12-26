package main

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/events"
)

// wakeDelayTestCall is a call on a project under t's temp dir.
func wakeDelayTestCall(t *testing.T) *call {
	t.Helper()
	proj := t.TempDir()
	if err := os.MkdirAll(proj+"/.swarm", 0o755); err != nil {
		t.Fatal(err)
	}
	f := frame{project: proj, agentsLog: proj + "/.swarm/agents.tsv", eventsLog: proj + "/.swarm/events.tsv",
		claudeProjects: proj + "/projects", sessionsDir: proj + "/sessions"}
	return &call{store: store.Files{}, stdout: &bytes.Buffer{}, stderr: &bytes.Buffer{}, frame: f}
}

// If the wait logged its hold under another event, reason or seconds, flow could not add the hold to
// the wait:busy wake it was for.
func TestBusyHeldLogsTheHold(t *testing.T) {
	t.Setenv("SWARM_FORBID_PROJECT", "")
	c := wakeDelayTestCall(t)
	w := &waitWire{c: c, log: events.New(c.store, c.frame.project, c.frame.home, c.stderr)}
	w.busyHeld("conduct-e", 120)
	data, err := os.ReadFile(c.frame.project + "/" + events.LogFile)
	if err != nil {
		t.Fatal(err)
	}
	cols := strings.Split(strings.TrimSuffix(string(data), "\n"), "\t")
	if len(cols) != 5 {
		t.Fatalf("events.tsv = %q, want one line of 5 columns", data)
	}
	if got := strings.Join(cols[1:3], " "); got != watchHeld+" conduct-e" {
		t.Errorf("event and target = %q, want %q", got, watchHeld+" conduct-e")
	}
	if want := watchHeldOK + events.Sep + "reason=wait:busy seconds=120"; !strings.HasPrefix(cols[4], want) {
		t.Errorf("outcome = %q, want it to start %q", cols[4], want)
	}
}
