package main

import (
	"strings"
	"testing"
)

// _rule finding-rule takes the round cap and the findings log from the frame, and with the frame's
// CAP_ROUND unset or no whole number exits exitUsage with the accessor's line, printing nothing. A rule
// that is no Frame rule runs without it. If the entry reads the cap or the log from anywhere but the
// frame, or runs finding-rule on a missing cap, a check goes red.
func TestRuleReviewFrame(t *testing.T) {
	root := t.TempDir()
	env := []string{"SWARMDEV_HOME=" + root + "/plugin", "SWARMDEV_PROJECT=" + root, "SWARMDEV_BOARD=" + root + "/docs",
		"SWARMDEV_FINDINGS_LOG=" + root + "/.swarm/f.tsv", "SWARMDEV_PROJECT_BRIEF=" + root + "/brief.md"}
	got := runFixture(t, append(env, "SWARMDEV_CAP_ROUND=5"), "", "_rule", "finding-rule")
	for _, want := range []string{"(from review round 5)", root + "/.swarm/f.tsv 2>/dev/null"} {
		if got.code != 0 || got.stderr != "" || len(got.writes) != 0 || !strings.Contains(got.stdout, want) {
			t.Errorf("finding-rule: code %d, stderr %q, writes %v, stdout lacks %q:\n%s", got.code, got.stderr, got.writes, want, got.stdout)
		}
	}
	for _, c := range []struct{ name, capRound, stderr string }{
		{"CAP_ROUND unset", "", "swarm: _rule: SWARMDEV_CAP_ROUND is unset: bin/lib/binary.sh's binary_run sets it on every run, so run this entry through bin/swarm.sh\n"},
		{"CAP_ROUND no number", "SWARMDEV_CAP_ROUND=x", "swarm: _rule: SWARMDEV_CAP_ROUND is \"x\", not a whole number: bin/lib/binary.sh's binary_run hands it over as bash holds it\n"},
	} {
		e := env
		if c.capRound != "" {
			e = append(env, c.capRound)
		}
		got := runFixture(t, e, "", "_rule", "finding-rule")
		if got.code != exitUsage || got.stdout != "" || got.stderr != c.stderr || len(got.writes) != 0 {
			t.Errorf("%s: code %d, stdout %q, stderr %q, writes %v; want %d, nothing, %q and no write",
				c.name, got.code, got.stdout, got.stderr, got.writes, exitUsage, c.stderr)
		}
	}
	got = runFixture(t, env, "", "_rule", "dropped-lines-cmd", "https://github.com/o/r/pull/7", "h", "main")
	if want := "SWARM_PROJECT=" + root + " " + root + "/plugin/bin/swarm.sh dropped-lines o/r 7 h main"; got.code != 0 || got.stdout != want {
		t.Errorf("dropped-lines-cmd with no CAP_ROUND: code %d, stdout %q; want 0, %q", got.code, got.stdout, want)
	}
}
