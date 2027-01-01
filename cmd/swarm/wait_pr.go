package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/herdr"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/events"
	"github.com/redscaresu/swarm-dev/internal/ghrate"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/merge"
	"github.com/redscaresu/swarm-dev/internal/redscan"
	"github.com/redscaresu/swarm-dev/internal/waitpr"
)

// The wait-pr entry is swarm.sh wait-pr: bash's wait_pr (bin/lib/merge.sh), wired to internal/waitpr's
// loop. swarm.sh execs the binary, so a TERM, HUP or INT to swarm.sh's pid or group reaches it,
// and its exit code is final: 0 green, 1 red, 2 for anything else. The _base-ci entry (base_ci.go), which
// merge's base_ci runs, runs it in process, with WAIT_PR_FRESH and merge's own grace in its getenv.

// waitPrEnd is the exit for anything but green or red, wait_pr_fail's.
const waitPrEnd = 2

// waitPrLoop names the loop in the lines it says once on stderr, as wait_pr passed wait-pr to the rate
// helpers.
const waitPrLoop = "wait-pr"

// waitPrFresh is WAIT_PR_FRESH, set by merge's own wait (_base-ci): no poll cache, and no pause stretched
// for the budget.
const waitPrFresh = "WAIT_PR_FRESH"

// The temp folder a wait keeps its expected-workflow memo and its age note in, WAIT_PR_TMP's .expected
// and .age, removed when it ends.
const (
	waitPrTmpPattern = "swarm-wait-pr."
	waitPrMemo       = "expected"
	waitPrAge        = "age"
)

// waitPrFloor is within's floor: a read given under a second gets a second.
const waitPrFloor = time.Second

func init() {
	register("wait-pr", entry{needsFrame: true, run: func(c *call) int {
		return waitPrRun(c, os.Getenv, signalsReportCatch, os.Exit)
	}})
}

// waitPrWire is one wait: its arguments, its hosts, its temp files and what it has said.
type waitPrWire struct {
	c      *call
	a      waitpr.Args
	plain  iface.CodeHost // gh's own reads, which leave the REST budget in .swarm/gh-rate
	cond   iface.CodeHost // the same, its REST reads conditional on .swarm/gh-etag
	checks waitpr.ChecksDeps
	rate   *ghrate.Loop
	memo   string // the expected-workflow memo, WAIT_PR_TMP.expected
	age    string // the poll cache's age note, WAIT_PR_TMP.age
	tail   string // the last line of the last head read's stderr, which WAIT_PR_TMP held
	said   bool   // the GraphQL read's failure is said, until one succeeds (POLL_SAID's repo)
}

// waitPrRun is the wait-pr entry over c, its settings read through getenv, its TERM, HUP and INT caught
// by catch, which ends every read in flight, the pause and the red scan's bridge, removes the temp files
// and exits 128+N.
func waitPrRun(c *call, getenv func(string) string, catch statusCatch, exit func(int)) int {
	a, err := waitpr.ParseArgs(c.args, getenv)
	if err != nil {
		return waitPrFail(c, err.Error())
	}
	tmp, err := c.store.MkdirTemp("", waitPrTmpPattern) // "" is $TMPDIR, or /tmp
	if err != nil {
		return waitPrFail(c, "mktemp failed")
	}
	cleanup := func() { _ = c.store.RemoveAll(tmp) }
	defer cleanup()
	ctx, stop := catch(context.Background(), cleanup, exit)
	defer stop()
	c.ctx = ctx
	w := waitPrNew(c, a, tmp, getenv)
	code := waitpr.Loop(ctx, w.deps(), waitPrLoopArgs(a, getenv))
	if code == waitpr.LoopStopped {
		return waitPrEnd // the catch exits with the signal's code
	}
	return code
}

// waitPrLoopArgs is the loop's arguments for a, Fresh when getenv has WAIT_PR_FRESH set.
func waitPrLoopArgs(a waitpr.Args, getenv func(string) string) waitpr.LoopArgs {
	return waitpr.LoopArgs{URL: a.URL, Repo: a.Repo, N: a.N, Limit: a.Limit, Bounded: a.Bounded, Grace: a.Grace,
		Poll: a.Poll, Retry: a.Retry, Cap: a.Cap, Fresh: getenv(waitPrFresh) != ""}
}

// waitPrFail is wait_pr_fail: its line on stderr, exit 2.
func waitPrFail(c *call, why string) int {
	_, _ = fmt.Fprintf(c.stderr, "swarm: wait-pr: %s\n", why)
	return waitPrEnd
}

