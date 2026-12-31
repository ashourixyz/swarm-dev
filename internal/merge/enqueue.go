package merge

// enqueue.go is merge_pr's queue branch (bin/lib/merge.sh:1384-1410), with queue_merge (:1813-1906),
// queue_flake (:1921-1939), queue_rc (:1943-1945) and queue_stopped (:1949-1951), rule for rule:
// merge's path for a base with a merge queue. The binary's merge (cmd/swarm/merge.go) runs it.
//
// ci_gate's queued, stop, requeue and pushed modes run in-process. Where bash runs ci_gate queued in
// the background and TERMs it (queue_term, the limit's timer), the caller's stop and the whole wait's
// limit end the context queued runs under, and queued stops the PR as for a signal. So queued always
// handles its stop here, and a status of 128+N, which bash gets from a ci_gate killed before its
// handler was in place, never comes; queue_rc and the rules that read 128+N are kept, rule for rule.
// With no binary, bash refuses `cannot wait on #<n> in the merge queue, so it was not enqueued`: in
// process that has no form.

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// queueEnqueueFlaky is QUEUE_FLAKY: the start of a dequeue line queue_flake may requeue, GitHub's
// reason for a check that failed on the merge group.
const queueEnqueueFlaky = "dequeued (failed_checks):"

// queueEnqueueRequeueWait is REQUEUE_SECONDS: how long requeue's reads of the merge group's checks,
// logs and the PR's files may take.
const queueEnqueueRequeueWait = 300 * time.Second

// queueEnqueueCut is within's exit for a command it cut off at its time.
const queueEnqueueCut = 142

// queueEnqueueSignalled is the lowest status bash gives a process a signal killed (128+N).
const queueEnqueueSignalled = 128

// queueEnqueueRelease is the --release route's flag, as merge_pr's only holds it.
const queueEnqueueRelease = "--release"

// queueEnqueueMerged is queue_rc's match: a merge ci_gate queued printed, with its commit or none.
var queueEnqueueMerged = regexp.MustCompile(`^merged ([0-9a-f]{40})?$`)

// queueEnqueueDigits is MERGE_LEFT's test, ^[0-9]+$: a time left that is known.
var queueEnqueueDigits = regexp.MustCompile(`^[0-9]+$`)

// errQueueEnqueueOver is the cause of the wait's end at the whole wait's limit. Its text is the
// signal bash's timer sends ci_gate queued, which queued names as it stops the PR.
var errQueueEnqueueOver = errors.New("SIGTERM")

// errQueueEnqueueRequeueCut is the cause of requeue's end at queueEnqueueRequeueWait.
var errQueueEnqueueRequeueCut = errors.New("requeue ran past its time")

// QueueEnqueueIn is merge_pr's locals the queue branch reads.
type QueueEnqueueIn struct {
	Repo, N, Head, Base string // the PR: <owner/repo>, its number, the head checked, its base
	URL                 string // the PR's URL, which --release's run-again command and the review hold name
	Target              string // MERGE_TARGET, which the queued: line and each events.tsv line name
	Only                string // the route: "" for a story PR, else --board, --release or --lead
	Upgrade             bool   // merge --release --upgrade
	// CISeconds and Poll are ci_gate queued's <seconds> and <poll>: MERGE_CI_SECONDS and the scaled
	// MERGE_POLL, or the test settings that stand in for them, as bash gives them. ReadWait is
	// pushed's <wait>, MERGE_READ_WAIT as bash gives it. The caller reads them; this package reads no
	// setting of its own.
	CISeconds, Poll, ReadWait string
}

