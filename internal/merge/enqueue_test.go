package merge

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// The wants of the QueueEnqueue cases are bash's: queueEnqueueBash is merge_pr's queue branch
// (bin/lib/merge.sh:1386-1410, eval'd as it stands) with queue_merge and queue_flake as they are, run on
// stand-in steps that log each call, and a stand-in swarm binary for ci_gate. Each section is one run's
// stdout, the harness's REFUSED, LANDED or END line and exit, then the calls in order, each <since>
// shown as SINCE. The PR has the harness and the command that ran it. A refusal's "free lock" is
// bash's EXIT trap; here it is the refusal path's free of QueueEnqueueOut.Lock.

const (
	queueEnqueueHead  = "1111111111111111111111111111111111111111"
	queueEnqueueOwn   = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	queueEnqueueBatch = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	queueEnqueueOther = "2222222222222222222222222222222222222222"
	queueEnqueueStop  = "auto-merge is off and it is out of the merge queue"
	queueEnqueueDQ    = "dequeued (failed_checks): test (failure) https://github.com/o/r/actions/runs/1/job/2 on the merge group's commit ccccccc"
	queueEnqueueNever = "never read as queued or waiting for auto-merge\n" + queueEnqueueStop
)

// queueEnqueueSince is the clock the cases run at, which ci_gate queued gets as <since>.
var queueEnqueueSince = time.Unix(1796466030, 0)

// queueEnqueueAnswer is one ci_gate answer: its exit and stdout, or, with block, a wait until the
// context ends (queued then stops the PR, exit 7) or 3 s pass (exit 3), as the harness's gate does.
type queueEnqueueAnswer struct {
	rc    int
	out   string
	block bool
}

// queueEnqueueFake is the stand-in steps, gh and ci_gate modes, answering as the harness's do.
type queueEnqueueFake struct {
	calls        []string
	looks, takes []string // each answer in turn; past the last, a look says nothing and a take refuses
	red          string   // red_base's refusal, at its redAt'th call (1 when 0)
	redAt        int
	moved, qe    string // release_moved's refusal, QueueEmpty's error
	state, oid   string // merged_state's
	mergeFail    map[int]string
	view         string
	viewRC       int
	queued       []queueEnqueueAnswer // each queued call's, in turn; past the last, an error
	requeue      queueEnqueueAnswer
	pushed       queueEnqueueAnswer
	stopAt       string // where the caller's stop lands: merge (the enqueue), clock (the time's re-read), wait
	cancel       context.CancelCauseFunc
	only         string
	upgrade      bool
	resolved     []string // each head Resolve makes, in turn; past the last, it makes none
	ci, prNow    string   // the refusals of a resolved head's CI wait and of the PR's read after it; prNow landed: it merged
	dropped      string   // the dropped-lines hold's refusal
}

func (f *queueEnqueueFake) log(format string, a ...any) {
	f.calls = append(f.calls, fmt.Sprintf(format, a...))
}

func (f *queueEnqueueFake) count(prefix string) int {
	n := 0
	for _, c := range f.calls {
		if strings.HasPrefix(c, prefix) {
			n++
		}
	}
	return n
}

func queueEnqueuePop(list *[]string, past string) string {
	if len(*list) == 0 {
		return past
	}
	v := (*list)[0]
	*list = (*list)[1:]
	return v
}

func (f *queueEnqueueFake) Run(_ context.Context, args ...string) iface.GhResult {
	f.log("gh %s", strings.Join(args, " "))
	switch args[1] {
	case "merge":
		if f.stopAt == "merge" {
			f.cancel(errors.New("SIGTERM"))
		}
		if why, failed := f.mergeFail[f.count("gh pr merge")]; failed {
			return iface.GhResult{Exit: 1, Stderr: []byte(why + "\n")}
		}
		return iface.GhResult{}
	case "view":
		return iface.GhResult{Exit: f.viewRC, Stdout: []byte(f.view + "\n")}
	}
	return iface.GhResult{Exit: 1, Stderr: []byte("no answer\n")}
}

func (f *queueEnqueueFake) gate(d Deps, args []string) int {
	shown := append([]string{}, args...)
	if args[0] == "queued" && args[5] == fmt.Sprint(queueEnqueueSince.Unix()) {
		shown[5] = "SINCE"
	}
	f.log("ci_gate %s", strings.Join(shown, " "))
	a := queueEnqueueAnswer{rc: ciError, out: "error the fake has no answer"}
	switch args[0] {
	case "queued":
		if k := f.count("ci_gate queued"); k <= len(f.queued) {
			a = f.queued[k-1]
		}
		if f.stopAt == "wait" {
			f.cancel(errors.New("SIGTERM"))
		}
	case "stop":
		a = queueEnqueueAnswer{out: queueEnqueueStop}
	case "requeue":
		a = f.requeue
	case "pushed":
		a = f.pushed
	}
	if (args[0] == "requeue" || args[0] == "pushed") && d.Context.Err() != nil { // as the real reads are cut short
		a = queueEnqueueAnswer{rc: ciError, out: "error gh: cut short: " + context.Cause(d.Context).Error()}
	}
	if a.block {
		ctx, release := d.StopContext(cigateContext(d))
		defer release()
		select {
		case <-ctx.Done():
			a = queueEnqueueAnswer{rc: queuedStopped, out: "stopped by " + context.Cause(ctx).Error() + "\n" + queueEnqueueStop}
		case <-time.After(3 * time.Second):
			a = queueEnqueueAnswer{rc: ciError, out: "never stopped\nauto-merge is on"}
		}
	}
	if a.out != "" {
		_, _ = fmt.Fprintln(d.Stdout, a.out)
	}
	return a.rc
}

