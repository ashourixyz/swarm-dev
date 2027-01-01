package main

// wait_github.go is what a command does when GitHub's GraphQL budget is spent. Some of GitHub has no REST
// form (a merge, a draft's mark, the review threads, the merge queue), and a wait inside a command would
// miss a push, a release freeze or a new lead. So merge, _review-threads, _pr-ready and review end at once
// with a last line that says when to run them again, and `swarm.sh wait-github` is the wait between.
// wait --lead's reads of review threads note a refusal the same way, and go on (lead_heads.go).

import (
	"context"
	"fmt"
	"path/filepath"
	"sync"
	"time"

	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/ghrate"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

const waitGithubName = "wait-github"

// waitGithubFile is the mark of a spent GraphQL budget, under the project.
const waitGithubFile = ".swarm/gh-graphql-spent"

// waitGithubSlack is how long past the mark the wait ends, so the next command meets the new budget, and
// waitGithubNap the longest it sleeps before it reads the mark and the clock again: another command may
// have moved the mark, and a laptop that slept has passed it.
const (
	waitGithubSlack = time.Second
	waitGithubNap   = 30 * time.Second
)

func init() {
	register(waitGithubName, entry{needsFrame: true, run: func(c *call) int {
		return refsStopped(func(stop context.Context) int { return waitGithub(stop, c, clock.Real, waitGithubSleep) })
	}})
}

// waitGithub is the wait-github entry: it returns 0 once the mark's time has passed, or at once with no
// mark ahead, and prints one line. It makes no GitHub call. A stop ends it with nothing printed.
func waitGithub(ctx context.Context, c *call, now func() time.Time, nap func(context.Context, time.Duration)) int {
	mark := waitGithubMark(c)
	mark.Now = now
	waited := int64(0)
	for until := mark.Until(); until != 0; until = mark.Until() {
		waited = until
		nap(ctx, min(time.Unix(until, 0).Sub(now()), waitGithubNap))
		if ctx.Err() != nil {
			return 1 // refsStopped gives the signal's code
		}
	}
	line := "no wait: " + waitGithubFile + " names no GraphQL reset ahead"
	if waited != 0 {
		nap(ctx, waitGithubSlack)
		line = "waited until " + ghrate.UTC(waited) + ", when GitHub's GraphQL budget was to reset: run the command again"
	}
	_, _ = fmt.Fprintln(c.stdout, line)
	return 0
}

// waitGithubSleep sleeps d, or until ctx ends.
func waitGithubSleep(ctx context.Context, d time.Duration) {
	ctx, cancel := context.WithTimeout(ctx, d)
	defer cancel()
	<-ctx.Done()
}

// waitGithubMark is the project's mark.
func waitGithubMark(c *call) ghrate.SpentMark {
	return ghrate.SpentMark{Store: c.store, Path: filepath.Join(c.frame.project, waitGithubFile)}
}

// waitGithubNote is the refusals one command's gh runs met. until is the time the mark stood at after the
// last of them, 0 for none.
type waitGithubNote struct {
	mu    sync.Mutex
	mark  ghrate.SpentMark
	asked int64 // the time the last ask gave: no refusal before it asks again
	until int64
}

// see notes a gh run refused for a spent GraphQL budget: the mark first, with no gh call, then the
// reset's own time through host.
func (n *waitGithubNote) see(ctx context.Context, host iface.CodeHost, args []string, res iface.GhResult) {
	if !ghrate.RefusedGraphQL(args, res) {
		return
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	n.until = n.mark.Hold()
	if clock.Real().Unix() >= n.asked {
		n.asked = max(n.until, n.mark.Find(ctx, host))
		n.until = n.asked
	}
}

// reset is the time the mark stood at after the last refusal, 0 for none.
func (n *waitGithubNote) reset() int64 {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.until
}

// waitGithubNoted is a gh whose refusals its command's note sees as they come.
type waitGithubNoted struct {
	host iface.CodeHost
	note *waitGithubNote
}

func (h waitGithubNoted) Run(ctx context.Context, args ...string) iface.GhResult {
	res := h.host.Run(ctx, args...)
	h.note.see(ctx, h.host, args, res)
	return res
}

// waitGithubHost is host, its refusals noted when c is a run of a waitGithubRun command, or a step of one.
// A read that goes on by REST when GraphQL refuses it stays on a plain host: its refusal ends nothing.
func waitGithubHost(c *call, host iface.CodeHost) iface.CodeHost {
	if c.spent == nil {
		return host
	}
	return waitGithubNoted{host: host, note: c.spent}
}

// waitGithubRun is run with its gh refusals noted. When it fails with a noted reset still ahead, its last
// line, on stderr, says when to run it again; its exit and every other line stay. A reset that has passed
// was waited out, by merge's wait in the merge queue, and did not end the run.
func waitGithubRun(run func(c *call) int) func(c *call) int {
	return func(c *call) int {
		c.spent = &waitGithubNote{mark: waitGithubMark(c)}
		code := run(c)
		c.spent.mu.Lock()
		defer c.spent.mu.Unlock()
		if code != 0 && c.spent.until > clock.Real().Unix() {
			_, _ = fmt.Fprintf(c.stderr, "rate limited: GitHub's GraphQL budget resets at %s; run swarm.sh %s in the background, then run this command again\n",
				ghrate.UTC(c.spent.until), waitGithubName)
		}
		return code
	}
}
