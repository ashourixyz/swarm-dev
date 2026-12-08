package main

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

// If the entry stops passing <projects> or <session> to SessionLog, stops asking Ended of the log it
// found, or exits 0 for a session with no log, a row goes red. Each run prints nothing and writes no
// file, as log_turn_over.py did not.
func TestTurnOverExitCode(t *testing.T) {
	projects := filepath.Join(t.TempDir(), "projects")
	for session, entry := range map[string]string{
		"ended": `{"type":"assistant","message":{"model":"m","stop_reason":"end_turn"}}`,
		"busy":  `{"type":"assistant","message":{"model":"m","stop_reason":"tool_use"}}`,
	} {
		p := filepath.Join(projects, "p", session+".jsonl")
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(entry+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []struct {
		name, projects, session string
		want                    int
	}{
		{"a log that ended its turn", projects, "ended", 0},
		{"a log mid-turn", projects, "busy", exitBusy},
		{"a session with no log", projects, "none", exitBusy},
		{"no session", projects, "-", exitBusy},
		{"a projects folder that is not there", filepath.Join(projects, "gone"), "ended", exitBusy},
	} {
		got := runFixture(t, handoff("", ""), "", "_turn-over", c.projects, c.session)
		if got.code != c.want || got.stdout != "" || got.stderr != "" || len(got.writes) != 0 {
			t.Errorf("%s: _turn-over %s %s: code %d, stdout %q, stderr %q, writes %v; want %d and nothing",
				c.name, c.projects, c.session, got.code, got.stdout, got.stderr, got.writes, c.want)
		}
	}
}

// If the entry runs with a wrong number of arguments, it must stop in one line with exitUsage rather
// than read a turn as over or busy: dropping the check goes red.
func TestTurnOverArgumentCount(t *testing.T) {
	for _, args := range [][]string{{}, {"/p"}, {"/p", "s1", "extra"}} {
		got := runFixture(t, handoff("", ""), "", append([]string{"_turn-over"}, args...)...)
		// Written out here, not taken from turn_over.go, so a change there goes red.
		want := "swarm: _turn-over takes <projects> <session>, and was given " + strconv.Itoa(len(args)) + " argument(s)\n"
		if got.code != exitUsage || got.stdout != "" || got.stderr != want {
			t.Errorf("_turn-over %q: code %d, stdout %q, stderr %q; want %d, nothing, %q",
				args, got.code, got.stdout, got.stderr, exitUsage, want)
		}
	}
}
