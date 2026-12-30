package waitpr

import (
	"context"
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"
)

// LoopTries is WAIT_PR_TRIES: the transient gh errors in a row the wait retries; the next one ends it.
const LoopTries = 3

// LoopEdge is WAIT_PR_EDGE: the seconds a longer pause leaves before the deadline for one more read.
// One is too few: the clock counts whole seconds, so a pause can end a second later than it lasted.
const LoopEdge = 2

// LoopStopped is Loop's code once ctx has ended (a TERM, HUP or INT): it starts no read and prints
// nothing more, and the caller exits with the signal's code.
const LoopStopped = -1

// loopNone is a grace's start before any read started it.
const loopNone = -1

// loopPaths is the sed that strips paths from an error before it is judged: every run of non-space
// characters that holds a slash, so a URL or a file name never reads as a rate limit or a transient word.
var loopPaths = regexp.MustCompile(`[^[:space:]]*/[^[:space:]]*`)

// loopWhole is a changed file count the head read gave: whole digits.
var loopWhole = regexp.MustCompile(`^[0-9]+$`)

// LoopArgs is what the loop needs of a wait-pr call, each time in whole seconds.
type LoopArgs struct {
	URL, Repo, N string
	// Limit is the deadline. Bounded says --timeout gave it: then a budget wait never moves it.
	Limit   int
	Bounded bool
	Grace   int // how long a head may have no check runs, or a workflow no run
	Poll    int // the pause between reads
	Retry   int // the pause after a transient error
	Cap     int // the longest pause a back-off reaches
	// Fresh is WAIT_PR_FRESH, merge's own wait: no poll cache, and no pause stretched for the budget.
	Fresh bool
}

// LoopExpect is the PR's base and changed file count, which the first head read gives, so the check
// read and the GraphQL pass wait on each workflow a pull_request into the base runs.
type LoopExpect struct{ Base, Changed string }

// LoopPollArgs is what one GraphQL pass reads: the head the wait has ("" before the first read), and
// the expected workflows' base and file count (nil before a head read gave a count).
type LoopPollArgs struct {
	Head   string
	Expect *LoopExpect
}

// LoopPoll is one GraphQL pass's answer, as pr_poll_graphql leaves it.
type LoopPoll struct {
	Answered bool   // it answered (exit 0): Head stands in for the head read
	Cut      bool   // it was cut at the time left (142)
	Replied  bool   // POLL_REPLIED: a reply that could not stand in, whose points count all the same
	Spent    bool   // POLL_SPENT: it fell back for GraphQL's budget, so the head read leaves GraphQL out
	Head     string // POLL_HEAD: the head fields line
	Judged   bool   // POLL_RC is set: it judged the head's checks
	RC       int    // POLL_RC: ci_gate head's exit for them
	Why      string // POLL_WHY: ci_gate head's lines for them
}

// LoopHeadKind says what a head read means for the wait.
type LoopHeadKind int

const (
	LoopHeadFound  LoopHeadKind = iota // the PR's head was read
	LoopHeadBehind                     // not --head's yet: pending, Why its words
	LoopHeadEnded                      // the wait ends with exit 2, Why its words
	LoopHeadUnread                     // the read failed: Why is the error the error arm judges
	LoopHeadCut                        // the read was cut at the time left
)

// LoopHeadPass is what the wait hands its head read: the GraphQL pass's head line when it answered
// (Polled), whether the read must leave GraphQL out (Rest), the head it has, and when the first read that
// found another head than --head's came (Stale, -1 for none), on the clock Now reads, in seconds.
type LoopHeadPass struct {
	Polled bool
	Line   string
	Rest   bool
	Head   string
	Stale  int
	Now    int
}

// LoopHead is a head read judged, as plain values: wait-pr-head-go's JudgeHead gives them.
type LoopHead struct {
	Kind                    LoopHeadKind
	Why                     string
	Unknown                 bool // the PR is open and its mergeable state still UNKNOWN: read it again next pass
	Stale                   int  // the LoopHeadPass.Stale to keep for the next read
	Oid, Base, Changed, Ref string
}

