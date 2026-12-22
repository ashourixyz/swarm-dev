package main

import (
	"strings"
	"testing"
)

// _rule conduct-brief <epic> <inbox> prints the conductor's brief with the round cap, CLAUDE_PROJECTS and
// the project brief taken from the frame, and the settings from the frame's SWARMDEV_CFG_ words. With
// PROJECT_BRIEF unset it exits exitUsage with the accessor's line, printing nothing. If the entry reads
// any of them from anywhere but the frame, or prints a brief without them, a check goes red.
func TestRuleConductFrame(t *testing.T) {
	root := t.TempDir()
	env := []string{"SWARMDEV_HOME=" + root + "/plugin", "SWARMDEV_PROJECT=" + root, "SWARMDEV_BOARD=" + root + "/docs",
		"SWARMDEV_CAP_ROUND=4", "SWARMDEV_CLAUDE_PROJECTS=/cp", "SWARMDEV_CFG_goal=3", "SWARMDEV_CFG_max_load=off"}
	args := []string{"_rule", "conduct-brief", "e", root + "/.swarm/inbox/conduct-e"}
	got := runFixture(t, append(env, "SWARMDEV_PROJECT_BRIEF="+root+"/brief.md"), "", args...)
	missing := "swarm: " + root + "/plugin/rules.md is missing, so this brief carries none of swarm-dev's rules\n"
	for _, want := range []string{
		"You are the conductor for the epic " + root + "/docs/epics/e.md. Read AGENTS.md (and STATUS.md if there\n",
		"(held back by the round cap, from review round\n4, or by demote_kinds before it)",
		"transcript is `/cp/*/<session>.jsonl`",
		"in " + root + "/.swarm/inbox/conduct-e.md. After each\n",
	} {
		if got.code != 0 || got.stderr != missing || len(got.writes) != 0 || !strings.Contains(got.stdout, want) {
			t.Errorf("conduct-brief: code %d, stderr %q, writes %v, stdout lacks %q", got.code, got.stderr, got.writes, want)
		}
	}
	got = runFixture(t, env, "", args...)
	want := "swarm: _rule: SWARMDEV_PROJECT_BRIEF is unset: bin/lib/binary.sh's binary_run sets it on every run, so run this entry through bin/swarm.sh\n"
	if got.code != exitUsage || got.stdout != "" || got.stderr != want || len(got.writes) != 0 {
		t.Errorf("PROJECT_BRIEF unset: code %d, stdout %q, stderr %q, writes %v; want %d, nothing, %q and no write",
			got.code, got.stdout, got.stderr, got.writes, exitUsage, want)
	}
}
