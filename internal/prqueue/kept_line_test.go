package prqueue

import (
	"os"
	"strings"
	"testing"
)

// This file is no kept_arm_test.go: Go builds a name that ends _arm for 32-bit ARM alone.

// commands/swarm.md's arm for a kept: line leaves the PR to one review agent. If it started a second one,
// stopped waiting on it, took a file that says head moved: or stopped: for a pass, reviewed several PRs
// on heads it had not read again, or told findings or merged beside the agent, this goes red.
func TestKeptLine(t *testing.T) {
	data, err := os.ReadFile("../../commands/swarm.md")
	if err != nil {
		t.Fatal(err)
	}
	_, arm, _ := strings.Cut(strings.Join(strings.Fields(string(data)), " "), "`kept: <slug> <PR URL>... (not reviewed)` line")
	arm, _, ok := strings.Cut(arm, "Run `swarm.sh close <slug> --drop`")
	if !ok {
		t.Fatal("commands/swarm.md has no kept: arm that ends at its close --drop")
	}
	at := 0
	for _, want := range []string{
		"Then run `swarm.sh review-agent <slug> <PR URL>` for the line's first PR, unless `review-<slug>` is already open on it, and wait on it with `swarm.sh wait review-<slug>` in the background.",
		"While it is open, never triage its review file, tell the builder findings or merge the PR yourself",
		"When the wait returns with no review file and printed `busy`, it ran its 60 minutes while the agent works: wait again.",
		"When it returns with no review file any other way",
		"check the board first",
		"Once the file is there, read it before the board. If it has a `head moved:` line, the PR has a head nobody reviewed and the agent stopped: once the worktree is at the PR's head, start `swarm.sh review-agent <slug> <PR URL>` again",
		"If the file has a `stopped:` line",
		"Otherwise the file is a pass. If the story is in review with no `kept:` line",
		"Once every PR has passed, read each PR's head again (`gh pr view <PR URL> --json headRefOid --jq .headRefOid`) and compare it with the head noted for it: a PR whose head moved since has had no review, so start the review agent on it again.",
		"Only when every PR's head is still the one that passed, run `swarm.sh review <slug>` with every PR URL on the line",
	} {
		i := strings.Index(arm[at:], want)
		if i < 0 {
			t.Fatalf("the kept: arm lacks %q after what comes before it:\n%s", want, arm)
		}
		at += i + len(want)
	}
	// The lead merges only on the path of several PRs, once each one's agent has stopped.
	single, _, _ := strings.Cut(arm, "Once every PR has passed")
	if strings.Contains(arm, "tell <slug> findings") || strings.Contains(single, "swarm.sh merge") {
		t.Errorf("the kept: arm tells findings or merges beside the review agent:\n%s", arm)
	}
}