// LoopChecksArgs is what one check read reads: the head, the expected workflows (nil for none) and the
// poll cache's max age in seconds, 0 for off.
type LoopChecksArgs struct {
	Head   string
	Expect *LoopExpect
	Share  int
}

// LoopChecks is ci_gate head's answer: its exit (0 green, 1 red, 2 pending, 142 cut, else an error), its
// stdout (the verdict, then any `not waited on:` line), and the age of a shared read that stood in.
type LoopChecks struct {
	RC   int
	Out  string
	Aged int
}

// LoopDeps is everything the loop reads, writes and waits on. Each read takes the seconds left before
// the deadline, which it runs within; ctx ends them all on a stop.
type LoopDeps struct {
	GreenDeps
	Stdout io.Writer // head, pending, green, red, retry and rate lines
	Stderr io.Writer // the end's `swarm: wait-pr: <why>`
	Now    func() time.Time
	// Sleep pauses for seconds, unscaled, ending early when ctx does. An error is a pause that could not
	// run, which ends the wait, as set -e ended bash's on a sleep that failed.
	Sleep func(ctx context.Context, seconds int) error
	// Poll is the GraphQL pass (pr_poll_graphql pr).
	Poll func(ctx context.Context, left int, a LoopPollArgs) LoopPoll
	// Head reads the PR's head, or takes the GraphQL pass's line for it, and judges it.
	Head func(ctx context.Context, left int, p LoopHeadPass) LoopHead
	// Checks is the check read (ci_gate head).
	Checks func(ctx context.Context, left int, a LoopChecksArgs) LoopChecks
	// Backoff reads the budget the next poll spends (rate_backoff; via is graphql, rest or both): how many
	// pauses the next one lasts, and the seconds to wait for a reset instead, 0 for none.
	Backoff func(via string) (times, wait int)
	// Reset reads when the budget (core or graphql) resets, if it is spent: its epoch and UTC time.
	Reset func(ctx context.Context, left int, budget string) (epoch int64, at string, ok bool)
	// Transient says whether an error, its paths stripped, is worth retrying (merge.TransientFold).
	Transient func(err string) bool
	// Jitter is $RANDOM % n.
	Jitter func(n int) int
	// RedScan is the ladder's scan of a red head, under the time left.
	RedScan func(ctx context.Context, left int, head, branch string)
}

// loopWait is one wait's state, bash's locals.
type loopWait struct {
	d        LoopDeps
	a        LoopArgs
	start    time.Time
	limit    int
	head     string
	branch   string
	base     string
	expect   *LoopExpect
	unknown  bool
	missed   int
	empty    int // when the first read that found no check runs came
	unstart  int // when the first read that found an expected workflow with no run came
	stale    int // when the first read that found another head than --head's came
	last     string
	what     string
	noted    string
	backoff  int
	resetted bool // the one wait for a spent budget's reset is spent
}

// LoopShare is the poll cache's max age: under the shorter of a poll and a retry pause, so a lone wait
// never reads its own entry; 0, off, for a pause of 1 s or less and for merge's own wait (Fresh).
func LoopShare(a LoopArgs) int {
	s := min(a.Poll, a.Retry) - 1
	if s < 0 || a.Fresh {
		return 0
	}
	return s
}

// Loop is wait_pr's loop, rule for rule: each pass reads the PR by the GraphQL pass, its head when it has
// none or the mergeable state was UNKNOWN, and its checks, until they are green (0), red (1), or the wait
// ends (2), on a deadline, a grace, an error that is not transient or one transient too many. Each
// pending pause doubles while every pending check stays queued, up to the cap, and stretches for a low
// budget. Its times are whole seconds, as bash's SECONDS.
func Loop(ctx context.Context, d LoopDeps, a LoopArgs) int {
	w := &loopWait{d: d, a: a, start: d.Now(), limit: a.Limit, empty: loopNone, unstart: loopNone,
		stale: loopNone, backoff: a.Poll}
	share := LoopShare(a)
	for {
		if ctx.Err() != nil {
			return LoopStopped
		}
		pause, code, done := w.pass(ctx, share)
		if done {
			return code
		}
		if pause.again {
			continue
		}
		left := w.left()
		// A back-off that would end less than LoopEdge before the deadline is cut to end there, when that
		// still leaves a poll or more, so the stretch before the deadline gets a read.
		if pause.grown && left-pause.secs < LoopEdge && left-LoopEdge >= a.Poll {
			pause.secs = left - LoopEdge
		}
		// A pause that reaches the deadline ends the wait there: a read past it could exit 0 late.
		if pause.secs >= left {
			if left > 0 {
				if code, done := w.nap(ctx, left); done {
					return code
				}
			}
			if ctx.Err() != nil {
				return LoopStopped
			}
			return w.fail(fmt.Sprintf("timed out after %ds, %s", w.elapsed(), w.what))
		}
		if code, done := w.nap(ctx, pause.secs); done {
			return code
		}
	}
}