func (f *queueEnqueueFake) steps() QueueEnqueueSteps {
	return QueueEnqueueSteps{
		Look: func(clock bool) string {
			if !clock {
				f.log("look")
				return queueEnqueuePop(&f.looks, "")
			}
			f.log("look --clock")
			if f.stopAt == "clock" {
				f.cancel(errors.New("SIGTERM"))
			}
			return queueEnqueuePop(&f.looks, "")
		},
		Take: func(repo, base string) (string, string, string, string) {
			f.log("take %s %s", repo, base)
			t := queueEnqueuePop(&f.takes, "refuse the fake has no take left")
			if why, found := strings.CutPrefix(t, "refuse "); found {
				return "", "", "", why
			}
			if line, found := strings.CutPrefix(t, "landed "); found {
				return "", "", line, ""
			}
			return "lock", t, "", ""
		},
		Free: func(lock string) { f.log("free %s", lock) },
		RedBase: func(repo, base string) string {
			f.log("red_base %s %s", repo, base)
			if f.count("red_base") == max(f.redAt, 1) {
				return f.red
			}
			return ""
		},
		Moved: func(repo, base, head, pr string) string {
			f.log("moved %s %s %s %s", repo, base, head, pr)
			return f.moved
		},
		QueueEmpty: func(repo, base, pr, command string) error {
			f.log("release-queue-empty %s %s %s %s", repo, base, pr, command)
			if f.qe == "" {
				return nil
			}
			return errors.New(f.qe)
		},
		MergedState: func(pr, repo string) (string, string) {
			f.log("merged_state %s %s", pr, repo)
			return cmp.Or(f.state, "OPEN"), cmp.Or(f.oid, "-")
		},
		Resolve: func(head string) (string, bool) {
			f.log("resolve %s", head)
			next := queueEnqueuePop(&f.resolved, "")
			return next, next != ""
		},
		Rounds:     f.rounds(),
		BoardPaths: func() string { f.log("board_paths"); return "board" },
		Record:     func(command, target, outcome string) { f.log("record %s %s %s", command, target, outcome) },
		gate:       f.gate,
	}
}

// run runs QueueEnqueue on PR 7 of o/r at queueEnqueueHead into main, and gives what it did in the
// harness's form: what it printed, how it ended, then its calls.
func (f *queueEnqueueFake) run(t *testing.T) string {
	t.Helper()
	var stdout bytes.Buffer
	stop, cancel := context.WithCancelCause(context.Background())
	defer cancel(nil)
	f.cancel = cancel
	d := Deps{Host: f, Stdout: &stdout, Now: func() time.Time { return queueEnqueueSince }, Context: stop,
		IgnoreStops: func(g func()) { g() }}
	in := QueueEnqueueIn{Repo: "o/r", N: "7", Head: queueEnqueueHead, Base: "main", URL: "https://github.com/o/r/pull/7",
		Target: "s", Only: f.only, Upgrade: f.upgrade, CISeconds: "1800", Poll: "1", ReadWait: "0"}
	out := QueueEnqueue(d, in, f.steps())
	got := stdout.String()
	switch {
	case out.Refusal != "":
		got += "REFUSED: " + out.Refusal + "\nexit 1\n"
		if out.Hold != "" {
			got += "hold=" + out.Hold + "\n"
		}
		if out.Lock != "" { // the refusal path frees the lock, as bash's EXIT trap does
			f.log("free %s", out.Lock)
		}
	case out.Landed != "":
		got += "LANDED: " + out.Landed + "\nexit 0\n"
	case out.Exit != 0:
		got += fmt.Sprintf("exit %d\n", out.Exit)
	default:
		lock := "free"
		if out.Lock != "" {
			lock = "held"
		}
		got += fmt.Sprintf("END oid=%s moid=%s exact=%s bad=%s lock=%s\nexit 0\n", out.Oid, out.Own, out.Exact, out.Bad, lock)
	}
	if out.Refusal == "" && out.Lock != "" {
		t.Errorf("QueueEnqueue ended with no refusal holding %s, which nothing frees", out.Lock)
	}
	return got + "--- calls\n" + strings.Join(f.calls, "\n") + "\n"
}

// queueEnqueueSections is queueEnqueueBash by scenario name.
func queueEnqueueSections(t *testing.T) map[string]string {
	t.Helper()
	sections := map[string]string{}
	for _, s := range strings.Split(strings.TrimPrefix(queueEnqueueBash, "=== "), "\n=== ") {
		name, body, _ := strings.Cut(s, "\n")
		sections[name] = body + "\n"
	}
	return sections
}

