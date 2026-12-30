package waitpr

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/ghrate"
)

// The wants below are the bash wait_pr's lines and exit codes, recorded through its bash tests' gh and
// sleep stubs, which are gone (the PR names the script). The fake clock moves only in Sleep, so a read takes no
// time: where a bash read took a second, a pause can differ by that second, and the PR says where.

const loopH = "1111111111111111111111111111111111111111"

// loopErr is the check read's error line the fixture's gh stub gave, ci_gate's `error <call>: <stderr>`.
const loopErr = "error gh api --paginate repos/o/r/commits/" + loopH + "/check-runs?per_page=100: gh: read: connection reset by peer"

const loopGreen = "test (success); lint (success)"

// loopFake scripts one wait: each read takes the next reply in its list, the last one again once the
// list runs out, and records what it was given.
type loopFake struct {
	now      time.Time
	start    time.Time
	sleeps   []int
	polls    []LoopPoll
	heads    []LoopHead
	checks   []LoopChecks
	nChecks  int
	nPolls   int
	shares   []int
	backoff  func(via string) (int, int)
	backoffs int
	reset    func(budget string) (int64, string, bool)
	budgets  []string
	transErr []string
	jitters  []int
	scans    []int
	greens   int
	reads    []int // the clock, in seconds since the start, at each check read
	sleepErr error // what each pause gives
}

func loopNext[T any](list []T, i int) T {
	if i < len(list) {
		return list[i]
	}
	return list[len(list)-1]
}

func (f *loopFake) deps(out *bytes.Buffer) LoopDeps {
	nHead := 0
	return LoopDeps{
		GreenDeps: GreenDeps{Store: newGreenStore(), Project: "/p",
			Append: func(string, string, string, ...string) error { f.greens++; return nil }},
		Stdout: out, Stderr: out,
		Now: func() time.Time { return f.now },
		Sleep: func(_ context.Context, s int) error {
			f.sleeps = append(f.sleeps, s)
			f.now = f.now.Add(time.Duration(s) * time.Second)
			return f.sleepErr
		},
		Poll: func(context.Context, int, LoopPollArgs) LoopPoll {
			f.nPolls++
			if len(f.polls) == 0 {
				return LoopPoll{}
			}
			return loopNext(f.polls, f.nPolls-1)
		},
		Head: func(_ context.Context, _ int, p LoopHeadPass) LoopHead {
			nHead++
			if len(f.heads) == 0 {
				return LoopHead{Kind: LoopHeadFound, Oid: loopH, Base: "main", Changed: "-", Ref: "feature", Stale: p.Stale}
			}
			return loopNext(f.heads, nHead-1)
		},
		Checks: func(_ context.Context, _ int, a LoopChecksArgs) LoopChecks {
			if f.nChecks++; f.nChecks > 1000 {
				panic("the loop runs away: a thousand check reads")
			}
			f.shares = append(f.shares, a.Share)
			f.reads = append(f.reads, int(f.now.Sub(f.start)/time.Second))
			return loopNext(f.checks, f.nChecks-1)
		},
		Backoff: func(via string) (int, int) {
			f.backoffs++
			if f.backoff == nil {
				return 1, 0
			}
			return f.backoff(via)
		},
		Reset: func(_ context.Context, _ int, budget string) (int64, string, bool) {
			f.budgets = append(f.budgets, budget)
			if f.reset == nil {
				return 0, "", false
			}
			return f.reset(budget)
		},
		Transient: func(err string) bool {
			f.transErr = append(f.transErr, err)
			return strings.Contains(strings.ToLower(err), "connection reset") || strings.Contains(strings.ToLower(err), "rate limit")
		},
		Jitter:  func(n int) int { f.jitters = append(f.jitters, n); return n - 1 },
		RedScan: func(_ context.Context, left int, _, _ string) { f.scans = append(f.scans, left) },
	}
}

// loopArgs is the fixture's call: poll and retry 0, the defaults otherwise.
func loopArgs() LoopArgs {
	return LoopArgs{URL: "https://github.com/o/r/pull/7", Repo: "o/r", N: "7", Limit: 1800, Grace: 300, Cap: 120}
}

// loopRun runs the wait, stdout and stderr in one buffer as the recording's 2>&1 has them.
func loopRun(f *loopFake, a LoopArgs) (int, string) {
	f.now = time.Unix(1_900_000_000, 0)
	f.start = f.now
	var out bytes.Buffer
	code := Loop(context.Background(), f.deps(&out), a)
	return code, out.String()
}

