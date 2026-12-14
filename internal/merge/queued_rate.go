package merge

// queued's answer to a read that GitHub's rate limit refused. A spent GraphQL budget is waited out
// with the PR still queued and auto-merge still on, so the read does not count as failed: three
// failed reads would stop the PR, and the stop's own mutations would fail on that budget too. A limit
// with budget left (GitHub's secondary, per-minute one) is not counted either, and the next read comes
// a minute later. Any answer queued cannot read leaves the read counted as failed, as before.

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// queuedRateWords is what a read's error says when a rate limit refused it, in any case. queueQuery
// holds no such words, so they come from gh's own error.
const queuedRateWords = "rate limit"

// queuedRateSecondaryWords is what GitHub's secondary limit says, in any case: its budget is not what
// ran out.
const queuedRateSecondaryWords = "secondary rate limit"

// rateResetMax is the furthest ahead a GraphQL budget can reset: GraphQL's window of an hour, plus a
// minute for the clocks to differ. A reset further ahead is no reset GitHub gives, so queued cannot
// read it.
const rateResetMax = time.Hour + time.Minute

// queuedRateSecondary is the shortest nap after a secondary limit: GitHub asks for at least a minute.
const queuedRateSecondary = time.Minute

// queuedRateSlack is how long past the reset the wait lasts, so the next read meets the new budget.
const queuedRateSlack = time.Second

// queuedRateRead bounds the one `gh api rate_limit` read.
const queuedRateRead = 30 * time.Second

// queuedRateTurn is what a read leaves of its turn's nap.
type queuedRateTurn int

const (
	queuedRatePoll   queuedRateTurn = iota // the nap is poll's, as ever, and a failed read counts
	queuedRateWaited                       // a spent budget was waited out, in place of the nap; the read does not count
	queuedRateSlowed                       // a limit with budget left: the nap is a minute at least; the read does not count
)

// queuedRateLimited sorts a read that failed with unread. A spent budget, as one `gh api rate_limit` read
// names it, is waited out here, before the deadline check, so a stop that check makes meets the new
// budget: queuedRateWaited. A secondary limit, or a budget left, is queuedRateSlowed. Anything else is
// queuedRatePoll, and the read counts as failed: an error with no rate limit in its words, an answer
// queuedRateReset cannot read, a poll nap refuses, or a wait whose rate-limit waits have already moved
// the deadlines past WaitLimit in all, so the Go has a bound of its own when bash runs no timer. It
// returns an error only when the stop context ends during the rate_limit read or the wait, and run
// then stops the PR.
func (w *queuedWait) queuedRateLimited(ctx context.Context, unread *Err) (queuedRateTurn, error) {
	text := strings.ToLower(unread.Error())
	poll, err := sleepLength(w.poll)
	switch {
	case !strings.Contains(text, queuedRateWords) || w.rateMoved > WaitLimit || err != nil:
		return queuedRatePoll, nil
	case strings.Contains(text, queuedRateSecondaryWords):
		return queuedRateSlowed, nil
	}
	reset, spent, ok := w.h.queuedRateReset(ctx, w.d.Now())
	if s := stoppedBy(ctx); s != nil {
		return queuedRatePoll, s
	}
	switch {
	case !ok:
		return queuedRatePoll, nil
	case !spent:
		return queuedRateSlowed, nil
	}
	pause := max(poll, reset.Add(queuedRateSlack).Sub(w.d.Now()))
	at := reset.UTC().Format(time.RFC3339)
	// The wait goes on whether or not stderr takes the line.
	_, _ = fmt.Fprintf(w.d.Stderr, "rate limited: GitHub's GraphQL budget resets at %s; #%s stays queued with auto-merge on, "+
		"and a push is seen only after the wait; waiting until then\n", at, w.n)
	w.rateMoved += pause
	w.turnEnd += pause.Seconds()
	if w.end != 0 {
		w.end += pause.Seconds()
	}
	w.last, w.missed = "rate limited until "+at, 0
	return queuedRateWaited, w.queuedRateNap(ctx, pause)
}

// queuedRateTurnNap is the turn's nap: poll's for queuedRatePoll, none once a spent budget was waited
// out, and poll's or queuedRateSecondary, whichever is longer, after a secondary limit.
func (w *queuedWait) queuedRateTurnNap(ctx context.Context, turn queuedRateTurn) error {
	switch turn {
	case queuedRateWaited:
		return nil
	case queuedRateSlowed:
		poll, err := sleepLength(w.poll)
		if err != nil {
			return err
		}
		return w.queuedRateNap(ctx, max(poll, queuedRateSecondary))
	}
	return w.nap(ctx)
}

// queuedRateNap is nap for a length of its own: Deps.Sleep in the background, and a return at
// whichever ends first, the sleep or the stop context.
func (w *queuedWait) queuedRateNap(ctx context.Context, d time.Duration) error {
	slept := make(chan struct{})
	go func() {
		w.d.Sleep(d)
		close(slept)
	}()
	select {
	case <-slept:
	case <-ctx.Done():
	}
	if s := stoppedBy(ctx); s != nil {
		return s
	}
	return nil
}

// queuedRateAnswer is the part of `gh api rate_limit`'s answer that queuedRateReset reads.
type queuedRateAnswer struct {
	Resources struct {
		GraphQL *struct {
			Remaining *int64 `json:"remaining"`
			Reset     *int64 `json:"reset"`
		} `json:"graphql"`
	} `json:"resources"`
}

// queuedRateReset is GitHub's GraphQL budget as one `gh api rate_limit` read gives it: when it resets,
// and whether it is spent (remaining 0). ok is false when queued cannot read it: the read fails,
// cannot start, is cut short (by ctx or by its own queuedRateRead bound), is not UTF-8, or cannot be
// parsed, or the reset is more than rateResetMax after now. The read costs neither budget.
//
// It is a second copy of bin/lib/merge.sh's rate_reset, whose Go port goes in internal/ghrate: a
// protected package imports no other package of the module, so it cannot use that one.
func (h hostCalls) queuedRateReset(ctx context.Context, now time.Time) (reset time.Time, spent, ok bool) {
	read, cancel := context.WithTimeout(ctx, queuedRateRead)
	defer cancel()
	out, err := h.gh(read, "api", "rate_limit")
	if err != nil {
		return time.Time{}, false, false
	}
	var answer queuedRateAnswer
	if json.Unmarshal([]byte(out), &answer) != nil {
		return time.Time{}, false, false
	}
	g := answer.Resources.GraphQL
	switch {
	case g == nil || g.Remaining == nil || g.Reset == nil || *g.Remaining < 0:
		return time.Time{}, false, false
	case *g.Remaining > 0:
		return time.Time{}, false, true
	}
	reset = time.Unix(*g.Reset, 0)
	if reset.Sub(now) > rateResetMax {
		return time.Time{}, false, false
	}
	return reset, true, true
}
