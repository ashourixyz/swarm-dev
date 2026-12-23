package main

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// If the entry stops reading the resume command from the frame's RESUME_DIR, prints anything but the id
// on stdout, or exits 0 for a file of another shape or none, a row goes red: bash's restart_session
// callers read its stdout and exit status. No run writes a file.
func TestRestartSessionPrintsTheID(t *testing.T) {
	dir := t.TempDir()
	for s, argv := range map[string]string{
		"good":  "python3\n-I\n" + dir + "/good.py\nclaude\n--resume\ns1\n--model\nsonnet\n",
		"other": "python3\n-I\n/elsewhere/other.py\nclaude\n--resume\ns1\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, s+".argv"), []byte(argv), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	env := append(handoff("", ""), "SWARMDEV_RESUME_DIR="+dir)
	for _, c := range []struct {
		session, stdout string
		code            int
	}{
		{"good", "s1\n", 0},
		{"other", "", restartSessionNone},
		{"gone", "", restartSessionNone},
	} {
		got := runFixture(t, env, "", "_restart-session", c.session)
		if got.code != c.code || got.stdout != c.stdout || got.stderr != "" || len(got.writes) != 0 {
			t.Errorf("_restart-session %s: code %d, stdout %q, stderr %q, writes %v; want %d, %q, no stderr",
				c.session, got.code, got.stdout, got.stderr, got.writes, c.code, c.stdout)
		}
	}
}

// If the entry runs with a wrong number of arguments, or with no RESUME_DIR in the frame, it must stop
// in one line with exitUsage rather than guess: dropping either check goes red.
func TestRestartSessionUsage(t *testing.T) {
	for _, args := range [][]string{{}, {"s1", "extra"}} {
		got := runFixture(t, handoff("", ""), "", append([]string{"_restart-session"}, args...)...)
		// Written out here, not taken from restart_session.go, so a change there goes red.
		want := "swarm: _restart-session takes <session>, and was given " + strconv.Itoa(len(args)) + " argument(s)\n"
		if got.code != exitUsage || got.stdout != "" || got.stderr != want {
			t.Errorf("_restart-session %q: code %d, stdout %q, stderr %q; want %d, nothing, %q",
				args, got.code, got.stdout, got.stderr, exitUsage, want)
		}
	}
	var env []string
	for _, e := range handoff("", "") {
		if !strings.HasPrefix(e, "SWARMDEV_RESUME_DIR=") {
			env = append(env, e)
		}
	}
	got := runFixture(t, env, "", "_restart-session", "s1")
	if got.code != exitUsage || got.stdout != "" || !strings.Contains(got.stderr, "SWARMDEV_RESUME_DIR is unset") {
		t.Errorf("_restart-session with no RESUME_DIR: code %d, stdout %q, stderr %q; want %d, nothing, the unset line",
			got.code, got.stdout, got.stderr, exitUsage)
	}
}