// TestQueueEnqueueAsBashRunsIt runs each scenario and compares what QueueEnqueue printed, how it ended
// and the steps it called, in order, with bash's run of the same scenario. A lock freed on a release
// before its merge, a QUEUE_BAD not set, a second dequeue requeued, a release requeued or the whole
// wait's limit not kept each change a case's calls or its end.
func TestQueueEnqueueAsBashRunsIt(t *testing.T) {
	sections := queueEnqueueSections(t)
	merged := queueEnqueueAnswer{out: "merged " + queueEnqueueOwn}
	batch := queueEnqueueAnswer{out: queueEnqueueBatch}
	block := queueEnqueueAnswer{block: true}
	dq := queueEnqueueAnswer{rc: queuedOut, out: queueEnqueueDQ}
	flake := queueEnqueueAnswer{out: "flake tests/a_test.sh"}
	on := []string{"on 600", "on 590"}
	limitLine := "limit merge waited 3600 s in all for https://github.com/o/r/pull/7, past its limit"
	cases := map[string]*queueEnqueueFake{
		"merged":   {looks: on, takes: []string{""}, queued: []queueEnqueueAnswer{merged}, pushed: batch},
		"nocommit": {looks: on, takes: []string{""}, queued: []queueEnqueueAnswer{{out: "merged "}}},
		"dequeued": {looks: on, takes: []string{""}, queued: []queueEnqueueAnswer{{rc: queuedOut,
			out: "dequeued (merge_conflict): no red check on the merge group's commit ccccccc"}}},
		"never-failed": {looks: on, takes: []string{""}, queued: []queueEnqueueAnswer{{rc: queuedNever, out: queueEnqueueNever}},
			mergeFail: map[int]string{1: "GraphQL: Pull request is in clean status (enablePullRequestAutoMerge)"}},
		"never-good": {looks: on, takes: []string{""}, queued: []queueEnqueueAnswer{{rc: queuedNever, out: queueEnqueueNever}}},
		"newhead": {looks: on, takes: []string{""}, queued: []queueEnqueueAnswer{{rc: queuedMoved,
			out: "the head is 2222222, not 1111111, the head that was checked\n" + queueEnqueueStop}}},
		"elsewhere": {looks: on, takes: []string{""}, queued: []queueEnqueueAnswer{{rc: queuedElsewhere,
			out: "merged at head 2222222, not 1111111, the head that was checked (merge commit aaaaaaa)"}}},
		"timeout": {looks: on, takes: []string{""}, queued: []queueEnqueueAnswer{{rc: queuedTimeout,
			out: "timeout (waiting its turn in the merge queue)\n" + queueEnqueueStop}}},
		"error-bare":   {looks: on, takes: []string{""}, queued: []queueEnqueueAnswer{{rc: ciError}}},
		"stop-enqueue": {looks: on, takes: []string{""}, stopAt: "merge"},
		// The stop lands as queued prints its merge: the merge stands, and the batch's read is not cut short.
		"merged-stopped": {looks: on, takes: []string{""}, queued: []queueEnqueueAnswer{merged}, pushed: batch, stopAt: "wait"},
		"stop-wait":      {looks: on, takes: []string{""}, queued: []queueEnqueueAnswer{block}, stopAt: "wait"},
		"release-merged": {looks: on, takes: []string{""}, queued: []queueEnqueueAnswer{merged}, pushed: batch, only: "--release", upgrade: true},
		"release-full": {looks: on[:1], takes: []string{""}, only: "--release", qe: "--release: the merge queue on main holds #8, so #7 was not " +
			"enqueued: a PR queued with the release could land in its push and take its tag; run swarm.sh merge --release " +
			"https://github.com/o/r/pull/7 again once they have landed"},
		"release-unread":  {looks: on[:1], takes: []string{""}, only: "--release", qe: "the swarm binary died"},
		"release-moved":   {looks: on[:1], takes: []string{""}, only: "--release", moved: "--release: origin/main moved and the version is no longer above it"},
		"look-merged":     {looks: []string{"merged merged: https://github.com/o/r/pull/7 merged while this merge waited (merge commit aaaaaaa)"}},
		"look-closed":     {looks: []string{"closed https://github.com/o/r/pull/7 was closed while this merge waited; nothing was merged"}},
		"look-limit":      {looks: []string{limitLine + "; nothing was merged"}},
		"take-refused":    {looks: on[:1], takes: []string{"refuse another swarm.sh merge into main of o/r has held the lock for 600s; nothing was merged: run this again once that merge is done"}},
		"take-landed":     {looks: on[:1], takes: []string{"landed merged: https://github.com/o/r/pull/7 merged while this merge waited"}},
		"take-left":       {looks: on[:1], takes: []string{"-"}, queued: []queueEnqueueAnswer{merged}, pushed: batch},
		"red-story":       {looks: on[:1], takes: []string{""}, red: "main is red at ddddddd: test; nothing but a fix-main story's PR merges into main until CI there is green; run swarm.sh merge again then"},
		"red-board":       {looks: on, takes: []string{""}, only: "--board", red: "never", queued: []queueEnqueueAnswer{merged}, pushed: batch},
		"limit-none":      {looks: []string{"on 600", "on 0", limitLine}, takes: []string{""}, queued: []queueEnqueueAnswer{block}},
		"limit-none-on":   {looks: []string{"on 600", "on 0", "on 5"}, takes: []string{""}, queued: []queueEnqueueAnswer{block}},
		"limit-merged":    {looks: []string{"on 600", "on 0"}, takes: []string{""}, queued: []queueEnqueueAnswer{block}, state: "MERGED", oid: queueEnqueueOwn, view: queueEnqueueHead, pushed: batch},
		"limit-elsewhere": {looks: []string{"on 600", "on 0"}, takes: []string{""}, queued: []queueEnqueueAnswer{block}, state: "MERGED", oid: queueEnqueueOwn, view: queueEnqueueOther},
		"limit-unread":    {looks: []string{"on 600", "on 0"}, takes: []string{""}, queued: []queueEnqueueAnswer{block}, state: "MERGED", oid: queueEnqueueOwn, viewRC: 1},
		"limit-clock": {looks: []string{"on 600", "limit merge waited 3600 s in all, past its limit", "limit merge waited 3601 s in all, past its limit"},
			takes: []string{""}, queued: []queueEnqueueAnswer{block}},
		"flake":       {looks: []string{"on 600", "on 590", "on 500"}, takes: []string{"", ""}, queued: []queueEnqueueAnswer{dq, merged}, requeue: flake, pushed: batch},
		"board-flake": {looks: []string{"on 600", "on 590", "on 500"}, takes: []string{"", ""}, only: "--board", queued: []queueEnqueueAnswer{dq, merged}, requeue: queueEnqueueAnswer{out: "board-flake tests/a_test.sh"}, pushed: batch},
		// A third enqueue would merge, so a second requeue shows as a merge, not a run that never ends.
		"flake-twice":   {looks: []string{"on 600", "on 590", "on 500", "on 400"}, takes: []string{"", "", ""}, queued: []queueEnqueueAnswer{dq, dq, merged}, requeue: flake, pushed: batch},
		"flake-no":      {looks: on, takes: []string{""}, queued: []queueEnqueueAnswer{dq}, requeue: queueEnqueueAnswer{rc: requeueNo, out: "no tests/a_test.sh failed on the head too"}},
		"flake-silent":  {looks: on, takes: []string{""}, queued: []queueEnqueueAnswer{dq}, requeue: queueEnqueueAnswer{rc: ciError}},
		"flake-red":     {looks: on, takes: []string{"", ""}, queued: []queueEnqueueAnswer{dq}, requeue: flake, red: "main went red", redAt: 2},
		"release-flake": {looks: on, takes: []string{""}, only: "--release", queued: []queueEnqueueAnswer{dq, merged}, requeue: flake, pushed: batch},
		"pushed-failed": {looks: on, takes: []string{""}, queued: []queueEnqueueAnswer{merged}, pushed: queueEnqueueAnswer{rc: ciError, out: "error HTTP 502"}},
	}
	for name, f := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			want, found := sections[name]
			if !found {
				t.Fatalf("bash has no run named %s", name)
			}
			if got := f.run(t); got != want {
				t.Errorf("QueueEnqueue did\n%s\nbash did\n%s", got, want)
			}
		})
	}
	for name := range sections {
		if _, found := cases[name]; !found {
			t.Errorf("bash's run %s has no case", name)
		}
	}
}