// waitPrNew wires one wait over c with getenv as its environment: both hosts in process groups of their
// own, each run also ended by the catch's context, and ci_gate in process.
func waitPrNew(c *call, a waitpr.Args, tmp string, getenv func(string) string) *waitPrWire {
	plain, cond := ghEnvHosts(c.frame.project)
	plain.Group, cond.Group = true, true
	w := &waitPrWire{c: c, a: a, plain: watchHost{host: plain, ctx: c.ctx}, cond: watchHost{host: cond, ctx: c.ctx},
		memo: filepath.Join(tmp, waitPrMemo), age: filepath.Join(tmp, waitPrAge)}
	w.rate = &ghrate.Loop{Name: waitPrLoop, Stderr: c.stderr, Mode: ghrate.Mode(c.frame.setting(rateBackoffMode)),
		File: ghrate.File{Store: c.store, Path: filepath.Join(c.frame.project, rateBackoffFile)}}
	w.checks = waitpr.ChecksDeps{
		CIGate: w.ciGate, Host: w.cond, Store: c.store, Getenv: getenv, Context: c.ctx,
		PollGetenv: func(seconds int, ageFile string) func(string) string {
			return ghEnvPollGetenv(getenv, c.frame.project, seconds, ageFile)
		},
	}
	return w
}

// deps is the loop's Deps for the wait.
func (w *waitPrWire) deps() waitpr.LoopDeps {
	c := w.c
	return waitpr.LoopDeps{
		GreenDeps: waitpr.GreenDeps{Store: c.store, Project: c.frame.project,
			Append: func(command, target, outcome string, fields ...string) error {
				return events.New(c.store, c.frame.project, c.frame.home, c.stderr).Append(clock.Real(), command, target, outcome, fields...)
			}},
		Stdout: c.stdout, Stderr: c.stderr, Now: clock.Real,
		Sleep:   func(ctx context.Context, secs int) error { return watchNap(ctx)(ctx, strconv.Itoa(secs)) },
		Poll:    w.poll,
		Head:    w.head,
		Checks:  w.checksRead,
		Backoff: func(via string) (int, int) { t, wait := w.rate.Backoff(ghrate.Via(via)); return t, int(wait) },
		Reset: func(ctx context.Context, left int, budget string) (int64, string, bool) {
			if budget == ghrate.KeyREST && w.rate.LeavesREST() {
				return 0, "", false // the loop then retries after its short pause, by GraphQL
			}
			return ghrate.Reset(ctx, w.plain, waitPrSeconds(left), budget)
		},
		Transient: merge.TransientFold,
		Jitter:    waitPrJitter,
		RedScan:   w.redScan,
	}
}

// waitPrJitter is $RANDOM % n for n above 0: the clock's nanoseconds and the pid, so waits that hit a
// rate limit together spread. ponytail: no random source, as math/rand is not on the wiring's imports;
// a real one if waits on one machine still bunch.
func waitPrJitter(n int) int {
	return int((clock.Real().UnixNano() + int64(os.Getpid())) % int64(n))
}

// waitPrSeconds is left whole seconds as a duration.
func waitPrSeconds(left int) time.Duration { return time.Duration(left) * time.Second }

// ciGate runs ci_gate's command line in process, as the _ci-gate entry runs it, under ctx with run's
// host and environment; its lines to stdout, its warnings to the wait's stderr.
func (w *waitPrWire) ciGate(ctx context.Context, run waitpr.ChecksGate, stdout io.Writer) int {
	d := ciGateDeps(w.c)
	d.Host, d.Getenv, d.Stdout, d.Context = run.Host, run.Getenv, stdout, ctx
	return merge.CIGate(d, run.Args)
}

// expect is ci_gate head's <base> <pr> <changed> <memo>, nil when the head read took no count.
func (w *waitPrWire) expect(e *waitpr.LoopExpect) []string {
	if e == nil {
		return nil
	}
	return []string{e.Base, w.a.N, e.Changed, w.memo}
}