// nap is the pause of secs: done, with the wait's exit, when ctx ended it (LoopStopped) or it could
// not run (2).
func (w *loopWait) nap(ctx context.Context, secs int) (int, bool) {
	err := w.d.Sleep(ctx, secs)
	switch {
	case ctx.Err() != nil:
		return LoopStopped, true
	case err != nil:
		return w.fail("the pause between reads could not run: " + err.Error()), true
	}
	return 0, false
}

// loopPause is the pause after a pass, and whether it grew past a poll (a back-off or the budget).
// again is bash's continue: the next pass starts at once.
type loopPause struct {
	secs  int
	grown bool
	again bool
}

func (w *loopWait) elapsed() int { return int(w.d.Now().Sub(w.start) / time.Second) }
func (w *loopWait) left() int    { return w.limit - w.elapsed() }

// fail is wait_pr_fail: the end for anything but green or red, exit 2.
func (w *loopWait) fail(why string) int {
	_, _ = fmt.Fprintf(w.d.Stderr, "swarm: wait-pr: %s\n", why)
	return 2
}

// timedOut is the end at the deadline with no read after it.
func (w *loopWait) timedOut() int {
	return w.fail(fmt.Sprintf("timed out after %ds%s", w.elapsed(), loopAfter(", ", w.what)))
}

// pass is one pass of the loop: its pause, or its exit code with done.
func (w *loopWait) pass(ctx context.Context, share int) (loopPause, int, bool) {
	left := w.left()
	if left <= 0 {
		return loopPause{}, w.timedOut(), true
	}
	rc, via := 0, "rest"
	p := w.d.Poll(ctx, left, LoopPollArgs{Head: w.head, Expect: w.expect})
	if p.Answered {
		via = "graphql"
	} else if p.Cut {
		rc = 142
	}
	if p.Replied {
		via = "both"
	}
	if !p.Answered && rc == 0 {
		if left = w.left(); left <= 0 {
			return loopPause{}, w.timedOut(), true
		}
	}
	why := ""
	if rc == 0 && (w.head == "" || w.unknown) {
		var again, done bool
		var code int
		rc, why, again, code, done = w.readHead(ctx, left, p)
		if done {
			return loopPause{}, code, true
		}
		if again {
			return loopPause{again: true}, 0, false
		}
	}
	aged := 0
	if rc == 0 {
		if w.left() <= 0 {
			return loopPause{}, w.timedOut(), true
		}
		rc, why, aged = w.readChecks(ctx, p, share, &via)
	}
	switch rc {
	case 0:
		_, _ = fmt.Fprintf(w.d.Stdout, "green:\n  %s\n", strings.ReplaceAll(why, "; ", "\n  "))
		w.d.FirstGreen(w.a.Repo, w.a.N, w.branch, w.head)
		return loopPause{}, 0, true
	case 1:
		_, _ = fmt.Fprintf(w.d.Stdout, "red: %s\n", why)
		if left := w.left(); left > 0 {
			w.d.RedScan(ctx, left, w.head, w.branch)
		}
		return loopPause{}, 1, true
	case 2:
		return w.pending(why, via, aged)
	case 142:
		if ctx.Err() != nil {
			return loopPause{}, LoopStopped, true
		}
		of := w.head
		if of == "" {
			of = "the head of " + w.a.URL
		}
		return loopPause{}, w.fail(fmt.Sprintf("timed out after %ds: a read of %s did not return%s", w.elapsed(), of, loopAfter("; ", w.what))), true
	}
	return w.failed(ctx, rc, why)
}