// QueueEnqueueSteps are the steps the queue branch runs that are not its own, each called in bash's
// order and only where bash calls it.
type QueueEnqueueSteps struct {
	// Look is merge_look's line (`on <seconds>`, `merged <line>`, `closed <line>` or `limit <line>`),
	// with clock its --clock: the clock alone, `on` or `limit`.
	Look func(clock bool) string
	// Take is merge_lock on <repo> <base>: the lock's path, the time left its looks last read ("" when
	// it looked at none), the line of a PR its looks read as merged, or its refusal. A take that gives a
	// landed line or a refusal holds no lock.
	Take func(repo, base string) (lock, left, landed, refusal string)
	Free func(lock string) // rm -rf of a lock Take gave
	// RedBase is red_base on <repo> <base>: its refusal, or "" while the base is not red.
	RedBase func(repo, base string) (refusal string)
	// Moved is release_moved on <repo> <base> <head> <pr>, its lines printed: its refusal, or "".
	Moved func(repo, base, head, pr string) (refusal string)
	// QueueEmpty is internal/release's QueueEmpty on <repo> <base> <pr> <command>.
	QueueEmpty func(repo, base, pr, command string) error
	// MergedState is merged_state on <pr> <repo>: the PR's state and merge commit as it reads them.
	MergedState func(pr, repo string) (state, oid string)
	// Resolve is BaseResolve on head, a story PR's the queue will not take for a conflict: the new head it
	// pushed, or false, its line saying why printed.
	Resolve func(head string) (next string, ok bool)
	// Rounds are the direct branch's steps, for a head Resolve made: its worktree pull, CI wait, lock and
	// dropped-lines hold.
	Rounds     RoundSteps
	BoardPaths func() string                         // board_paths, one a line, as $(board_paths) gives them
	Record     func(command, target, outcome string) // record_event's fields, in order
	gate       func(d Deps, args []string) int       // CIGate; a test's stub modes
}

// QueueEnqueueOut is how the queue branch ended. With Refusal set, merge refuses with it (merge_fail)
// and Hold, its hold kind or "", then frees Lock when it is set. With Landed set, the PR merged meanwhile (merge_landed's line), and no
// lock is held. With Exit set, ci_gate pushed failed with that status, and set -e ends merge there,
// saying nothing. Otherwise the PR merged through the queue: Own is its merge commit (moid), Exact the
// commit a release's tag names (RELEASE_EXACT), Oid the batch's commit CI on the base is waited for
// on (none when Bad is set), and Bad, when set, is QUEUE_BAD: a merge at another head, which merge
// reconciles for and then fails on.
type QueueEnqueueOut struct {
	Lock, Refusal, Hold, Landed string
	Exit                        int
	Own, Exact, Oid, Bad        string
}

// queueEnqueueRun is one run of the branch: what bash's globals hold between its steps.
type queueEnqueueRun struct {
	d    Deps
	in   QueueEnqueueIn
	s    QueueEnqueueSteps
	out  QueueEnqueueOut
	free string // QUEUE_FREE: the lock to free once enqueued; none on a release, which keeps it
	left string // MERGE_LEFT: the seconds the whole wait has left, when all digits
	oid  string // QUEUE_OID
	made int    // the heads this run made by resolving a conflict (resolve)
}

// QueueEnqueue is merge_pr's queue branch. It says the PR goes through the queue, looks at the PR, takes
// the lock, runs the red-base step on a story PR, and on a release keeps the lock, runs Moved and then
// QueueEmpty. Then queue_merge, the lock freed after it on a release; and the batch's commit, read with
// ci_gate pushed. d is ci_gate's: d.Stdout is merge's own, and d.Context the caller's stop, which the
// first TERM, HUP or INT ends with the signal's name (SIGTERM, SIGHUP or SIGINT) as its cause's text.
func QueueEnqueue(d Deps, in QueueEnqueueIn, s QueueEnqueueSteps) QueueEnqueueOut {
	q := &queueEnqueueRun{d: d, in: in, s: s}
	q.say("merge queue: %s has one, so #%s goes through it", in.Base, in.N)
	if !q.act(s.Look(false)) || !q.take() {
		return q.out
	}
	q.free = q.out.Lock
	if in.Only == queueEnqueueRelease {
		q.free = ""
		if !q.refuse(s.Moved(in.Repo, in.Base, in.Head, in.N)) || !q.empty() {
			return q.out
		}
	}
	q.merge(false)
	if q.done() {
		return q.out
	}
	if q.free == "" {
		s.Free(q.out.Lock)
		q.out.Lock = ""
	}
	q.out.Own, q.out.Oid = q.oid, q.oid
	if in.Only == queueEnqueueRelease {
		q.out.Exact = q.oid
	}
	if q.oid != "" {
		// bash reads it with the queue's traps gone, so a signal its wait took cannot cut it short: the
		// PR has merged, and merge goes on to wait for CI on the base.
		rc, line := q.gate(context.WithoutCancel(cigateContext(d)), "pushed", in.Repo, in.Base, q.oid, in.ReadWait)
		if q.out.Exit = rc; rc == 0 {
			q.out.Oid = line
		}
	}
	return q.out
}