// A PR queued held for a required review: merge refuses it with the direct branch's held: line and hold
// kind, and records no merge. If its exit fell to the unconfirmed refusal, or lost the hold, or was
// taken for a merge, this goes red.
func TestQueueEnqueueHoldsForARequiredReview(t *testing.T) {
	f := &queueEnqueueFake{looks: []string{"on 600", "on 590"}, takes: []string{""}, queued: []queueEnqueueAnswer{{rc: queuedReview,
		out: "#7 waits on an approving review the repo requires (GitHub reads it REVIEW_REQUIRED)\nauto-merge is off"}}}
	got := f.run(t)
	want := "REFUSED: held: https://github.com/o/r/pull/7 (the repo requires an approving review); the user merges it\n" +
		"exit 1\nhold=review\n--- calls\n"
	if !strings.Contains(got, want) || strings.Contains(got, "\nrecord ") {
		t.Errorf("QueueEnqueue did\n%s\nwant %q in it, and no record", got, want)
	}
}

// queue_rc's four cases, each want as bash's queue_rc printed it: a
// printed merge stands over a signal's status, with its commit or none, and nothing else does.
func TestQueueRCAsQueueRcGivesIt(t *testing.T) {
	got := fmt.Sprintf("%d|%d|%d|%d", queueRC(143, "merged "+queueEnqueueOwn), queueRC(ciError, "merged "),
		queueRC(143, "merged at head 2222222, not 1111111, the head that was checked (merge commit none)"),
		queueRC(queuedStopped, "stopped by SIGTERM"))
	if got != "0|0|143|7" {
		t.Errorf("queueRC gave %s, want 0|0|143|7", got)
	}
}

// The gate-merge case, as context cases: its stand-in ci_gate
// prints the stop's line, auto-merge is off, and both checks want queueEnqueueStopped.
const queueEnqueueStopped = "unconfirmed (stopped by SIGTERM): #7 did not merge; auto-merge is off"

// queueEnqueueSlowGate is gate-merge's slow-gate: once its context ends it takes stopFor to stop the PR,
// marks stopped, and prints the stop by the context's cause; it gives up after 3 s with no stop.
func queueEnqueueSlowGate(stopFor time.Duration, up chan<- struct{}, stopped *atomic.Bool) func(Deps, []string) int {
	return func(d Deps, args []string) int {
		ctx, release := d.StopContext(cigateContext(d))
		defer release()
		close(up)
		select {
		case <-ctx.Done():
			time.Sleep(stopFor)
			stopped.Store(true)
			_, _ = fmt.Fprintf(d.Stdout, "stopped by %s\nauto-merge is off\n", context.Cause(ctx))
			return queuedStopped
		case <-time.After(3 * time.Second):
			_, _ = fmt.Fprintln(d.Stdout, "never stopped\nauto-merge is on")
			return ciError
		}
	}
}

// queueEnqueueGateRun runs QueueEnqueue on a --board PR through gate, with look as the --clock look, as
// gate-merge's merge_look (LOOK, then on 60).
func queueEnqueueGateRun(stop context.Context, gate func(Deps, []string) int, look func()) QueueEnqueueOut {
	f := &queueEnqueueFake{}
	s := f.steps()
	s.Look = func(clock bool) string {
		if clock {
			look()
		}
		return "on 60"
	}
	s.Take = func(string, string) (string, string, string, string) { return "lock", "", "", "" }
	s.gate = gate
	d := Deps{Host: f, Stdout: &bytes.Buffer{}, Now: func() time.Time { return queueEnqueueSince }, Context: stop,
		IgnoreStops: func(g func()) { g() }}
	return QueueEnqueue(d, QueueEnqueueIn{Repo: "o/r", N: "7", Head: queueEnqueueHead, Base: "main", Target: "s", Only: "--board"}, s)
}

// A stop in the last step before ci_gate queued starts (gate-merge's LOOK) reaches queued as it starts,
// and it stops the PR. bash's check runs this eight times, as a TERM sent to a child it has just forked
// can be lost; in process the context has already ended, so once is every time.
func TestQueueEnqueueStopBeforeQueuedStarts(t *testing.T) {
	stop, cancel := context.WithCancelCause(context.Background())
	defer cancel(nil)
	var stopped atomic.Bool
	out := queueEnqueueGateRun(stop, queueEnqueueSlowGate(0, make(chan struct{}), &stopped),
		func() { cancel(errors.New("SIGTERM")) })
	if got := fmt.Sprintf("%t|%s", stopped.Load(), out.Refusal); got != "true|"+queueEnqueueStopped {
		t.Errorf("a stop before queued started gave %s, want true|%s", got, queueEnqueueStopped)
	}
}

// Stops that keep coming while queued stops the PR (gate-merge's TERMs to the group, here a stop and
// three more by other names) leave merge waiting for that stop to end, and its line names the first.
func TestQueueEnqueueWaitsForTheStop(t *testing.T) {
	stop, cancel := context.WithCancelCause(context.Background())
	defer cancel(nil)
	up := make(chan struct{})
	go func() {
		<-up
		for _, name := range []string{"SIGTERM", "SIGHUP", "SIGINT", "SIGTERM"} {
			cancel(errors.New(name))
			time.Sleep(25 * time.Millisecond)
		}
	}()
	var stopped atomic.Bool
	out := queueEnqueueGateRun(stop, queueEnqueueSlowGate(150*time.Millisecond, up, &stopped), func() {})
	if got := fmt.Sprintf("%t|%s", stopped.Load(), out.Refusal); got != "true|"+queueEnqueueStopped {
		t.Errorf("stops while queued stopped the PR gave %s, want true|%s", got, queueEnqueueStopped)
	}
}