func loopPending(why string) LoopChecks { return LoopChecks{RC: 2, Out: why + "\n"} }

func TestLoopGreen(t *testing.T) {
	f := &loopFake{checks: []LoopChecks{{RC: 0, Out: loopGreen + "\n"}}}
	code, out := loopRun(f, loopArgs())
	loopEq(t, 0, code)
	loopEq(t, "head "+loopH+"\ngreen:\n  test (success)\n  lint (success)\n", out)
}

func TestLoopRed(t *testing.T) {
	f := &loopFake{checks: []LoopChecks{{RC: 1, Out: "test (failure) None\n"}}}
	code, out := loopRun(f, loopArgs())
	loopEq(t, 1, code)
	loopEq(t, "head "+loopH+"\nred: test (failure) None\n", out)
}

func TestLoopRedScanGetsTheTimeLeft(t *testing.T) {
	a := loopArgs()
	a.Limit, a.Poll = 100, 20
	f := &loopFake{checks: []LoopChecks{loopPending("test (in_progress)"), {RC: 1, Out: "test (failure)\n"}}}
	code, _ := loopRun(f, a)
	loopEq(t, 1, code)
	loopEq(t, []int{80}, f.scans, "the scan runs under the deadline's time left after one 20s pause")
}

func TestLoopPendingThenGreen(t *testing.T) {
	f := &loopFake{checks: []LoopChecks{loopPending("test (in_progress)"), {RC: 0, Out: loopGreen}}}
	code, out := loopRun(f, loopArgs())
	loopEq(t, 0, code)
	loopEq(t, "head "+loopH+"\npending: test (in_progress)\ngreen:\n  test (success)\n  lint (success)\n", out)
	loopEq(t, []int{0}, f.sleeps)
}

func TestLoopQueuedBacksOff(t *testing.T) {
	a := loopArgs()
	a.Poll, a.Cap = 2, 8
	q := loopPending("test (queued); lint (queued)")
	f := &loopFake{checks: []LoopChecks{q, q, q, q, {RC: 0, Out: loopGreen}}}
	code, out := loopRun(f, a)
	loopEq(t, 0, code)
	loopEq(t, []int{2, 4, 8, 8}, f.sleeps, "each unchanged all-queued read doubles the pause, up to the cap")
	loopEq(t, "head "+loopH+"\npending: test (queued); lint (queued)\ngreen:\n  test (success)\n  lint (success)\n", out)
}

func TestLoopRunningBringsThePauseBack(t *testing.T) {
	a := loopArgs()
	a.Poll, a.Cap = 2, 8
	q := loopPending("test (queued); lint (queued)")
	r := loopPending("test (in_progress); lint (queued)")
	f := &loopFake{checks: []LoopChecks{q, q, q, r, r, {RC: 0, Out: loopGreen}}}
	_, _ = loopRun(f, a)
	loopEq(t, []int{2, 4, 8, 2, 2}, f.sleeps, "a run in progress pauses a poll")
}

// The bash slept 2 4 6 2: its reads took about a second, so the third came at 7s, not 6s.
func TestLoopEdgeCut(t *testing.T) {
	a := loopArgs()
	a.Poll, a.Cap, a.Limit, a.Bounded = 2, 8, 15, true
	f := &loopFake{checks: []LoopChecks{loopPending("test (queued); lint (queued)")}}
	code, out := loopRun(f, a)
	loopEq(t, 2, code)
	loopEq(t, "head "+loopH+"\npending: test (queued); lint (queued)\n"+
		"swarm: wait-pr: timed out after 15s, still pending: test (queued); lint (queued)\n", out)
	loopEq(t, []int{2, 4, 7, 2}, f.sleeps, "the 8s back-off at 6s is cut to end 2s before the deadline")
	loopEq(t, []int{0, 2, 6, 13}, f.reads)
}

func TestLoopDeadlineWithNoReadAfterIt(t *testing.T) {
	a := loopArgs()
	a.Poll, a.Limit = 20, 30
	f := &loopFake{checks: []LoopChecks{loopPending("test (in_progress)")}}
	code, out := loopRun(f, a)
	loopEq(t, 2, code)
	loopEq(t, []int{20, 10}, f.sleeps)
	loopEq(t, []int{0, 20}, f.reads, "no read at or past the deadline")
	loopHas(t, out, "swarm: wait-pr: timed out after 30s, still pending: test (in_progress)\n")
}