// act is merge_act on a look's line: `on` keeps the time left, `merged` lands, and the rest refuse
// with the line past its first word. It reports whether the branch goes on.
func (q *queueEnqueueRun) act(line string) bool {
	word, rest, found := strings.Cut(line, " ")
	switch {
	case word == "on" && found:
		q.left = rest
		return true
	case word == "merged" && found:
		q.out.Landed = rest
	case found && rest != "":
		q.out.Refusal = rest
	default:
		// ${1#* }, or the whole line where that leaves nothing: a refusal is never empty here.
		q.out.Refusal = line
	}
	return false
}

// take is merge_lock, then the red-base step on a story PR, under the lock. It reports whether the
// branch goes on, with the lock in q.out.Lock.
func (q *queueEnqueueRun) take() bool {
	lock, left, landed, refusal := q.s.Take(q.in.Repo, q.in.Base)
	if landed != "" || refusal != "" {
		q.out.Landed, q.out.Refusal = landed, refusal
		return false
	}
	if left != "" {
		q.left = left
	}
	q.out.Lock = lock
	return q.in.Only != "" || q.refuse(q.s.RedBase(q.in.Repo, q.in.Base))
}

// empty is release_queue_empty: QueueEmpty's last line is the refusal when it names --release, else
// the read is refused naming it.
func (q *queueEnqueueRun) empty() bool {
	command := "swarm.sh merge --release"
	if q.in.Upgrade {
		command += " --upgrade"
	}
	command += " " + q.in.URL
	err := q.s.QueueEmpty(q.in.Repo, q.in.Base, q.in.N, command)
	if err == nil {
		return true
	}
	why := err.Error()
	why = strings.TrimPrefix(why[strings.LastIndex(why, "\n")+1:], "failed: ")
	if !strings.HasPrefix(why, queueEnqueueRelease+": ") {
		why = fmt.Sprintf("--release: cannot read the merge queue on %s (%s), so #%s was not enqueued: run %s again", q.in.Base, why, q.in.N, command)
	}
	return q.refuse(why)
}

// merge is queue_merge: enqueue the head with --auto pinned by --match-head-commit, wait for ci_gate
// queued, and map its exit as bash does. requeued is queue_merge's fifth argument: a second dequeue
// is refused as the first would have been.
func (q *queueEnqueueRun) merge(requeued bool) {
	n, head, stop := q.in.N, q.in.Head, cigateContext(q.d)
	since := strconv.FormatInt(q.d.Now().Unix(), 10)
	// bash runs gh to its end with the signal's trap held, so a stop never cuts the enqueue short.
	r := q.d.Host.Run(context.WithoutCancel(stop), "pr", "merge", n, "--repo", q.in.Repo, "--auto", "--match-head-commit", head)
	ran, err := r.Exit == 0 && r.NoStart == nil, queueEnqueueLast(r)
	if ran {
		q.say("queued: %s #%s (head %s); waiting for the merge queue", q.in.Target, n, cutRunes(head, shortSHA))
	} else {
		q.say("gh pr merge --auto failed (%s); reading #%s back, as GitHub may have queued it", err, n)
	}
	if q.free != "" {
		q.s.Free(q.free)
		q.out.Lock = ""
	}
	if stop.Err() != nil {
		q.stopped()
		return
	}
	if queueEnqueueDigits.MatchString(q.left) {
		q.left = "0"
		if word, rest, found := strings.Cut(q.s.Look(true), " "); word == "on" && found {
			q.left = rest
		}
	}
	rc, why, over := q.wait(since)
	rc = queueRC(rc, why)
	if stop.Err() != nil && rc >= queueEnqueueSignalled {
		q.stopped()
		return
	}
	if over && stop.Err() == nil && (rc == queuedStopped || rc >= queueEnqueueSignalled) {
		if rc, why = q.limit(rc, why); q.done() {
			return
		}
	}
	q.exit(rc, why, ran, err, requeued)
}