// queueEnqueueBash is the harness's runs, verbatim.
const queueEnqueueBash = `=== merged
merge queue: main has one, so #7 goes through it
queued: s #7 (head 1111111); waiting for the merge queue
merged: #7 through the merge queue (head 1111111, merge commit aaaaaaa); waiting for CI on main
END oid=bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb moid=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa exact= bad= lock=free
exit 0
--- calls
look
take o/r main
red_base o/r main
gh pr merge 7 --repo o/r --auto --match-head-commit 1111111111111111111111111111111111111111
free lock
look --clock
ci_gate queued o/r 7 1111111111111111111111111111111111111111 main SINCE 1800 1
record merge s ok
ci_gate pushed o/r main aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa 0
=== nocommit
merge queue: main has one, so #7 goes through it
queued: s #7 (head 1111111); waiting for the merge queue
REFUSED: unconfirmed (MERGED, no merge commit): the merge queue merged #7; check it by hand
exit 1
--- calls
look
take o/r main
red_base o/r main
gh pr merge 7 --repo o/r --auto --match-head-commit 1111111111111111111111111111111111111111
free lock
look --clock
ci_gate queued o/r 7 1111111111111111111111111111111111111111 main SINCE 1800 1
=== dequeued
merge queue: main has one, so #7 goes through it
queued: s #7 (head 1111111); waiting for the merge queue
REFUSED: dequeued (merge_conflict): no red check on the merge group's commit ccccccc
exit 1
--- calls
look
take o/r main
red_base o/r main
gh pr merge 7 --repo o/r --auto --match-head-commit 1111111111111111111111111111111111111111
free lock
look --clock
ci_gate queued o/r 7 1111111111111111111111111111111111111111 main SINCE 1800 1
=== never-failed
merge queue: main has one, so #7 goes through it
gh pr merge --auto failed (GraphQL: Pull request is in clean status (enablePullRequestAutoMerge)); reading #7 back, as GitHub may have queued it
REFUSED: gh pr merge --auto failed: GraphQL: Pull request is in clean status (enablePullRequestAutoMerge); auto-merge is off and it is out of the merge queue
exit 1
--- calls
look
take o/r main
red_base o/r main
gh pr merge 7 --repo o/r --auto --match-head-commit 1111111111111111111111111111111111111111
free lock
look --clock
ci_gate queued o/r 7 1111111111111111111111111111111111111111 main SINCE 1800 1
=== never-good
merge queue: main has one, so #7 goes through it
queued: s #7 (head 1111111); waiting for the merge queue
REFUSED: unconfirmed (never read as queued or waiting for auto-merge): gh pr merge --auto ran, but #7 never read as queued; auto-merge is off and it is out of the merge queue; check it by hand
exit 1
--- calls
look
take o/r main
red_base o/r main
gh pr merge 7 --repo o/r --auto --match-head-commit 1111111111111111111111111111111111111111
free lock
look --clock
ci_gate queued o/r 7 1111111111111111111111111111111111111111 main SINCE 1800 1
=== newhead
merge queue: main has one, so #7 goes through it
queued: s #7 (head 1111111); waiting for the merge queue
REFUSED: the head is 2222222, not 1111111, the head that was checked; auto-merge is off and it is out of the merge queue: review the new head
exit 1
--- calls
look
take o/r main
red_base o/r main
gh pr merge 7 --repo o/r --auto --match-head-commit 1111111111111111111111111111111111111111
free lock
look --clock
ci_gate queued o/r 7 1111111111111111111111111111111111111111 main SINCE 1800 1
=== elsewhere
merge queue: main has one, so #7 goes through it
queued: s #7 (head 1111111); waiting for the merge queue
merge: #7 merged at head 2222222, not 1111111, the head that was checked (merge commit aaaaaaa)
END oid= moid= exact= bad=#7 merged at head 2222222, not 1111111, the head that was checked (merge commit aaaaaaa): review what merged lock=free
exit 0
--- calls
look
take o/r main
red_base o/r main
gh pr merge 7 --repo o/r --auto --match-head-commit 1111111111111111111111111111111111111111
free lock
look --clock
ci_gate queued o/r 7 1111111111111111111111111111111111111111 main SINCE 1800 1
record merge s merged at head 2222222, not 1111111, the head that was checked (merge commit aaaaaaa)
=== timeout
merge queue: main has one, so #7 goes through it
queued: s #7 (head 1111111); waiting for the merge queue
REFUSED: unconfirmed (timeout (waiting its turn in the merge queue)): #7 did not merge; auto-merge is off and it is out of the merge queue
exit 1
--- calls
look
take o/r main
red_base o/r main
gh pr merge 7 --repo o/r --auto --match-head-commit 1111111111111111111111111111111111111111
free lock
look --clock
ci_gate queued o/r 7 1111111111111111111111111111111111111111 main SINCE 1800 1
=== error-bare
merge queue: main has one, so #7 goes through it
queued: s #7 (head 1111111); waiting for the merge queue
REFUSED: unconfirmed (error (exit 3)): #7 did not merge; auto-merge and the queue may still hold it: check it by hand
exit 1
--- calls
look
take o/r main
red_base o/r main
gh pr merge 7 --repo o/r --auto --match-head-commit 1111111111111111111111111111111111111111
free lock
look --clock
ci_gate queued o/r 7 1111111111111111111111111111111111111111 main SINCE 1800 1
=== stop-enqueue
merge queue: main has one, so #7 goes through it
queued: s #7 (head 1111111); waiting for the merge queue
REFUSED: unconfirmed (stopped by SIGTERM): #7 did not merge; auto-merge is off and it is out of the merge queue
exit 1
--- calls
look
take o/r main
red_base o/r main
gh pr merge 7 --repo o/r --auto --match-head-commit 1111111111111111111111111111111111111111
free lock
ci_gate stop o/r 7
=== stop-wait
merge queue: main has one, so #7 goes through it
queued: s #7 (head 1111111); waiting for the merge queue
REFUSED: unconfirmed (stopped by SIGTERM): #7 did not merge; auto-merge is off and it is out of the merge queue
exit 1
--- calls
look
take o/r main
red_base o/r main
gh pr merge 7 --repo o/r --auto --match-head-commit 1111111111111111111111111111111111111111
free lock
look --clock
ci_gate queued o/r 7 1111111111111111111111111111111111111111 main SINCE 1800 1
=== release-merged
merge queue: main has one, so #7 goes through it
queued: s #7 (head 1111111); waiting for the merge queue
merged: #7 through the merge queue (head 1111111, merge commit aaaaaaa); waiting for CI on main
END oid=bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb moid=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa exact=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa bad= lock=free
exit 0
--- calls
look
take o/r main
moved o/r main 1111111111111111111111111111111111111111 7
release-queue-empty o/r main 7 swarm.sh merge --release --upgrade https://github.com/o/r/pull/7
gh pr merge 7 --repo o/r --auto --match-head-commit 1111111111111111111111111111111111111111
look --clock
ci_gate queued o/r 7 1111111111111111111111111111111111111111 main SINCE 1800 1
record merge s ok
free lock
ci_gate pushed o/r main aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa 0
=== release-full
merge queue: main has one, so #7 goes through it
REFUSED: --release: the merge queue on main holds #8, so #7 was not enqueued: a PR queued with the release could land in its push and take its tag; run swarm.sh merge --release https://github.com/o/r/pull/7 again once they have landed
exit 1
--- calls
look
take o/r main
moved o/r main 1111111111111111111111111111111111111111 7
release-queue-empty o/r main 7 swarm.sh merge --release https://github.com/o/r/pull/7
free lock
=== release-unread
merge queue: main has one, so #7 goes through it
REFUSED: --release: cannot read the merge queue on main (the swarm binary died), so #7 was not enqueued: run swarm.sh merge --release https://github.com/o/r/pull/7 again
exit 1
--- calls
look
take o/r main
moved o/r main 1111111111111111111111111111111111111111 7
release-queue-empty o/r main 7 swarm.sh merge --release https://github.com/o/r/pull/7
free lock
=== release-moved
merge queue: main has one, so #7 goes through it
REFUSED: --release: origin/main moved and the version is no longer above it
exit 1
--- calls
look
take o/r main
moved o/r main 1111111111111111111111111111111111111111 7
free lock
=== look-merged
merge queue: main has one, so #7 goes through it
LANDED: merged: https://github.com/o/r/pull/7 merged while this merge waited (merge commit aaaaaaa)
exit 0
--- calls
look
=== look-closed
merge queue: main has one, so #7 goes through it
REFUSED: https://github.com/o/r/pull/7 was closed while this merge waited; nothing was merged
exit 1
--- calls
look
=== look-limit
merge queue: main has one, so #7 goes through it
REFUSED: merge waited 3600 s in all for https://github.com/o/r/pull/7, past its limit; nothing was merged
exit 1
--- calls
look
=== take-refused
merge queue: main has one, so #7 goes through it
REFUSED: another swarm.sh merge into main of o/r has held the lock for 600s; nothing was merged: run this again once that merge is done
exit 1
--- calls
look
take o/r main
=== take-landed
merge queue: main has one, so #7 goes through it
LANDED: merged: https://github.com/o/r/pull/7 merged while this merge waited
exit 0
--- calls
look
take o/r main
=== take-left
merge queue: main has one, so #7 goes through it
queued: s #7 (head 1111111); waiting for the merge queue
merged: #7 through the merge queue (head 1111111, merge commit aaaaaaa); waiting for CI on main
END oid=bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb moid=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa exact= bad= lock=free
exit 0
--- calls
look
take o/r main
red_base o/r main
gh pr merge 7 --repo o/r --auto --match-head-commit 1111111111111111111111111111111111111111
free lock
ci_gate queued o/r 7 1111111111111111111111111111111111111111 main SINCE 1800 1
record merge s ok
ci_gate pushed o/r main aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa 0
=== red-story
merge queue: main has one, so #7 goes through it
REFUSED: main is red at ddddddd: test; nothing but a fix-main story's PR merges into main until CI there is green; run swarm.sh merge again then
exit 1
--- calls
look
take o/r main
red_base o/r main
free lock
=== red-board
merge queue: main has one, so #7 goes through it
queued: s #7 (head 1111111); waiting for the merge queue
merged: #7 through the merge queue (head 1111111, merge commit aaaaaaa); waiting for CI on main
END oid=bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb moid=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa exact= bad= lock=free
exit 0
--- calls
look
take o/r main
gh pr merge 7 --repo o/r --auto --match-head-commit 1111111111111111111111111111111111111111
free lock
look --clock
ci_gate queued o/r 7 1111111111111111111111111111111111111111 main SINCE 1800 1
record merge s ok
ci_gate pushed o/r main aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa 0
=== limit-none
merge queue: main has one, so #7 goes through it
queued: s #7 (head 1111111); waiting for the merge queue
REFUSED: merge waited 3600 s in all for https://github.com/o/r/pull/7, past its limit; auto-merge is off and it is out of the merge queue
exit 1
--- calls
look
take o/r main
red_base o/r main
gh pr merge 7 --repo o/r --auto --match-head-commit 1111111111111111111111111111111111111111
free lock
look --clock
ci_gate queued o/r 7 1111111111111111111111111111111111111111 main SINCE 1800 1
merged_state 7 o/r
look --clock
=== limit-none-on
merge queue: main has one, so #7 goes through it
queued: s #7 (head 1111111); waiting for the merge queue
REFUSED: unconfirmed (stopped at the whole wait's limit): #7 did not merge; auto-merge is off and it is out of the merge queue
exit 1
--- calls
look
take o/r main
red_base o/r main
gh pr merge 7 --repo o/r --auto --match-head-commit 1111111111111111111111111111111111111111
free lock
look --clock
ci_gate queued o/r 7 1111111111111111111111111111111111111111 main SINCE 1800 1
merged_state 7 o/r
look --clock
=== limit-merged
merge queue: main has one, so #7 goes through it
queued: s #7 (head 1111111); waiting for the merge queue
merged: #7 through the merge queue (head 1111111, merge commit aaaaaaa); waiting for CI on main
END oid=bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb moid=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa exact= bad= lock=free
exit 0
--- calls
look
take o/r main
red_base o/r main
gh pr merge 7 --repo o/r --auto --match-head-commit 1111111111111111111111111111111111111111
free lock
look --clock
ci_gate queued o/r 7 1111111111111111111111111111111111111111 main SINCE 1800 1
merged_state 7 o/r
gh pr view 7 --repo o/r --json headRefOid --jq .headRefOid
record merge s ok
ci_gate pushed o/r main aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa 0
=== limit-elsewhere
merge queue: main has one, so #7 goes through it
queued: s #7 (head 1111111); waiting for the merge queue
merge: #7 merged at head 2222222, not 1111111, the head that was checked (merge commit aaaaaaa)
END oid= moid= exact= bad=#7 merged at head 2222222, not 1111111, the head that was checked (merge commit aaaaaaa): review what merged lock=free
exit 0
--- calls
look
take o/r main
red_base o/r main
gh pr merge 7 --repo o/r --auto --match-head-commit 1111111111111111111111111111111111111111
free lock
look --clock
ci_gate queued o/r 7 1111111111111111111111111111111111111111 main SINCE 1800 1
merged_state 7 o/r
gh pr view 7 --repo o/r --json headRefOid --jq .headRefOid
record merge s merged at head 2222222, not 1111111, the head that was checked (merge commit aaaaaaa)
=== limit-unread
merge queue: main has one, so #7 goes through it
queued: s #7 (head 1111111); waiting for the merge queue
merge: #7 merged at head unknown, not 1111111, the head that was checked (merge commit aaaaaaa)
END oid= moid= exact= bad=#7 merged at head unknown, not 1111111, the head that was checked (merge commit aaaaaaa): review what merged lock=free
exit 0
--- calls
look
take o/r main
red_base o/r main
gh pr merge 7 --repo o/r --auto --match-head-commit 1111111111111111111111111111111111111111
free lock
look --clock
ci_gate queued o/r 7 1111111111111111111111111111111111111111 main SINCE 1800 1
merged_state 7 o/r
gh pr view 7 --repo o/r --json headRefOid --jq .headRefOid
record merge s merged at head unknown, not 1111111, the head that was checked (merge commit aaaaaaa)
=== limit-clock
merge queue: main has one, so #7 goes through it
queued: s #7 (head 1111111); waiting for the merge queue
REFUSED: merge waited 3601 s in all, past its limit; auto-merge is off and it is out of the merge queue
exit 1
--- calls
look
take o/r main
red_base o/r main
gh pr merge 7 --repo o/r --auto --match-head-commit 1111111111111111111111111111111111111111
free lock
look --clock
ci_gate queued o/r 7 1111111111111111111111111111111111111111 main SINCE 1800 1
merged_state 7 o/r
look --clock
=== flake
merge queue: main has one, so #7 goes through it
queued: s #7 (head 1111111); waiting for the merge queue
requeued: #7 at 1111111, once: the merge queue's run failed only on tests/a_test.sh, which #7 does not change and which passed on its head
queued: s #7 (head 1111111); waiting for the merge queue
merged: #7 through the merge queue (head 1111111, merge commit aaaaaaa); waiting for CI on main
END oid=bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb moid=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa exact= bad= lock=free
exit 0
--- calls
look
take o/r main
red_base o/r main
gh pr merge 7 --repo o/r --auto --match-head-commit 1111111111111111111111111111111111111111
free lock
look --clock
ci_gate queued o/r 7 1111111111111111111111111111111111111111 main SINCE 1800 1
board_paths
ci_gate requeue o/r 7 1111111111111111111111111111111111111111 main dequeued (failed_checks): test (failure) https://github.com/o/r/actions/runs/1/job/2 on the merge group's commit ccccccc board
record merge s requeued (flake: tests/a_test.sh)
take o/r main
red_base o/r main
gh pr merge 7 --repo o/r --auto --match-head-commit 1111111111111111111111111111111111111111
free lock
look --clock
ci_gate queued o/r 7 1111111111111111111111111111111111111111 main SINCE 1800 1
record merge s ok
ci_gate pushed o/r main aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa 0
=== board-flake
merge queue: main has one, so #7 goes through it
queued: s #7 (head 1111111); waiting for the merge queue
requeued: #7 at 1111111, once: the merge queue's run failed only on tests/a_test.sh, which #7 cannot have broken: it changes only the board's files, and CI runs no test on its head
queued: s #7 (head 1111111); waiting for the merge queue
merged: #7 through the merge queue (head 1111111, merge commit aaaaaaa); waiting for CI on main
END oid=bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb moid=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa exact= bad= lock=free
exit 0
--- calls
look
take o/r main
gh pr merge 7 --repo o/r --auto --match-head-commit 1111111111111111111111111111111111111111
free lock
look --clock
ci_gate queued o/r 7 1111111111111111111111111111111111111111 main SINCE 1800 1
board_paths
ci_gate requeue o/r 7 1111111111111111111111111111111111111111 main dequeued (failed_checks): test (failure) https://github.com/o/r/actions/runs/1/job/2 on the merge group's commit ccccccc board
record merge s requeued (flake: tests/a_test.sh)
take o/r main
gh pr merge 7 --repo o/r --auto --match-head-commit 1111111111111111111111111111111111111111
free lock
look --clock
ci_gate queued o/r 7 1111111111111111111111111111111111111111 main SINCE 1800 1
record merge s ok
ci_gate pushed o/r main aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa 0
=== flake-twice
merge queue: main has one, so #7 goes through it
queued: s #7 (head 1111111); waiting for the merge queue
requeued: #7 at 1111111, once: the merge queue's run failed only on tests/a_test.sh, which #7 does not change and which passed on its head
queued: s #7 (head 1111111); waiting for the merge queue
REFUSED: dequeued (failed_checks): test (failure) https://github.com/o/r/actions/runs/1/job/2 on the merge group's commit ccccccc
exit 1
--- calls
look
take o/r main
red_base o/r main
gh pr merge 7 --repo o/r --auto --match-head-commit 1111111111111111111111111111111111111111
free lock
look --clock
ci_gate queued o/r 7 1111111111111111111111111111111111111111 main SINCE 1800 1
board_paths
ci_gate requeue o/r 7 1111111111111111111111111111111111111111 main dequeued (failed_checks): test (failure) https://github.com/o/r/actions/runs/1/job/2 on the merge group's commit ccccccc board
record merge s requeued (flake: tests/a_test.sh)
take o/r main
red_base o/r main
gh pr merge 7 --repo o/r --auto --match-head-commit 1111111111111111111111111111111111111111
free lock
look --clock
ci_gate queued o/r 7 1111111111111111111111111111111111111111 main SINCE 1800 1
=== flake-no
merge queue: main has one, so #7 goes through it
queued: s #7 (head 1111111); waiting for the merge queue
not requeued: tests/a_test.sh failed on the head too
REFUSED: dequeued (failed_checks): test (failure) https://github.com/o/r/actions/runs/1/job/2 on the merge group's commit ccccccc
exit 1
--- calls
look
take o/r main
red_base o/r main
gh pr merge 7 --repo o/r --auto --match-head-commit 1111111111111111111111111111111111111111
free lock
look --clock
ci_gate queued o/r 7 1111111111111111111111111111111111111111 main SINCE 1800 1
board_paths
ci_gate requeue o/r 7 1111111111111111111111111111111111111111 main dequeued (failed_checks): test (failure) https://github.com/o/r/actions/runs/1/job/2 on the merge group's commit ccccccc board
=== flake-silent
merge queue: main has one, so #7 goes through it
queued: s #7 (head 1111111); waiting for the merge queue
not requeued: requeue exited 3
REFUSED: dequeued (failed_checks): test (failure) https://github.com/o/r/actions/runs/1/job/2 on the merge group's commit ccccccc
exit 1
--- calls
look
take o/r main
red_base o/r main
gh pr merge 7 --repo o/r --auto --match-head-commit 1111111111111111111111111111111111111111
free lock
look --clock
ci_gate queued o/r 7 1111111111111111111111111111111111111111 main SINCE 1800 1
board_paths
ci_gate requeue o/r 7 1111111111111111111111111111111111111111 main dequeued (failed_checks): test (failure) https://github.com/o/r/actions/runs/1/job/2 on the merge group's commit ccccccc board
=== flake-red
merge queue: main has one, so #7 goes through it
queued: s #7 (head 1111111); waiting for the merge queue
requeued: #7 at 1111111, once: the merge queue's run failed only on tests/a_test.sh, which #7 does not change and which passed on its head
REFUSED: main went red
exit 1
--- calls
look
take o/r main
red_base o/r main
gh pr merge 7 --repo o/r --auto --match-head-commit 1111111111111111111111111111111111111111
free lock
look --clock
ci_gate queued o/r 7 1111111111111111111111111111111111111111 main SINCE 1800 1
board_paths
ci_gate requeue o/r 7 1111111111111111111111111111111111111111 main dequeued (failed_checks): test (failure) https://github.com/o/r/actions/runs/1/job/2 on the merge group's commit ccccccc board
record merge s requeued (flake: tests/a_test.sh)
take o/r main
red_base o/r main
free lock
=== release-flake
merge queue: main has one, so #7 goes through it
queued: s #7 (head 1111111); waiting for the merge queue
REFUSED: dequeued (failed_checks): test (failure) https://github.com/o/r/actions/runs/1/job/2 on the merge group's commit ccccccc
exit 1
--- calls
look
take o/r main
moved o/r main 1111111111111111111111111111111111111111 7
release-queue-empty o/r main 7 swarm.sh merge --release https://github.com/o/r/pull/7
gh pr merge 7 --repo o/r --auto --match-head-commit 1111111111111111111111111111111111111111
look --clock
ci_gate queued o/r 7 1111111111111111111111111111111111111111 main SINCE 1800 1
free lock
=== pushed-failed
merge queue: main has one, so #7 goes through it
queued: s #7 (head 1111111); waiting for the merge queue
merged: #7 through the merge queue (head 1111111, merge commit aaaaaaa); waiting for CI on main
exit 3
--- calls
look
take o/r main
red_base o/r main
gh pr merge 7 --repo o/r --auto --match-head-commit 1111111111111111111111111111111111111111
free lock
look --clock
ci_gate queued o/r 7 1111111111111111111111111111111111111111 main SINCE 1800 1
record merge s ok
ci_gate pushed o/r main aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa 0
=== merged-stopped
merge queue: main has one, so #7 goes through it
queued: s #7 (head 1111111); waiting for the merge queue
merged: #7 through the merge queue (head 1111111, merge commit aaaaaaa); waiting for CI on main
END oid=bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb moid=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa exact= bad= lock=free
exit 0
--- calls
look
take o/r main
red_base o/r main
gh pr merge 7 --repo o/r --auto --match-head-commit 1111111111111111111111111111111111111111
free lock
look --clock
ci_gate queued o/r 7 1111111111111111111111111111111111111111 main SINCE 1800 1
record merge s ok
ci_gate pushed o/r main aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa 0`