func TestLoopTimeoutZeroReadsNothing(t *testing.T) {
	a := loopArgs()
	a.Limit, a.Bounded = 0, true
	f := &loopFake{checks: []LoopChecks{{RC: 0, Out: loopGreen}}}
	code, out := loopRun(f, a)
	loopEq(t, 2, code)
	loopEq(t, "swarm: wait-pr: timed out after 0s\n", out)
	loopEq(t, 0, f.nPolls, "no read starts at the deadline")
	loopEq(t, 0, f.nChecks)
}

func TestLoopNoCheckRuns(t *testing.T) {
	a := loopArgs()
	a.Grace = 0
	f := &loopFake{checks: []LoopChecks{loopPending("no check runs")}}
	code, out := loopRun(f, a)
	loopEq(t, 2, code)
	loopEq(t, "head "+loopH+"\nswarm: wait-pr: no check runs on 1111111 after 0s (no check runs)\n", out)
}

func TestLoopNoCheckRunsPastTheGrace(t *testing.T) {
	a := loopArgs()
	a.Grace, a.Poll = 60, 20
	f := &loopFake{checks: []LoopChecks{loopPending("no check runs")}}
	code, out := loopRun(f, a)
	loopEq(t, 2, code)
	loopEq(t, []int{20, 20, 20}, f.sleeps)
	loopHas(t, out, "swarm: wait-pr: no check runs on 1111111 after 60s (no check runs)\n")
}

func TestLoopUnstartedWorkflow(t *testing.T) {
	a := loopArgs()
	a.Grace, a.Poll = 40, 20
	why := ".github/workflows/ci.yml (no run on 1111111)"
	f := &loopFake{checks: []LoopChecks{loopPending(why)}}
	code, out := loopRun(f, a)
	loopEq(t, 2, code)
	loopEq(t, "head "+loopH+"\npending: "+why+"\n"+
		"swarm: wait-pr: .github/workflows/ci.yml: a pull_request into main runs it, but it has no run on 1111111 after 40s ("+why+")\n", out)
}

func TestLoopNotWaitedOnSaidOnce(t *testing.T) {
	note := "not waited on: codecov (pending)"
	f := &loopFake{checks: []LoopChecks{loopPending("test (in_progress)\n" + note), loopPending("test (in_progress)\n" + note),
		{RC: 0, Out: loopGreen + "\n" + note + "\n"}}}
	_, out := loopRun(f, loopArgs())
	loopEq(t, "head "+loopH+"\n"+note+"\npending: test (in_progress)\ngreen:\n  test (success)\n  lint (success)\n", out)
}

const loopLimit = "error GraphQL: API rate limit already exceeded for user ID 1."

func TestLoopSpentBudgetWaitsForTheReset(t *testing.T) {
	a := loopArgs()
	a.Limit = 2 // the default deadline moves with the wait
	f := &loopFake{checks: []LoopChecks{{RC: 3, Out: loopLimit}, {RC: 0, Out: loopGreen}}}
	f.reset = func(string) (int64, string, bool) { return f.now.Unix() + 2, "2030-01-01T00:00:02Z", true }
	code, out := loopRun(f, a)
	loopEq(t, 0, code)
	loopEq(t, "head "+loopH+"\nrate limited: GitHub's API budget resets at 2030-01-01T00:00:02Z; waiting until then\n"+
		"green:\n  test (success)\n  lint (success)\n", out)
	loopEq(t, []int{3}, f.sleeps)
	loopEq(t, []string{"graphql"}, f.budgets)
}

func TestLoopSpentBudgetPastTimeout(t *testing.T) {
	a := loopArgs()
	a.Limit, a.Bounded = 27, true
	f := &loopFake{checks: []LoopChecks{{RC: 3, Out: loopLimit}}}
	f.reset = func(string) (int64, string, bool) { return f.now.Unix() + 54, "2030-01-01T00:01:00Z", true }
	code, out := loopRun(f, a)
	loopEq(t, 2, code)
	loopEq(t, "head "+loopH+"\nswarm: wait-pr: rate limited: GitHub's API budget resets at 2030-01-01T00:01:00Z, past --timeout 27s\n", out)
	loopEq(t, 0, len(f.sleeps))
}

func TestLoopSecondSpentBudgetIsRetried(t *testing.T) {
	f := &loopFake{checks: []LoopChecks{{RC: 3, Out: loopLimit}, {RC: 3, Out: loopLimit}, {RC: 0, Out: loopGreen}}}
	f.reset = func(string) (int64, string, bool) { return f.now.Unix(), "2030-01-01T00:00:00Z", true }
	code, out := loopRun(f, loopArgs())
	loopEq(t, 0, code)
	loopEq(t, 1, len(f.budgets), "the budget is read once a wait")
	loopHas(t, out, "retrying after "+loopLimit+"\n")
}

