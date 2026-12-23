package main

import (
	"testing"
	"time"
)

// restart refuses outside a herdr pane before it counts its arguments, as require_herdr ran first in
// its arm, and then anything but one slug; _restart-check, upgrade_one's, needs no herdr pane but one
// slug. Each says one line, writes nothing and exits as bash's arm did. Dropping a check, or swapping
// the first two, goes red.
func TestRestartRefusesBeforeAnyRead(t *testing.T) {
	herdr := append(handoff("", ""), "HERDR_ENV=1")
	// Written out here, not taken from restart.go, so a change there goes red.
	noHerdr := "swarm: not running inside a herdr pane (HERDR_ENV != 1)\n"
	oneSlug := "swarm: restart: takes one slug (swarm.sh restart <slug>)\n"
	for _, c := range []struct {
		name    string
		environ []string
		args    []string
		code    int
		stderr  string
	}{
		{"restart outside herdr", handoff("", ""), []string{"restart", "s1"}, 1, noHerdr},
		{"restart outside herdr, no slug", handoff("", ""), []string{"restart"}, 1, noHerdr},
		{"restart, no slug", herdr, []string{"restart"}, 1, oneSlug},
		{"restart, two slugs", herdr, []string{"restart", "s1", "s2"}, 1, oneSlug},
		{"_restart-check, no slug", handoff("", ""), []string{"_restart-check"}, exitUsage,
			"swarm: _restart-check takes <slug>, and was given 0 argument(s)\n"},
		{"_restart-check, two slugs", handoff("", ""), []string{"_restart-check", "s1", "s2"}, exitUsage,
			"swarm: _restart-check takes <slug>, and was given 2 argument(s)\n"},
	} {
		got := runFixture(t, c.environ, "", c.args...)
		if got.code != c.code || got.stdout != "" || got.stderr != c.stderr || len(got.writes) != 0 {
			t.Errorf("%s: code %d, stdout %q, stderr %q, writes %v; want %d, nothing, %q, none",
				c.name, got.code, got.stdout, got.stderr, got.writes, c.code, c.stderr)
		}
	}
}

// The read wait bounds herdr's list and the PR read as within bounds them: its seconds, a fraction too,
// and never under a second, a wait that is no number included. A bound taken as whole seconds, or one
// left under a second, goes red.
func TestRestartBound(t *testing.T) {
	for wait, want := range map[string]time.Duration{
		"30": 30 * time.Second, "1.5": 1500 * time.Millisecond, "1": time.Second,
		"0.2": time.Second, "0": time.Second, "-4": time.Second, "soon": time.Second, "": time.Second,
	} {
		if got := restartBound(wait); got != want {
			t.Errorf("restartBound(%q) = %v; want %v", wait, got, want)
		}
	}
}