// readHead reads the head when the wait has none or its mergeable state was UNKNOWN. It returns the
// pass's rc and why so far; again when the pass is over with nothing to judge (the next pass reads the
// checks); or the wait's exit code with done.
func (w *loopWait) readHead(ctx context.Context, left int, p LoopPoll) (rc int, why string, again bool, code int, done bool) {
	h := w.d.Head(ctx, left, LoopHeadPass{Polled: p.Answered, Line: p.Head, Rest: p.Spent, Head: w.head,
		Stale: w.stale, Now: w.elapsed()})
	w.stale = h.Stale
	switch h.Kind {
	case LoopHeadBehind:
		return 2, h.Why, false, 0, false
	case LoopHeadEnded:
		return 0, "", false, w.fail(h.Why), true
	case LoopHeadCut:
		return 142, "", false, 0, false
	case LoopHeadUnread:
		return 3, h.Why, false, 0, false
	}
	w.unknown, w.base = h.Unknown, h.Base
	if w.head == "" {
		w.head, w.branch, w.missed = h.Oid, h.Ref, 0
		_, _ = fmt.Fprintf(w.d.Stdout, "head %s\n", w.head)
		if loopWhole.MatchString(h.Changed) {
			w.expect = &LoopExpect{Base: h.Base, Changed: h.Changed}
		}
	}
	// A pass whose poll judged the head goes on to its verdict: the read the next pass would make.
	return 0, "", !w.unknown && !p.Judged, 0, false
}

// readChecks is the pass's verdict on the head: the GraphQL pass's when it judged, else the check read's.
// It prints a `not waited on:` line once, until it changes.
func (w *loopWait) readChecks(ctx context.Context, p LoopPoll, share int, via *string) (rc int, why string, aged int) {
	if p.Judged {
		rc, why = p.RC, p.Why
	} else {
		if p.Answered {
			*via = "both"
		}
		c := w.d.Checks(ctx, w.left(), LoopChecksArgs{Head: w.head, Expect: w.expect, Share: share})
		rc, why = c.RC, c.Out
		if share > 0 && c.Aged > 0 {
			aged = c.Aged
		}
	}
	why = strings.TrimRight(why, "\n") // $( ) drops the trailing newlines
	if first, note, ok := strings.Cut(why, "\n"); ok {
		why = first
		if note != "" && note != w.noted {
			_, _ = fmt.Fprintln(w.d.Stdout, note)
			w.noted = note
		}
	}
	if rc == 2 && w.unknown {
		why += "; mergeable state UNKNOWN"
	}
	return rc, why, aged
}

