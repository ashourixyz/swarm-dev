package main

import (
	"context"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// reviewAheadOld is the head gh still reports right after a push, and reviewAheadNew the pushed head.
var reviewAheadOld, reviewAheadNew = strings.Repeat("a", 40), strings.Repeat("b", 40)

// reviewAheadHost is gh whose first read of the PR's head gives the old one, and each later read the new.
type reviewAheadHost struct{ reads *int }

func (h reviewAheadHost) Run(_ context.Context, args ...string) iface.GhResult {
	if !slices.Contains(args, "headRefOid,changedFiles") {
		return iface.GhResult{Exit: 1}
	}
	*h.reads++
	if *h.reads == 1 {
		return iface.GhResult{Stdout: []byte(reviewAheadOld + " 1\n")}
	}
	return iface.GhResult{Stdout: []byte(reviewAheadNew + " 1\n")}
}

// reviewAheadRepo is a clean worktree at the new head, one commit past the old, which origin's story
// branch holds.
type reviewAheadRepo struct{ iface.Repo }

func (reviewAheadRepo) Run(c iface.GitCall) (iface.GitResult, error) {
	switch args := strings.Join(c.Args, " "); args {
	case "remote get-url origin":
		return iface.GitResult{Stdout: "https://github.com/o/r.git\n"}, nil
	case "rev-parse HEAD":
		return iface.GitResult{Stdout: reviewAheadNew + "\n"}, nil
	case "ls-remote origin refs/heads/story/s":
		return iface.GitResult{Stdout: reviewAheadNew + "\trefs/heads/story/s\n"}, nil
	case "merge-base --is-ancestor " + reviewAheadOld + " " + reviewAheadNew, "status --porcelain", "cat-file -e " + reviewAheadOld + "^{commit}":
		return iface.GitResult{}, nil
	}
	return iface.GitResult{Code: 1}, nil
}

// review-agent's start reviews, and records in .swarm/reviews/<slug>.head, the head AtHead settled on:
// the pushed one, once gh reports it on its second read. If the entry hands the start the first head it
// read, or runs AtHead in a mode that reads once, this goes red.
func TestReviewAheadStartGetsTheSettledHead(t *testing.T) {
	t.Setenv("SWARM_SLEEP_SCALE", "0.001")
	reads := 0
	host, repo := reviewAgentHost, reviewAgentRepo
	t.Cleanup(func() { reviewAgentHost, reviewAgentRepo = host, repo })
	reviewAgentHost, reviewAgentRepo = reviewAheadHost{&reads}, reviewAheadRepo{}

	c := waitTestCall(t)
	c.frame.env[frameEnvStartsPerReview] = "3"
	p := c.frame.project
	wt := p + "-wt/s"
	for _, dir := range []string{p + "/.git", wt} {
		tellMust(t, os.MkdirAll(dir, 0o755))
	}
	tellWrite(t, p+"/docs/stories/s.md", "---\nstatus: review\nkind: code\n---\n\n# s\n")
	w, err := newReviewAgentWire(c, map[string]string{}, nil)
	tellMust(t, err)

	src, at, head, err := w.startDeps("s", "https://github.com/o/r/pull/7").AtHead()
	if err != nil || src != p || at != wt || head != reviewAheadNew || reads != 2 {
		t.Errorf("AtHead = %q, %q, %q, %v after %d reads; want %q, %q, %q after 2", src, at, head, err, reads, p, wt, reviewAheadNew)
	}
}