func TestLoopRateLimitWithBudgetLeft(t *testing.T) {
	a := loopArgs()
	a.Retry = 60
	f := &loopFake{checks: []LoopChecks{{RC: 3, Out: "error gh: API rate limit exceeded for user ID 1. (HTTP 403)"}, {RC: 0, Out: loopGreen}}}
	code, _ := loopRun(f, a)
	loopEq(t, 0, code)
	loopEq(t, []string{"core"}, f.budgets)
	loopEq(t, []int{31}, f.jitters, "up to half again: $RANDOM % (retry / 2 + 1)")
	loopEq(t, []int{90}, f.sleeps)
}

func TestLoopThreeTransientErrorsThenGreen(t *testing.T) {
	e := LoopChecks{RC: 3, Out: loopErr}
	f := &loopFake{checks: []LoopChecks{e, e, e, {RC: 0, Out: loopGreen}}}
	code, out := loopRun(f, loopArgs())
	loopEq(t, 0, code)
	retry := "retrying after " + loopErr + "\n"
	loopEq(t, "head "+loopH+"\n"+retry+retry+retry+"green:\n  test (success)\n  lint (success)\n", out)
	loopEq(t, []int{0, 0, 0}, f.sleeps)
	loopEq(t, "error gh api --paginate  gh: read: connection reset by peer", f.transErr[0], "paths are stripped before the error is judged")
}

func TestLoopFourthTransientErrorEnds(t *testing.T) {
	f := &loopFake{checks: []LoopChecks{{RC: 3, Out: loopErr}}}
	code, out := loopRun(f, loopArgs())
	loopEq(t, 2, code)
	retry := "retrying after " + loopErr + "\n"
	loopEq(t, "head "+loopH+"\n"+retry+retry+retry+"swarm: wait-pr: "+loopErr+"\n", out)
	loopEq(t, 4, f.nChecks)
}

func TestLoopFatalErrorEndsAtOnce(t *testing.T) {
	why := "error gh api --paginate repos/o/r/commits/" + loopH + "/check-runs?per_page=100: gh: HTTP 401: Bad credentials (https://api.github.com/x)"
	f := &loopFake{checks: []LoopChecks{{RC: 3, Out: why}}}
	code, out := loopRun(f, loopArgs())
	loopEq(t, 2, code)
	loopEq(t, "head "+loopH+"\nswarm: wait-pr: "+why+"\n", out)
}

func TestLoopFreshHasNoCacheAndNoBackoff(t *testing.T) {
	a := loopArgs()
	a.Poll, a.Retry, a.Fresh = 20, 60, true
	f := &loopFake{checks: []LoopChecks{loopPending("test (in_progress)"), {RC: 0, Out: loopGreen}},
		backoff: func(string) (int, int) { return 4, 0 }}
	_, _ = loopRun(f, a)
	loopEq(t, []int{0, 0}, f.shares, "no poll cache")
	loopEq(t, 0, f.backoffs, "the budget is not read")
	loopEq(t, []int{20}, f.sleeps)

	a.Fresh = false
	f = &loopFake{checks: []LoopChecks{loopPending("test (in_progress)"), {RC: 0, Out: loopGreen}},
		backoff: func(string) (int, int) { return 4, 0 }}
	_, _ = loopRun(f, a)
	loopEq(t, []int{19, 19}, f.shares, "the cache is under the shorter of a poll and a retry")
	loopEq(t, []int{80}, f.sleeps, "a low budget stretches the pause")
}

// A shared read 3 s old takes 3 s off the next pause, so two waits out of step poll together from then
// on. With a retry pause too short to share a read, there is no age to take off.
func TestLoopAgedReadShortensThePause(t *testing.T) {
	a := loopArgs()
	a.Poll, a.Retry = 20, 20
	aged := loopPending("test (in_progress)")
	aged.Aged = 3
	f := &loopFake{checks: []LoopChecks{aged, {RC: 0, Out: loopGreen}}}
	_, _ = loopRun(f, a)
	loopEq(t, []int{17}, f.sleeps, "the next poll comes 3 s sooner")

	a.Retry = 1
	f = &loopFake{checks: []LoopChecks{aged, {RC: 0, Out: loopGreen}}}
	_, _ = loopRun(f, a)
	loopEq(t, []int{0, 0}, f.shares, "a 1 s retry pause shares no read")
	loopEq(t, []int{20}, f.sleeps)
}