// pending judges a pending verdict: the graces, the line on a change, the back-off and the budget.
func (w *loopWait) pending(why, via string, aged int) (loopPause, int, bool) {
	w.missed = 0
	if strings.Contains("; "+why+"; ", "; no check runs; ") {
		if w.empty == loopNone {
			w.empty = w.elapsed()
		}
		if took := w.elapsed() - w.empty; took >= w.a.Grace {
			return loopPause{}, w.fail(fmt.Sprintf("no check runs on %s after %ds (%s)", loopShort(w.head), took, why)), true
		}
	}
	// ci_gate ends each pending run's item with its status, " (queued)" while no runner has it.
	gone, names, queued := " (no run on "+loopShort(w.head)+")", []string{}, true
	for _, item := range strings.Split(why, "; ") {
		if name, ok := strings.CutSuffix(item, gone); ok {
			names = append(names, name)
		}
		if !strings.HasSuffix(item, " (queued)") {
			queued = false
		}
	}
	if missing := strings.Join(names, ", "); missing != "" {
		if w.unstart == loopNone {
			w.unstart = w.elapsed()
		}
		if took := w.elapsed() - w.unstart; took >= w.a.Grace {
			return loopPause{}, w.fail(fmt.Sprintf("%s: a pull_request into %s runs it, but it has no run on %s after %ds (%s)",
				missing, w.base, loopShort(w.head), took, why)), true
		}
	}
	if why != w.last {
		_, _ = fmt.Fprintf(w.d.Stdout, "pending: %s\n", why)
	}
	// All queued and unchanged since the read before: twice the last pause, up to the cap, never under a
	// poll. Anything else: a poll.
	if queued && why == w.last {
		w.backoff = max(min(w.backoff*2, w.a.Cap), w.a.Poll)
	} else {
		w.backoff = w.a.Poll
	}
	pause := loopPause{secs: w.backoff, grown: w.backoff > w.a.Poll}
	w.last, w.what = why, "still pending: "+why
	times, wait := 1, 0
	if !w.a.Fresh {
		times, wait = w.d.Backoff(via)
	}
	if wait > 0 {
		pause = loopPause{secs: wait, grown: true}
		w.shift(wait)
		return pause, 0, false
	}
	if times != 1 {
		pause = loopPause{secs: pause.secs * times, grown: true}
	}
	// A shared read <aged> seconds old stood in: the next poll comes that much sooner, in step with it.
	if aged > 0 && aged < pause.secs {
		pause.secs -= aged
	}
	return pause, 0, false
}

// shift moves the graces, and the default deadline, by a wait for the budget: the budget ran out, not CI.
func (w *loopWait) shift(secs int) {
	for _, at := range []*int{&w.empty, &w.unstart, &w.stale} {
		if *at != loopNone {
			*at += secs
		}
	}
	if !w.a.Bounded {
		w.limit += secs
	}
}

// failed judges a read's error: a spent budget waited out once, a transient error retried LoopTries
// times in a row, anything else the end.
func (w *loopWait) failed(ctx context.Context, rc int, why string) (loopPause, int, bool) {
	err := loopPaths.ReplaceAllString(why, "")
	lower := strings.ToLower(err)
	limited := strings.Contains(lower, "rate limit")
	if !w.resetted && limited && !strings.Contains(lower, "secondary rate limit") {
		budget := "core"
		if strings.Contains(lower, "graphql") {
			budget = "graphql"
		}
		if epoch, at, ok := w.d.Reset(ctx, w.left(), budget); ok {
			return w.waitReset(epoch, at)
		}
	}
	if w.d.Transient(err) {
		if w.missed++; w.missed <= LoopTries {
			_, _ = fmt.Fprintf(w.d.Stdout, "retrying after %s\n", why)
			w.what = "last error: " + why
			pause := w.a.Retry
			// A rate limit with the budget left waits up to half again, so waits started together spread.
			if limited {
				pause += w.d.Jitter(w.a.Retry/2 + 1)
			}
			return loopPause{secs: pause}, 0, false
		}
	}
	if why == "" {
		why = fmt.Sprintf("ci_gate failed (exit %d)", rc)
	}
	return loopPause{}, w.fail(why), true
}

// waitReset is the one wait for a spent budget's reset, which starts the transient count over; past a
// --timeout deadline it ends the wait at once.
func (w *loopWait) waitReset(epoch int64, at string) (loopPause, int, bool) {
	w.resetted, w.missed = true, 0
	pause := max(int(epoch-w.d.Now().Unix())+1, 1)
	w.what = "rate limited until " + at
	w.shift(pause)
	if w.a.Bounded && pause >= w.left() {
		return loopPause{}, w.fail(fmt.Sprintf("rate limited: GitHub's API budget resets at %s, past --timeout %ds", at, w.limit)), true
	}
	_, _ = fmt.Fprintf(w.d.Stdout, "rate limited: GitHub's API budget resets at %s; waiting until then\n", at)
	return loopPause{secs: pause}, 0, false
}

// loopAfter is ${v:+<sep>${v}}: sep and v, or nothing for an empty v.
func loopAfter(sep, v string) string {
	if v == "" {
		return ""
	}
	return sep + v
}

// loopShort is ${head:0:7}.
func loopShort(head string) string { return head[:min(len(head), 7)] }
