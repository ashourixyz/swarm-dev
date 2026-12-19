package merge

import (
	"bytes"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// The rate-limit tests run queued on a clock that starts at queueStart and moves only by each
// sleep's length, with a poll of 0, so the clock moves only for a rate-limit wait. A run past
// queuedRateSleepCap sleeps is stopped by a TERM, so a wait that never ends ends the test.

// queuedRateSecs is the CI deadline the tests pass: the turn bound is six times it.
const queuedRateSecs = 600

// queuedRateGroupEnd is the deadline of a merge group seen running at the first read.
const queuedRateGroupEnd = queueStart + float64(WaitLimit/time.Second)

// queuedRateSleepCap is the most sleeps a test lets a run make before it sends the TERM.
const queuedRateSleepCap = 60

// queuedRateAhead is how far ahead of each wait's start the tests' spent budget resets.
const queuedRateAhead = 900

// The gh errors the tests' reads fail with: a spent budget's, a secondary limit's and a bad gateway's.
const (
	queuedRateSpentText     = "GraphQL: API rate limit already exceeded for user ID 1."
	queuedRateSecondaryText = "GraphQL: You have exceeded a secondary rate limit. Please wait a few minutes before you try again."
	queuedRateGatewayText   = "HTTP 502: Bad Gateway (https://api.github.com/graphql)"
	queuedRateMutationText  = "GraphQL: API rate limit exceeded for user ID 1."
)

// queuedRateArgs is the budget read's argv.
var queuedRateArgs = []string{"api", "rate_limit"}

// queuedRateRefused is a read of PR 12 that gh fails with text.
func queuedRateRefused(text string) recorded {
	return recorded{args: readArgs("12"), result: failed(1, text+"\n")}
}

// queuedRateBudget is the budget read's answer: GraphQL's remaining and its reset in epoch seconds.
func queuedRateBudget(remaining int, reset int64) recorded {
	return recorded{args: queuedRateArgs, result: answered(`{"resources": {"core": {"limit": 5000, "remaining": 4000, "reset": 1}, ` +
		`"graphql": {"limit": 5000, "used": 5000, "remaining": ` + strconv.Itoa(remaining) + `, "reset": ` + strconv.FormatInt(reset, 10) + `}}}`)}
}

// queuedRateSpent is n budget reads, each spent with a reset queuedRateAhead after the start of
// its wait, for a clock that only those waits move: wait k starts (k-1) waits of queuedRateAhead+1
// seconds after queueStart.
func queuedRateSpent(n int) []recorded {
	var out []recorded
	for k := range n {
		out = append(out, queuedRateBudget(0, queueStart+int64(k)*(queuedRateAhead+1)+queuedRateAhead))
	}
	return out
}

// queuedRateLine is the wait's stderr line for a reset at the epoch second reset.
func queuedRateLine(reset int64) string {
	return "rate limited: GitHub's GraphQL budget resets at " + time.Unix(reset, 0).UTC().Format(time.RFC3339) +
		"; #12 stays queued with auto-merge on, and a push is seen only after the wait; waiting until then\n"
}

// queuedRateFailedLine is queued's line when three reads failing with text end the wait, both stop
// steps done.
func queuedRateFailedLine(text string) string {
	return "error " + pyWords("gh "+strings.Join(readArgs("12"), " ")+": "+text) + " (3 reads in a row failed)\n" + bothStopped + "\n"
}

// queuedRateInGroup is a read of PR 12 in the queue with its merge group's CI running, so the run sets
// both deadlines.
var queuedRateInGroup = queueRead(`, "isInMergeQueue": true, "autoMergeRequest": {"enabledAt": "2026-12-05T10:00:00Z"}, ` +
	`"mergeQueueEntry": {"state": "AWAITING_CHECKS", "headCommit": {"oid": "G1"}}`)

// queuedRateClock is the tests' clock, with the TERM past queuedRateSleepCap sleeps.
func queuedRateClock(stops *fakeStops) *testClock {
	return &testClock{at: time.Unix(queueStart, 0), onSleep: func(n int) {
		if n > queuedRateSleepCap {
			stops.signal("SIGTERM")
		}
	}}
}

// queuedRateDeadlines is a wait's turnEnd and end, and how far its rate-limit waits have moved them.
type queuedRateDeadlines struct {
	turnEnd, end float64
	moved        time.Duration
}

// queuedRateRun runs queued as queuedMode builds it, `queued o/r 12 <qHead> main <queueStart>
// <queuedRateSecs> 0`, and gives what it printed, as runMode prints it, and the wait's deadlines as
// they stood when it started its gh call number at, before that call's answer could move them.
func queuedRateRun(host *seqHost, stops *fakeStops, clock *testClock, at int) (printed, queuedRateDeadlines) {
	var stdout, stderr bytes.Buffer
	d := Deps{Host: host, Stdout: &stdout, Stderr: &stderr, Now: clock.now, Sleep: clock.sleep,
		StopContext: stops.context, IgnoreStops: func(f func()) { f() }}
	w := &queuedWait{h: hostCalls{host}, d: d, repo: "o/r", n: "12", head: qHead, base: "main",
		since: queueStart, secs: queuedRateSecs, poll: 0, last: "not read yet"}
	var seen queuedRateDeadlines
	before := host.onCall
	host.onCall = func(n int) {
		if n == at {
			seen = queuedRateDeadlines{w.turnEnd, w.end, w.rateMoved}
		}
		if before != nil {
			before(n)
		}
	}
	code, err := w.run()
	if err != nil {
		code = fail(&stdout, err)
	}
	return printed{code, stdout.String(), stderr.String()}, seen
}

// queuedRateCheck fails the test unless the run printed want and made the calls kinds names, with
// "rate" for the budget read.
func queuedRateCheck(t *testing.T, host *seqHost, got, want printed, kinds ...string) {
	t.Helper()
	if got != want {
		t.Errorf("queued printed %+v\nwant %+v", got, want)
	}
	var have []string
	for _, k := range host.kinds() {
		have = append(have, strings.Replace(k, Repr(queuedRateArgs), "rate", 1))
	}
	if !slices.Equal(have, kinds) {
		t.Errorf("queued made the calls %q\nwant %q", have, kinds)
	}
}

// queuedRateSleeps fails the test unless the clock slept want, in order.
func queuedRateSleeps(t *testing.T, clock *testClock, want ...time.Duration) {
	t.Helper()
	clock.mu.Lock()
	defer clock.mu.Unlock()
	if !slices.Equal(clock.sleeps, want) {
		t.Errorf("queued slept %v; want %v", clock.sleeps, want)
	}
}

// A read refused on a spent GraphQL budget waits out the reset with the PR left queued, and the
// next read decides. If the read counted as failed, as before, the run would print no wait line and
// make no budget read; if it stopped the PR, it would turn auto-merge off; if the wait did not move
// the deadlines, turnEnd and end would stand where they were. Each goes red.
func TestQueuedRateWaitsOutASpentBudget(t *testing.T) {
	stops := &fakeStops{}
	clock := queuedRateClock(stops)
	host := &seqHost{t: t, answers: append([]recorded{queuedRateInGroup, queuedRateRefused(queuedRateSpentText), mergedRead}, queuedRateSpent(1)...)}
	got, seen := queuedRateRun(host, stops, clock, 4)
	queuedRateCheck(t, host, got, printed{queuedMerged, "merged M1\n", "rate limited: GitHub's GraphQL budget resets at 2026-12-05T10:35:30Z; " +
		"#12 stays queued with auto-merge on, and a push is seen only after the wait; waiting until then\n"}, "read", "read", "rate", "read")
	queuedRateSleeps(t, clock, 0, (queuedRateAhead+1)*time.Second)
	want := queuedRateDeadlines{queueStart + queuedRateSecs*turns + queuedRateAhead + 1, queuedRateGroupEnd + queuedRateAhead + 1,
		(queuedRateAhead + 1) * time.Second}
	if seen != want {
		t.Errorf("the read after the wait found the deadlines %+v; want %+v, each 901 s past where it stood before the wait", seen, want)
	}
}

// A wait for the reset is no failed read and starts the count of failed reads again: two failed
// reads, three on a spent budget and two more failed ones leave the PR queued. If a rate-limited read
// counted, or the wait left the count where it was, a third failed read in a row would stop the PR:
// this goes red.
func TestQueuedRateWaitIsNoFailedRead(t *testing.T) {
	stops := &fakeStops{}
	clock := queuedRateClock(stops)
	gateway, spent := queuedRateRefused(queuedRateGatewayText), queuedRateRefused(queuedRateSpentText)
	reads := []recorded{queuedRateInGroup, gateway, gateway, spent, spent, spent, gateway, gateway, mergedRead}
	host := &seqHost{t: t, answers: append(reads, queuedRateSpent(3)...)}
	got, _ := queuedRateRun(host, stops, clock, 0)
	var line string
	for k := range 3 {
		line += queuedRateLine(queueStart + int64(k)*(queuedRateAhead+1) + queuedRateAhead)
	}
	queuedRateCheck(t, host, got, printed{queuedMerged, "merged M1\n", line},
		"read", "read", "read", "read", "rate", "read", "rate", "read", "rate", "read", "read", "read")
}

// Once the waits have moved the deadlines past WaitLimit in all, a read on a spent budget counts as
// failed, so three more stop the PR: sixteen waits of 901 s pass the 4 hours. If the waits had no
// bound of their own, the run would wait until the test's TERM; if the bound came a wait sooner or
// later, the budget reads would number fifteen or seventeen. Either goes red.
func TestQueuedRateWaitsEndPastWaitLimit(t *testing.T) {
	stops := &fakeStops{}
	clock := queuedRateClock(stops)
	waits := int(WaitLimit/((queuedRateAhead+1)*time.Second)) + 1
	host := &seqHost{t: t, answers: append(append([]recorded{queuedRateInGroup, queuedRateRefused(queuedRateSpentText)}, queuedRateSpent(waits)...), stopSteps...)}
	got, seen := queuedRateRun(host, stops, clock, 2*waits+2)
	kinds := []string{"read"}
	for range waits {
		kinds = append(kinds, "read", "rate")
	}
	kinds = append(kinds, "read", "read", "read", "autoOff", "dequeue")
	var line string
	for k := range waits {
		line += queuedRateLine(queueStart + int64(k)*(queuedRateAhead+1) + queuedRateAhead)
	}
	queuedRateCheck(t, host, got, printed{ciError, queuedRateFailedLine(queuedRateSpentText), line}, kinds...)
	if want := time.Duration(waits) * (queuedRateAhead + 1) * time.Second; seen.moved != want || want <= WaitLimit {
		t.Errorf("the read after the last wait found the deadlines moved %v in all; want %v, past WaitLimit, %v", seen.moved, want, WaitLimit)
	}
}

// A reset further ahead than GraphQL's hour and a minute is no reset GitHub gives: the read counts as
// failed, and three end the wait with both stop steps. One at the edge is waited out. If queued took
// any reset, or bounded it a second sooner, one of these goes red.
func TestQueuedRateResetPastAnHourCounts(t *testing.T) {
	edge := int64(rateResetMax / time.Second)
	t.Run("one second past the edge", func(t *testing.T) {
		stops := &fakeStops{}
		host := &seqHost{t: t, answers: append([]recorded{queuedRateInGroup, queuedRateRefused(queuedRateSpentText),
			queuedRateBudget(0, queueStart+edge+1)}, stopSteps...)}
		got, _ := queuedRateRun(host, stops, queuedRateClock(stops), 0)
		queuedRateCheck(t, host, got, printed{ciError, queuedRateFailedLine(queuedRateSpentText), ""},
			"read", "read", "rate", "read", "rate", "read", "rate", "autoOff", "dequeue")
	})
	t.Run("at the edge", func(t *testing.T) {
		stops := &fakeStops{}
		clock := queuedRateClock(stops)
		host := &seqHost{t: t, answers: []recorded{queuedRateInGroup, queuedRateRefused(queuedRateSpentText), mergedRead,
			queuedRateBudget(0, queueStart+edge)}}
		got, _ := queuedRateRun(host, stops, clock, 0)
		queuedRateCheck(t, host, got, printed{queuedMerged, "merged M1\n", queuedRateLine(queueStart + edge)}, "read", "read", "rate", "read")
		queuedRateSleeps(t, clock, 0, time.Duration(edge+1)*time.Second)
	})
}

// A limit with budget left is GitHub's secondary one, whether its words say so or the budget read
// shows GraphQL points left: three such reads do not stop the PR, each next read comes a minute
// later, and no deadline moves. If such a read counted, the third would stop the PR; if the nap
// stayed poll's, the sleeps would be 0; if the deadlines moved, turnEnd would not stand where it
// started. Each goes red, and so does a budget read made for words that already say secondary.
func TestQueuedRateSecondaryLimitWaitsAMinute(t *testing.T) {
	for _, c := range []struct {
		name  string
		text  string
		extra []recorded
		kinds []string
	}{
		{"its words say secondary", queuedRateSecondaryText, nil, []string{"read", "read", "read", "read", "read"}},
		{"the budget read shows points left", queuedRateSpentText, []recorded{queuedRateBudget(5, queueStart+queuedRateAhead)},
			[]string{"read", "read", "rate", "read", "rate", "read", "rate", "read"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			stops := &fakeStops{}
			clock := queuedRateClock(stops)
			limited := queuedRateRefused(c.text)
			host := &seqHost{t: t, answers: append([]recorded{queuedRateInGroup, limited, limited, limited, mergedRead}, c.extra...)}
			got, seen := queuedRateRun(host, stops, clock, len(c.kinds))
			queuedRateCheck(t, host, got, printed{queuedMerged, "merged M1\n", ""}, c.kinds...)
			queuedRateSleeps(t, clock, 0, queuedRateSecondary, queuedRateSecondary, queuedRateSecondary)
			if want := (queuedRateDeadlines{queueStart + queuedRateSecs*turns, queuedRateGroupEnd, 0}); seen != want {
				t.Errorf("the last read found the deadlines %+v; want %+v, unmoved", seen, want)
			}
		})
	}
}

// A budget read queued cannot read leaves the read counted as failed, as before the wait, so three
// of a kind stop the PR with both steps (exit 3). If any of these waited, or ended the wait as an
// error with the PR still queued, as a cut read returned up would, this goes red.
func TestQueuedRateUnreadableBudgetCounts(t *testing.T) {
	for _, c := range []struct {
		name   string
		answer iface.GhResult
	}{
		{"gh exits 1", failed(1, "HTTP 502: Bad Gateway (https://api.github.com/rate_limit)\n")},
		{"gh cannot start", iface.GhResult{NoStart: errQueuedRateNoStart}},
		{"cut short", iface.GhResult{Exit: -1, CutShort: true}},
		{"not UTF-8", answered("{\"resources\": \xff}")},
		{"not JSON", answered("rate limit")},
		{"no graphql field", answered(`{"resources": {"core": {"limit": 5000, "remaining": 0, "reset": 1796466930}}}`)},
		{"no reset", answered(`{"resources": {"graphql": {"limit": 5000, "remaining": 0}}}`)},
	} {
		t.Run(c.name, func(t *testing.T) {
			stops := &fakeStops{}
			host := &seqHost{t: t, answers: append([]recorded{queuedRateInGroup, queuedRateRefused(queuedRateSpentText),
				{args: queuedRateArgs, result: c.answer}}, stopSteps...)}
			got, _ := queuedRateRun(host, stops, queuedRateClock(stops), 0)
			queuedRateCheck(t, host, got, printed{ciError, queuedRateFailedLine(queuedRateSpentText), ""},
				"read", "read", "rate", "read", "rate", "read", "rate", "autoOff", "dequeue")
		})
	}
}

// errQueuedRateNoStart is why the tests' gh cannot start.
var errQueuedRateNoStart = errors.New(`exec: "gh": executable file not found in $PATH`)

// A TERM during the budget read cuts it short, and one during the wait for the reset ends that wait:
// either way the run stops the PR with both steps (exit 7). The same stop on a spent budget, whose
// two steps both fail, names each failure and what is left by hand. If the budget read ran on a
// context the TERM does not end, it would not be cut; if a cut read were taken as unreadable, the
// run would read the PR again; if the wait slept on, it would hold the stop until the test's bound.
// Each goes red.
func TestQueuedRateStopDuringTheWait(t *testing.T) {
	spentStop := []recorded{mutation(autoOff, failed(1, queuedRateMutationText+"\n")), mutation(dequeue, failed(1, queuedRateMutationText+"\n"))}
	spentLine := "disablePullRequestAutoMerge failed (gh api graphql -f id=PR_1 -f " + autoOff + ": " + queuedRateMutationText + "); " +
		"dequeuePullRequest failed (gh api graphql -f id=PR_1 -f " + dequeue + ": " + queuedRateMutationText + "): " + byHand
	for _, c := range []struct {
		name        string
		inSleep     bool
		steps       []recorded
		line, err   string
		budgetKinds string
	}{
		{"during the budget read", false, stopSteps, bothStopped, "", "rate (cut short)"},
		{"during the wait", true, stopSteps, bothStopped, queuedRateLine(queueStart + queuedRateAhead), "rate"},
		{"during the wait, both steps failing", true, spentStop, spentLine, queuedRateLine(queueStart + queuedRateAhead), "rate"},
	} {
		t.Run(c.name, func(t *testing.T) {
			stops, release := &fakeStops{}, make(chan struct{})
			var woke atomic.Bool
			t.Cleanup(func() { close(release) })
			clock := queuedRateClock(stops)
			host := &seqHost{t: t, answers: append(append([]recorded{queuedRateInGroup, queuedRateRefused(queuedRateSpentText)}, queuedRateSpent(1)...), c.steps...)}
			if c.inSleep {
				clock.onSleep = func(n int) {
					if n != 2 { // the first is the nap after the first read
						return
					}
					stops.signal("SIGTERM")
					select { // held until the test ends, but never past a short bound, so a broken wait still ends
					case <-release:
					case <-time.After(2 * time.Second):
					}
					woke.Store(true)
				}
			} else {
				host.onCall = func(n int) {
					if n == 3 {
						stops.signal("SIGTERM")
					}
				}
			}
			got, _ := queuedRateRun(host, stops, clock, 0)
			queuedRateCheck(t, host, got, printed{queuedStopped, "stopped by SIGTERM\n" + c.line + "\n", c.err},
				"read", "read", c.budgetKinds, "autoOff", "dequeue")
			if woke.Load() {
				t.Error("queued waited for the reset after the TERM; want the TERM to end the wait")
			}
		})
	}
}

// The first read after a wait for the reset is an ordinary read, so a head that moved meanwhile is
// caught there: open at another head is exit 5, with the stop, and merged at another head is exit 6.
// If the read after the wait were skipped or taken for the head checked, this goes red.
func TestQueuedRateMovedHeadAfterTheWait(t *testing.T) {
	const moved = "fff0000aaaa1111"
	elsewhere := `{"data": {"repository": {"pullRequest": {"id": "PR_1", "state": "%s", "headRefOid": "` + moved + `", ` +
		`"isInMergeQueue": %s, "autoMergeRequest": {"enabledAt": "2026-12-05T10:00:00Z"}, "mergeCommit": %s, "mergeQueueEntry": null}}}}`
	for _, c := range []struct {
		name, read, out string
		code            int
		stop            []recorded
		kinds           []string
	}{
		{"open", fmt.Sprintf(elsewhere, "OPEN", "true", "null"),
			"the head is fff0000, not abc1234, the head that was checked\n" + bothStopped + "\n", queuedMoved, stopSteps,
			[]string{"read", "read", "rate", "read", "autoOff", "dequeue"}},
		{"merged", fmt.Sprintf(elsewhere, "MERGED", "false", `{"oid": "M2abcdef99"}`),
			"merged at head fff0000, not abc1234, the head that was checked (merge commit M2abcde)\n", queuedElsewhere, nil,
			[]string{"read", "read", "rate", "read"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			stops := &fakeStops{}
			reads := []recorded{queuedRateInGroup, queuedRateRefused(queuedRateSpentText), {args: readArgs("12"), result: answered(c.read)}}
			host := &seqHost{t: t, answers: append(append(reads, queuedRateSpent(1)...), c.stop...)}
			got, _ := queuedRateRun(host, stops, queuedRateClock(stops), 0)
			queuedRateCheck(t, host, got, printed{c.code, c.out, queuedRateLine(queueStart + queuedRateAhead)}, c.kinds...)
		})
	}
}
