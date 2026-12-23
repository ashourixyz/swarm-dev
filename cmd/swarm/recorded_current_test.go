package main

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// If the entry stops reading the frame's AGENTS_LOG or RESUME_DIR, prints anything but the current
// session on stdout, prints a line where none is recorded, or exits other than 0, a row goes red: bash's
// recorded_current callers read its stdout. No run writes a file.
func TestRecordedCurrentPrintsTheSession(t *testing.T) {
	dir := t.TempDir()
	log := filepath.Join(dir, "agents.tsv")
	for path, data := range map[string]string{
		log: "2026-12-01\tbuild\tb-clear\tclaude\topus\thigh\ts0\n" +
			"2026-12-01\tbuild\tb-gone\tclaude\topus\thigh\ts3\n",
		filepath.Join(dir, "s0.argv"): "python3\n-I\n" + dir + "/s0.py\nclaude\n--resume\ns1\n",
	} {
		if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	var env []string
	for _, e := range handoff("", "") {
		if !strings.HasPrefix(e, "SWARMDEV_RESUME_DIR=") && !strings.HasPrefix(e, "SWARMDEV_AGENTS_LOG=") {
			env = append(env, e)
		}
	}
	env = append(env, "SWARMDEV_RESUME_DIR="+dir, "SWARMDEV_AGENTS_LOG="+log)
	for _, c := range []struct{ name, stdout string }{
		{"b-clear", "s1\n"},
		{"b-gone", "s3\n"},
		{"b-missing", ""},
	} {
		got := runFixture(t, env, "", "_recorded-current", c.name)
		if got.code != 0 || got.stdout != c.stdout || got.stderr != "" || len(got.writes) != 0 {
			t.Errorf("_recorded-current %s: code %d, stdout %q, stderr %q, writes %v; want 0, %q, no stderr",
				c.name, got.code, got.stdout, got.stderr, got.writes, c.stdout)
		}
	}
}

// If the entry runs with a wrong number of arguments, or with no RESUME_DIR in the frame, it must stop
// in one line with exitUsage rather than guess: dropping either check goes red.
func TestRecordedCurrentUsage(t *testing.T) {
	for _, args := range [][]string{{}, {"b", "extra"}} {
		got := runFixture(t, handoff("", ""), "", append([]string{"_recorded-current"}, args...)...)
		// Written out here, not taken from recorded_current.go, so a change there goes red.
		want := "swarm: _recorded-current takes <name>, and was given " + strconv.Itoa(len(args)) + " argument(s)\n"
		if got.code != exitUsage || got.stdout != "" || got.stderr != want {
			t.Errorf("_recorded-current %q: code %d, stdout %q, stderr %q; want %d, nothing, %q",
				args, got.code, got.stdout, got.stderr, exitUsage, want)
		}
	}
	var env []string
	for _, e := range handoff("", "") {
		if !strings.HasPrefix(e, "SWARMDEV_RESUME_DIR=") {
			env = append(env, e)
		}
	}
	got := runFixture(t, env, "", "_recorded-current", "b")
	if got.code != exitUsage || got.stdout != "" || !strings.Contains(got.stderr, "SWARMDEV_RESUME_DIR is unset") {
		t.Errorf("_recorded-current with no RESUME_DIR: code %d, stdout %q, stderr %q; want %d, nothing, the unset line",
			got.code, got.stdout, got.stderr, exitUsage)
	}
}