// wait runs ci_gate queued in-process, under the caller's stop and, when the time left is known, the
// whole wait's limit: q.left seconds, 1 at least, as bash's timer sleeps. It gives queued's exit, its
// line, and whether the limit ended it.
func (q *queueEnqueueRun) wait(since string) (int, string, bool) {
	ctx, cancel := cigateContext(q.d), context.CancelFunc(func() {})
	if secs, err := strconv.Atoi(q.left); queueEnqueueDigits.MatchString(q.left) && err == nil {
		ctx, cancel = context.WithTimeoutCause(ctx, time.Duration(max(secs, 1))*time.Second, errQueueEnqueueOver)
	}
	defer cancel()
	rc, why := q.gate(ctx, "queued", q.in.Repo, q.in.N, q.in.Head, q.in.Base, since, q.in.CISeconds, q.in.Poll)
	return rc, why, errors.Is(context.Cause(ctx), errQueueEnqueueOver)
}

// limit is the wait past the whole wait's limit, ended as a signal ends it: queued stopped the PR (or,
// for 128+N, the stop runs here). A PR read back as merged at the checked head is merged; at another
// head it is exit 6; else merge refuses with merge_look's limit line and what the stop did.
func (q *queueEnqueueRun) limit(rc int, why string) (int, string) {
	n, head := q.in.N, q.in.Head
	if rc == queuedStopped {
		why = queueEnqueueRest(why)
	} else {
		_, why = q.gate(cigateContext(q.d), "stop", q.in.Repo, n)
	}
	state, oid := q.s.MergedState(n, q.in.Repo)
	if state != "MERGED" || !basecheckSHA.MatchString(oid) {
		seen := q.s.Look(true)
		if !strings.HasPrefix(seen, "limit ") {
			seen = "limit unconfirmed (stopped at the whole wait's limit): #" + n + " did not merge"
		}
		q.refuse(strings.TrimPrefix(seen, "limit ") + "; " + why)
		return rc, why
	}
	seen := ""
	r := q.d.Host.Run(context.WithoutCancel(cigateContext(q.d)), "pr", "view", n, "--repo", q.in.Repo, "--json", "headRefOid", "--jq", ".headRefOid")
	if r.Exit == 0 && r.NoStart == nil {
		seen = strings.TrimRight(string(r.Stdout), "\n")
	}
	if seen == "" {
		seen = "unknown"
	}
	if seen == head {
		return queuedMerged, "merged " + oid
	}
	return queuedElsewhere, fmt.Sprintf("merged at head %s, not %s, the head that was checked (merge commit %s)",
		cutRunes(seen, shortSHA), cutRunes(head, shortSHA), cutRunes(oid, shortSHA))
}

// exit maps queued's exit as queue_merge's case does, and on a merge records it, says so and keeps its
// commit in q.oid.
func (q *queueEnqueueRun) exit(rc int, why string, ran bool, err string, requeued bool) {
	n, first, rest := q.in.N, queueEnqueueFirst(why), queueEnqueueRest(why)
	oid := strings.TrimPrefix(why, "merged ")
	switch rc {
	case queuedMerged:
		if !basecheckSHA.MatchString(oid) {
			q.refuse("unconfirmed (MERGED, no merge commit): the merge queue merged #" + n + "; check it by hand")
			return
		}
	case queuedOut:
		if !requeued && q.flake(why) {
			if !q.done() {
				q.merge(true)
			}
			return
		}
		q.refuse(why)
		return
	case queuedConflict:
		if q.resolve() {
			if !q.done() {
				q.merge(requeued)
			}
			return
		}
		if q.made > 0 {
			why += "; " + PullFirst
		}
		q.refuse(why)
		return
	case queuedReview:
		q.out.Hold = DirectHoldReview
		q.refuse(directReviewHeld(q.in.URL))
		return
	case queuedNever:
		if !ran {
			q.refuse("gh pr merge --auto failed: " + err + "; " + rest)
			return
		}
		q.refuse("unconfirmed (" + first + "): gh pr merge --auto ran, but #" + n + " never read as queued; " + rest + "; check it by hand")
		return
	case queuedMoved:
		q.refuse(first + "; " + rest + ": review the new head")
		return
	case queuedElsewhere:
		q.s.Record("merge", q.in.Target, why)
		q.say("merge: #%s %s", n, why)
		q.out.Bad = "#" + n + " " + why + ": review what merged"
		return
	default:
		if !strings.Contains(why, "\n") {
			if why == "" {
				why = fmt.Sprintf("error (exit %d)", rc)
			}
			why += "\nauto-merge and the queue may still hold it: check it by hand"
		}
		q.refuse("unconfirmed (" + queueEnqueueFirst(why) + "): #" + n + " did not merge; " + queueEnqueueRest(why))
		return
	}
	q.s.Record("merge", q.in.Target, "ok")
	q.say("merged: #%s through the merge queue (head %s, merge commit %s); waiting for CI on %s",
		n, cutRunes(q.in.Head, shortSHA), cutRunes(oid, shortSHA), q.in.Base)
	q.oid = oid
}