// GitHub's secondary limit is no spent budget: the read is retried after the retry pause and up to half
// again, and the budget is never read, though its reset would answer.
func TestLoopSecondaryRateLimit(t *testing.T) {
	a := loopArgs()
	a.Retry = 60
	f := &loopFake{checks: []LoopChecks{{RC: 3, Out: "error gh: You have exceeded a secondary rate limit. Please wait a few minutes before you try again. (HTTP 403)"},
		{RC: 0, Out: loopGreen}}}
	f.reset = func(string) (int64, string, bool) { return f.now.Unix() + 600, "2030-01-01T00:10:00Z", true }
	code, out := loopRun(f, a)
	loopEq(t, 0, code)
	loopEq(t, 0, len(f.budgets), "the budget is not read")
	loopEq(t, []int{90}, f.sleeps)
	loopHas(t, out, "retrying after error gh: You have exceeded a secondary rate limit")
}

// The wait for a reset starts the transient count over: two errors, the wait, then two more go on, where
// four in a row would end it.
func TestLoopResetWaitStartsTheRetriesOver(t *testing.T) {
	e := LoopChecks{RC: 3, Out: loopErr}
	f := &loopFake{checks: []LoopChecks{e, e, {RC: 3, Out: loopLimit}, e, e, {RC: 0, Out: loopGreen}}}
	f.reset = func(string) (int64, string, bool) { return f.now.Unix(), "2030-01-01T00:00:00Z", true }
	code, _ := loopRun(f, loopArgs())
	loopEq(t, 0, code)
	loopEq(t, 6, f.nChecks)
}

// The pause follows the budget the poll spent, over a real .swarm/gh-rate: GraphQL's after a poll it
// answered, whatever REST's is, REST's after a poll by REST, and the lower of the two after a poll that
// spent both.
func TestLoopBudgetByTheReadThatSpentIt(t *testing.T) {
	why := "test (in_progress)"
	judged := LoopPoll{Answered: true, Head: "line", Judged: true, RC: 2, Why: why}
	unjudged, pastPage := LoopPoll{Answered: true, Head: "line"}, LoopPoll{Replied: true}
	for _, c := range []struct {
		name      string
		poll      LoopPoll
		rest, gql int // percent left
		pause     int
	}{
		{"GraphQL at 15%", judged, 100, 15, 14},
		{"GraphQL at 5%", judged, 100, 5, 28},
		{"GraphQL, REST at 1%", judged, 1, 100, 7},
		{"REST at 15%, GraphQL at 5%", LoopPoll{}, 15, 5, 14},
		{"a poll that judged nothing, REST at 15%", unjudged, 15, 100, 14},
		{"a poll that judged nothing, GraphQL at 5%", unjudged, 100, 5, 28},
		{"a reply past one page, GraphQL at 5%", pastPage, 100, 5, 28},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := &loopFake{polls: []LoopPoll{c.poll, c.poll, {Answered: true, Head: "line", Judged: true, Why: loopGreen}}, checks: []LoopChecks{loopPending(why)}}
			path := filepath.Join(t.TempDir(), "gh-rate")
			reset := time.Unix(1_900_003_600, 0).Unix()
			if err := (store.Files{}).WriteFile(path, fmt.Appendf(nil, "%d 100 %d\ngraphql %d 100 %d\n", c.rest, reset, c.gql, reset)); err != nil {
				t.Fatal(err)
			}
			rate := &ghrate.Loop{Name: "wait-pr", File: ghrate.File{Store: store.Files{}, Path: path}, Stderr: &bytes.Buffer{}, Now: func() time.Time { return f.now }}
			f.backoff = func(via string) (int, int) { times, wait := rate.Backoff(ghrate.Via(via)); return times, int(wait) }
			a := loopArgs()
			a.Poll = 7
			code, _ := loopRun(f, a)
			loopEq(t, 0, code)
			loopEq(t, []int{c.pause}, slices.Compact(f.sleeps), "each pause of a 7 s poll")
		})
	}
}

