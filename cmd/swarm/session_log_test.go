package main

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

// If the entry stops passing <projects> or <session> to SessionLog, passes an archive folder (so a
// copy under it would be found), or prints the answer without its line end, a row goes red. Each run
// exits 0 and writes no file, as the inline Python did not.
func TestSessionLogPrintsThePath(t *testing.T) {
	projects := filepath.Join(t.TempDir(), "pro[j]*s")
	live := filepath.Join(projects, "p", "s1.jsonl")
	for _, p := range []string{live, filepath.Join(projects, "q", "other.jsonl")} {
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("{}\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []struct {
		name, projects, session, want string
	}{
		{"a session under a folder named with [ and *", projects, "s1", live},
		{"a session with no log", projects, "s2", ""},
		{"no session", projects, "-", ""},
		{"a projects folder that is not there", filepath.Join(projects, "none"), "s1", ""},
	} {
		got := runFixture(t, handoff("", ""), "", "_session-log", c.projects, c.session)
		if got.code != 0 || got.stdout != c.want+"\n" || got.stderr != "" || len(got.writes) != 0 {
			t.Errorf("%s: _session-log %s %s: code %d, stdout %q, stderr %q, writes %v; want 0 and %q",
				c.name, c.projects, c.session, got.code, got.stdout, got.stderr, got.writes, c.want+"\n")
		}
	}
}

// If the entry runs with a wrong number of arguments, it must stop in one line with exitUsage rather
// than guess: dropping the check, or printing an answer in its place, goes red.
func TestSessionLogArgumentCount(t *testing.T) {
	for _, args := range [][]string{{}, {"/p"}, {"/p", "s1", "extra"}} {
		got := runFixture(t, handoff("", ""), "", append([]string{"_session-log"}, args...)...)
		// Written out here, not taken from session_log.go, so a change there goes red.
		want := "swarm: _session-log takes <projects> <session>, and was given " + strconv.Itoa(len(args)) + " argument(s)\n"
		if got.code != exitUsage || got.stdout != "" || got.stderr != want {
			t.Errorf("_session-log %q: code %d, stdout %q, stderr %q; want %d, nothing, %q",
				args, got.code, got.stdout, got.stderr, exitUsage, want)
		}
	}
}
