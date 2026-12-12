package main

import (
	"strconv"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/guard"
)

// killCheckHookRefused is the exit the hook refuses on, hooks/merge-guard.sh's KILL_REFUSED: written out
// here, so a change to killCheckRefused alone goes red.
const killCheckHookRefused = 3

// If _kill-check stops printing the form and the reason, or exits anything but the hook's
// KILL_REFUSED on a refusal, the hook lets the STOP through; if it prints or fails on a pass, or takes
// a session it does not know, the hook's reading goes wrong: this goes red. It runs with no frame, as
// the hook runs it.
func TestKillCheck(t *testing.T) {
	for _, session := range []string{killCheckLead, killCheckAgent} {
		got := runFixture(t, nil, "", "_kill-check", session, "kill", "-STOP", "1234")
		form, reason, _ := strings.Cut(strings.TrimSuffix(got.stdout, "\n"), "\n")
		if got.code != killCheckHookRefused || form != guard.StopFormSignal || !strings.Contains(reason, "swarm.sh hold --lead") ||
			!strings.Contains(reason, "swarm.sh close") || got.stderr != "" || len(got.writes) != 0 {
			t.Errorf("_kill-check %s kill -STOP 1234: code %d, stdout %q, stderr %q, writes %q; want %d, the stop signal form and a reason naming hold --lead and close",
				session, got.code, got.stdout, got.stderr, got.writes, killCheckHookRefused)
		}
		got = runFixture(t, nil, "", "_kill-check", session, "kill", "-CONT", "1234")
		if got.code != 0 || got.stdout != "" || got.stderr != "" {
			t.Errorf("_kill-check %s kill -CONT 1234: code %d, stdout %q, stderr %q; want 0 and nothing", session, got.code, got.stdout, got.stderr)
		}
	}
	for _, n := range signalsStopNumbers {
		got := runFixture(t, nil, "", "_kill-check", killCheckLead, "kill", "-"+strconv.Itoa(n), "1234")
		if form, _, _ := strings.Cut(got.stdout, "\n"); got.code != killCheckHookRefused || form != guard.StopFormSignal {
			t.Errorf("_kill-check lead kill -%d 1234: code %d, stdout %q; want %d and the stop signal form", n, got.code, got.stdout, killCheckHookRefused)
		}
	}
	got := runFixture(t, nil, "", "_kill-check", killCheckAgent, "pkill", "-f", "sleep")
	if form, _, _ := strings.Cut(got.stdout, "\n"); got.code != killCheckHookRefused || form != guard.StopFormPattern {
		t.Errorf("_kill-check agent pkill -f sleep: code %d, stdout %q; want %d and the pattern-kill form", got.code, got.stdout, killCheckHookRefused)
	}
	if got := runFixture(t, nil, "", "_kill-check", killCheckLead); got.code != 0 || got.stdout != "" {
		t.Errorf("_kill-check lead with no words: code %d, stdout %q; want 0 and nothing", got.code, got.stdout)
	}
	for _, args := range [][]string{nil, {"user", "kill", "-STOP", "1"}} {
		got := runFixture(t, nil, "", append([]string{"_kill-check"}, args...)...)
		if got.code != exitUsage || !strings.Contains(got.stderr, killCheckUsage) || got.stdout != "" {
			t.Errorf("_kill-check %q: code %d, stdout %q, stderr %q; want %d and the usage line", args, got.code, got.stdout, got.stderr, exitUsage)
		}
	}
}