func TestLoopBudgetWaitMovesTheGrace(t *testing.T) {
	a := loopArgs()
	a.Grace, a.Poll = 30, 20
	f := &loopFake{checks: []LoopChecks{loopPending("no check runs"), loopPending("no check runs"), {RC: 0, Out: loopGreen}}}
	waits := 0
	f.backoff = func(string) (int, int) {
		if waits++; waits == 1 {
			return 1, 100
		}
		return 1, 0
	}
	code, _ := loopRun(f, a)
	loopEq(t, 0, code, "the 100s wait for the budget does not count toward the 30s grace")
	loopEq(t, []int{100, 20}, f.sleeps)
}

func TestLoopGraphQLVerdictStandsIn(t *testing.T) {
	f := &loopFake{polls: []LoopPoll{{Answered: true, Head: "line", Judged: true, RC: 0, Why: loopGreen}}}
	code, out := loopRun(f, loopArgs())
	loopEq(t, 0, code)
	loopEq(t, 0, f.nChecks, "the pass's verdict stands in for the check read")
	loopEq(t, "head "+loopH+"\ngreen:\n  test (success)\n  lint (success)\n", out)
}

func TestLoopHeadBehindIsPending(t *testing.T) {
	f := &loopFake{heads: []LoopHead{{Kind: LoopHeadBehind, Why: "head 2222222, not 1111111", Stale: 0},
		{Kind: LoopHeadFound, Oid: loopH, Base: "main", Ref: "story/x"}},
		checks: []LoopChecks{{RC: 0, Out: loopGreen}}}
	code, out := loopRun(f, loopArgs())
	loopEq(t, 0, code)
	loopEq(t, "pending: head 2222222, not 1111111\nhead "+loopH+"\ngreen:\n  test (success)\n  lint (success)\n", out)
	loopEq(t, 1, f.greens, "a green story PR logs first-green")
}

// loopEq fails t when got is not want.
func loopEq(t *testing.T, want, got any, why ...string) {
	t.Helper()
	if !reflect.DeepEqual(want, got) {
		t.Errorf("%s\nwant %#v\n got %#v", strings.Join(why, ""), want, got)
	}
}

// loopHas fails t when s does not hold part.
func loopHas(t *testing.T, s, part string) {
	t.Helper()
	if !strings.Contains(s, part) {
		t.Errorf("want %q in\n%s", part, s)
	}
}

func TestLoopStopsWhenItsContextEnds(t *testing.T) {
	a := loopArgs()
	a.Poll = 20
	f := &loopFake{checks: []LoopChecks{loopPending("test (in_progress)"), {RC: 0, Out: loopGreen}}}
	f.now = time.Unix(1_900_000_000, 0)
	f.start = f.now
	ctx, stop := context.WithCancel(context.Background())
	d := f.deps(&bytes.Buffer{})
	d.Sleep = func(context.Context, int) error { stop(); return errors.New("signal: terminated") } // a TERM during the pause
	var out bytes.Buffer
	d.Stdout, d.Stderr = &out, &out
	loopEq(t, LoopStopped, Loop(ctx, d, a))
	loopEq(t, 1, f.nChecks, "no read after the stop")
	loopEq(t, "head "+loopH+"\npending: test (in_progress)\n", out.String())
}

func TestLoopStoppedReadIsNotATimeout(t *testing.T) {
	ctx, stop := context.WithCancel(context.Background())
	f := &loopFake{}
	f.now = time.Unix(1_900_000_000, 0)
	f.start = f.now
	var out bytes.Buffer
	d := f.deps(&out)
	d.Checks = func(context.Context, int, LoopChecksArgs) LoopChecks { stop(); return LoopChecks{RC: 142} }
	loopEq(t, LoopStopped, Loop(ctx, d, loopArgs()))
	loopEq(t, "head "+loopH+"\n", out.String())
}

// A pause that could not run ends the wait with 2, naming why, with no read after it, as set -e ended
// bash's wait on a sleep that failed; one that a stop cut, its sleep killed by the signal, is the stop.
// If Loop dropped Sleep's error, the wait would read again at once and end green here.
func TestLoopEndsWhenThePauseFails(t *testing.T) {
	f := &loopFake{checks: []LoopChecks{loopPending("test (in_progress)"), {RC: 0, Out: loopGreen}},
		sleepErr: errors.New("exit status 1")}
	f.now = time.Unix(1_900_000_000, 0)
	f.start = f.now
	var out bytes.Buffer
	loopEq(t, 2, Loop(context.Background(), f.deps(&out), loopArgs()))
	loopEq(t, 1, f.nChecks, "no read after the failed pause")
	loopHas(t, out.String(), "swarm: wait-pr: the pause between reads could not run: exit status 1\n")
}
