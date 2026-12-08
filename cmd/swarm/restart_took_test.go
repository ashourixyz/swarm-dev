package main

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

// If the entry stops finding the log under <projects> by <session>, exits 0 for a log with no prompt,
// or prints on stdout, a row goes red: bash's restart_took reads only its exit status. No run writes a
// file.
func TestRestartTookExitsOnThePrompt(t *testing.T) {
	projects := t.TempDir()
	logs := map[string]string{
		"took":  `{"type":"user","message":{"content":"Implement the story."}}`,
		"none":  `{"type":"summary","summary":"none"}`,
		"raise": `{"type":"user","message":"text"}`,
	}
	for s, l := range logs {
		p := filepath.Join(projects, "p", s+".jsonl")
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(l+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []struct {
		session  string
		code     int
		noStderr bool
	}{
		{"took", 0, true},
		{"none", 1, true},
		{"gone", 1, true},
		{"-", 1, true},
		{"raise", 1, false},
	} {
		got := runFixture(t, handoff("", ""), "", "_restart-took", projects, c.session)
		if got.code != c.code || got.stdout != "" || (got.stderr == "") != c.noStderr || len(got.writes) != 0 {
			t.Errorf("_restart-took %s: code %d, stdout %q, stderr %q, writes %v; want %d, nothing on stdout, stderr empty %v",
				c.session, got.code, got.stdout, got.stderr, got.writes, c.code, c.noStderr)
		}
	}
}

// If the entry runs with a wrong number of arguments, it must stop in one line with exitUsage rather
// than guess: dropping the check goes red.
func TestRestartTookArgumentCount(t *testing.T) {
	for _, args := range [][]string{{}, {"/p"}, {"/p", "s1", "extra"}} {
		got := runFixture(t, handoff("", ""), "", append([]string{"_restart-took"}, args...)...)
		// Written out here, not taken from restart_took.go, so a change there goes red.
		want := "swarm: _restart-took takes <projects> <session>, and was given " + strconv.Itoa(len(args)) + " argument(s)\n"
		if got.code != exitUsage || got.stdout != "" || got.stderr != want {
			t.Errorf("_restart-took %q: code %d, stdout %q, stderr %q; want %d, nothing, %q",
				args, got.code, got.stdout, got.stderr, exitUsage, want)
		}
	}
}
