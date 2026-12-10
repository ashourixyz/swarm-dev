package main

import (
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// turnStoppedRun runs the entry with args and gives its exit code, stdout and stderr.
func turnStoppedRun(runner iface.AgentRunner, args ...string) (int, string, string) {
	var out, errs strings.Builder
	c := &call{args: args, stdin: strings.NewReader(""), stdout: &out, stderr: &errs, store: store.Files{}}
	return turnStoppedCmd(c, runner), out.String(), errs.String()
}

// turnStoppedEnd is the assistant entry that ends a turn.
const turnStoppedEnd = `{"type":"assistant","message":{"content":[{"type":"text","text":"done"}],"stop_reason":"end_turn"}}`

// bash reads only the exit code. If the entry stops finding the session's log through agents.tsv, or
// reads a live task as stopped, or herdr's working as stopped, a conductor's wait --idle hangs on a
// stopped conductor or returns on a working one: a case goes red.
func TestTurnStopped(t *testing.T) {
	ended, endedDir := bgRunningProject(t, turnStoppedEnd)
	live, liveDir := bgRunningProject(t, bgRunningLaunch(5), turnStoppedEnd)
	tests := []struct {
		name   string
		agents string
		who    string
		dir    string
		status string
		held   bool
		want   int
	}{
		{"a turn over with no task, herdr done", ended, "r", endedDir, "done", true, 0},
		{"herdr idle reads as done", ended, "r", endedDir, "idle", true, 0},
		{"herdr working has not stopped", ended, "r", endedDir, "working", true, turnStoppedNo},
		{"a live task whose output file a process holds", live, "r", liveDir, "done", true, turnStoppedNo},
		{"a task whose output file no process holds has ended", live, "r", liveDir, "done", false, 0},
		{"an agent agents.tsv has no line for", ended, "x", endedDir, "done", true, turnStoppedNo},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			code, out, errs := turnStoppedRun(bgRunningHeld{held: tc.held}, tc.agents, tc.who, tc.dir, tc.status)
			if code != tc.want || out != "" || errs != "" {
				t.Fatalf("code %d, stdout %q, stderr %q; want %d and no output", code, out, errs, tc.want)
			}
		})
	}
	if code, _, errs := turnStoppedRun(bgRunningHeld{}, ended, "r"); code != exitUsage || !strings.Contains(errs, "_turn-stopped takes") {
		t.Errorf("2 arguments: code %d, stderr %q; want %d and the usage line", code, errs, exitUsage)
	}
}