// poll is pr_poll_graphql's pr arm: one GraphQL pass when gh_api's rule gives GraphQL, its budget kept in
// .swarm/gh-rate, a fallback said once on stderr until a pass succeeds.
func (w *waitPrWire) poll(ctx context.Context, left int, p waitpr.LoopPollArgs) waitpr.LoopPoll {
	if !w.rate.GraphQLDue() {
		return waitpr.LoopPoll{Spent: true}
	}
	got := w.checks.GraphQL(waitpr.ChecksCall{Repo: w.a.Repo, N: w.a.N, Head: p.Head, Want: w.a.Want, Memo: w.memo,
		Expect: w.expect(p.Expect), Left: waitPrSeconds(left)})
	if got.Code == waitpr.BoundCut {
		return waitpr.LoopPoll{Cut: true}
	}
	rate := append(strings.Fields(got.Rate), "", "", "")
	w.rate.File.KeepGraphQL(rate[0], rate[1], rate[2])
	if got.Code == waitpr.ChecksFellBack {
		if !w.said {
			w.said = true
			_, _ = fmt.Fprintf(w.c.stderr, "swarm: %s: the GraphQL read of %s failed (%s), so polls read it by REST until one succeeds\n",
				waitPrLoop, w.a.Repo, got.FellBack)
		}
		return waitpr.LoopPoll{Replied: got.Replied, Spent: got.Spent}
	}
	w.said = false
	r := waitpr.LoopPoll{Answered: true, Head: got.Head}
	if got.Verdict != waitpr.ChecksNoVerdict {
		r.Judged, r.RC, r.Why = true, got.Verdict, got.Why
	}
	return r
}

// head is the head read, or the GraphQL pass's line in its place, judged. A read the catch's stop came
// before is cut, so no gh starts after a signal.
func (w *waitPrWire) head(ctx context.Context, left int, p waitpr.LoopHeadPass) waitpr.LoopHead {
	read := waitpr.HeadRead{Fields: waitpr.ParseHeadFields(p.Line), OK: true, Tail: w.tail}
	switch {
	case ctx.Err() != nil:
		read = waitpr.HeadRead{Cut: true}
	case !p.Polled:
		host := w.plain
		if p.Rest {
			host = w.cond
		}
		rctx, cancel := context.WithTimeout(ctx, max(waitPrSeconds(left), waitPrFloor))
		read = waitpr.ReadHead(rctx, host, w.a, p.Rest)
		cancel()
		if !read.Cut {
			w.tail = read.Tail
		}
	}
	v := waitpr.JudgeHead(read, w.a, waitpr.HeadPass{Head: p.Head, Stale: p.Stale, Now: p.Now})
	f := read.Fields
	return waitpr.LoopHead{Kind: waitPrKinds[v.Kind], Why: v.Why, Unknown: v.Unknown, Stale: v.Stale,
		Oid: f.Oid, Base: f.Base, Changed: f.Changed, Ref: f.Ref}
}

// waitPrKinds is each head verdict's kind for the loop.
var waitPrKinds = map[waitpr.HeadKind]waitpr.LoopHeadKind{
	waitpr.HeadFound: waitpr.LoopHeadFound, waitpr.HeadBehind: waitpr.LoopHeadBehind,
	waitpr.HeadEnded: waitpr.LoopHeadEnded, waitpr.HeadUnread: waitpr.LoopHeadUnread, waitpr.HeadCut: waitpr.LoopHeadCut,
}

// checksRead is the check read: ci_gate head on the head, through the poll cache while the share is on.
func (w *waitPrWire) checksRead(_ context.Context, left int, a waitpr.LoopChecksArgs) waitpr.LoopChecks {
	r := w.checks.Checks(waitpr.ChecksCall{Repo: w.a.Repo, N: w.a.N, Head: a.Head, Expect: w.expect(a.Expect),
		Left: waitPrSeconds(left), Share: a.Share, AgeFile: w.age})
	out := r.Why
	if r.Note != "" {
		out += "\n" + r.Note
	}
	return waitpr.LoopChecks{RC: r.Code, Out: out, Aged: r.Aged}
}

// redScan is the ladder's scan of a red head (redscan.Review), in process under the time left: its gh,
// herdr and git reads and its bridge to bash's ladder step all end then, or on the catch's stop.
func (w *waitPrWire) redScan(ctx context.Context, left int, head, branch string) {
	ctx, cancel := context.WithTimeout(ctx, max(waitPrSeconds(left), waitPrFloor))
	defer cancel()
	c := *w.c
	c.ctx = ctx
	d, ok := redScanDeps(&c, watchHost{host: w.plain, ctx: ctx}, herdr.Runner{Ctx: ctx, Group: true}, git.Repo{Group: true, Stop: ctx})
	if ok {
		redscan.Review(ctx, d, w.a.Repo, head, branch, w.a.N)
	}
}