// flake is queue_flake: whether a dequeue on checks that failed is requeued. Never on a release (no
// QUEUE_FREE), and only when requeue, within queueEnqueueRequeueWait, finds a flake. Then it records
// and says so, takes the lock again, and runs the red-base step on a story PR, which may end the run
// (q.done).
func (q *queueEnqueueRun) flake(why string) bool {
	if q.free == "" || !strings.HasPrefix(why, queueEnqueueFlaky) { // loose-match: ok a prefix of dequeued's own fixed line
		return false
	}
	n := q.in.N
	ctx, cancel := context.WithTimeoutCause(cigateContext(q.d), queueEnqueueRequeueWait, errQueueEnqueueRequeueCut)
	rc, out := q.gate(ctx, "requeue", q.in.Repo, n, q.in.Head, q.in.Base, why, q.s.BoardPaths())
	if errors.Is(context.Cause(ctx), errQueueEnqueueRequeueCut) {
		rc, out = queueEnqueueCut, ""
	}
	cancel()
	tests, how := "", ""
	switch {
	case rc == 0 && strings.HasPrefix(out, requeueFlakeWord+" "):
		tests, how = strings.TrimPrefix(out, requeueFlakeWord+" "), "which #"+n+" does not change and which passed on its head"
	case rc == 0 && strings.HasPrefix(out, requeueBoardWord+" "):
		tests, how = strings.TrimPrefix(out, requeueBoardWord+" "),
			"which #"+n+" cannot have broken: it changes only the board's files, and CI runs no test on its head"
	default:
		if out = strings.TrimPrefix(out, "no "); out == "" {
			out = fmt.Sprintf("requeue exited %d", rc)
		}
		q.say("not requeued: %s", out)
		return false
	}
	q.s.Record("merge", q.in.Target, "requeued (flake: "+tests+")")
	q.say("requeued: #%s at %s, once: the merge queue's run failed only on %s, %s", n, cutRunes(q.in.Head, shortSHA), tests, how)
	if q.take() {
		q.free = q.out.Lock
	}
	return true
}

// resolve is the direct branch's answer to a conflict, for a story PR the queue will not take or has
// dropped for one, its auto-merge off: Resolve merges the base in when only list files conflict, and the
// new head then passes what the direct branch asks of one before the merge. Rounds waits for its CI with
// no lock held, takes the lock and reads the PR again; then come the dropped-lines hold and the red-base
// step. It asks nothing of a base that moved since, as the queue tests the head on the base it lands on.
// It reports whether there is a new head, which may have ended the run (q.done), and makes RoundsMax at
// most. Any other route's conflict is never resolved, as on the direct branch.
func (q *queueEnqueueRun) resolve() bool {
	if q.in.Only != "" {
		return false
	}
	if q.made == RoundsMax {
		q.say("not resolved: %s's conflict with %s: this run has resolved %d already", q.in.URL, q.in.Base, RoundsMax)
		return false
	}
	old := q.in.Head
	next, ok := q.s.Resolve(old)
	if !ok {
		return false
	}
	q.made++
	q.in.Head = next
	s := q.s.Rounds
	s.PullForward(old, next)
	s.Merged = func(string) bool { return true }
	s.MergedFrom = func(string) string { return old }
	s.Moved = func(string, bool) (string, string) { return "", "" }
	o := Rounds(RoundArgs{Head: next, Base: q.in.Base, URL: q.in.URL}, s)
	q.out.Lock, q.free = o.Lock, o.Lock
	switch {
	case o.Refusal != "":
		q.out.Refusal, q.out.Hold = o.Refusal, o.Hold
	case o.LandedLine != "":
		q.out.Landed = o.LandedLine
	case o.Landed:
		q.s.Free(o.Lock)
		q.out.Lock, q.out.Landed = "", roundsLanded(q.in.URL, next)
	default:
		if why, hold := s.Dropped(next); why != "" || hold != "" {
			q.out.Refusal, q.out.Hold = cmp.Or(why, roundNoWhy), hold
			return true
		}
		q.refuse(q.s.RedBase(q.in.Repo, q.in.Base))
	}
	return true
}

// stopped is queue_stopped: a stop that landed during the enqueue or before queued could stop the PR.
// ci_gate stop stops it, and merge refuses as unconfirmed.
func (q *queueEnqueueRun) stopped() {
	_, line := q.gate(cigateContext(q.d), "stop", q.in.Repo, q.in.N)
	q.refuse("unconfirmed (stopped by " + stoppedBy(cigateContext(q.d)).Error() + "): #" + q.in.N + " did not merge; " + line)
}

// gate runs ci_gate in-process under ctx, as $(ci_gate ...) runs it: its exit, and its stdout with
// the trailing newlines off. Its stop is ctx's end (queued's StopContext is a plain cancel of ctx).
func (q *queueEnqueueRun) gate(ctx context.Context, args ...string) (int, string) {
	var out bytes.Buffer
	d := q.d
	d.Context, d.Stdout = ctx, &out
	d.StopContext = func(p context.Context) (context.Context, context.CancelFunc) { return context.WithCancel(p) }
	run := q.s.gate
	if run == nil {
		run = CIGate
	}
	rc := run(d, args)
	return rc, strings.TrimRight(out.String(), "\n")
}

// refuse ends the run with why, and reports whether why was empty: the step passed.
func (q *queueEnqueueRun) refuse(why string) bool {
	if why == "" {
		return true
	}
	q.out.Refusal = why
	return false
}

// done reports whether the run has ended, refused or landed.
func (q *queueEnqueueRun) done() bool { return q.out.Refusal != "" || q.out.Landed != "" }

// say prints one of bash's echo lines to merge's stdout.
func (q *queueEnqueueRun) say(format string, a ...any) {
	// The lines say what merge did; a stdout that cannot take one cannot be told so either.
	_, _ = fmt.Fprintf(q.d.Stdout, format+"\n", a...)
}

// queueRC is queue_rc: ci_gate queued's status, or 0 when it printed a merge (merged <commit>, or
// merged with none), which stands whatever a signal did to the process after it.
func queueRC(status int, out string) int {
	if queueEnqueueMerged.MatchString(out) {
		return queuedMerged
	}
	return status
}

// queueEnqueueLast is ${err##*$'\n'} of err="$(gh ... 2>&1)": the last line gh wrote, its trailing
// newlines off, which is stderr's when it wrote any, as gh writes its error after any body; for a gh
// that could not start, why.
func queueEnqueueLast(r iface.GhResult) string {
	if r.NoStart != nil {
		return r.NoStart.Error()
	}
	text := strings.TrimRight(string(r.Stderr), "\n")
	if text == "" {
		text = strings.TrimRight(string(r.Stdout), "\n")
	}
	return text[strings.LastIndex(text, "\n")+1:]
}

// queueEnqueueFirst is ${why%%$'\n'*}: why up to its first newline.
func queueEnqueueFirst(why string) string {
	first, _, _ := strings.Cut(why, "\n")
	return first
}

// queueEnqueueRest is ${why#*$'\n'}: why past its first newline, or all of it with none.
func queueEnqueueRest(why string) string {
	if _, rest, found := strings.Cut(why, "\n"); found {
		return rest
	}
	return why
}
