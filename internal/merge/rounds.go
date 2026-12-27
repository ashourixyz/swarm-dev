package merge

// rounds.go is base_rounds and base_wait (bin/lib/merge.sh), rule for rule: merge_pr's moved-base step
// for a story PR on the direct path. While the base has code the head lacks, GitHub merges the base
// in, the head becomes that merge, and merge waits for its CI with merge's lock freed, then takes the
// lock again. The binary's merge (cmd/swarm/merge.go) fills RoundSteps with each step's Go and
// calls Rounds from its direct branch. The queue branch (enqueue.go's resolve) calls it too, for the
// wait on a head merge made by resolving a conflict.

import (
	"strconv"
	"strings"
)

// RoundsMax is MERGE_BASE_ROUNDS: the rounds of merging a moved base in and waiting for the new head's
// CI before merge refuses.
const RoundsMax = 3

// roundNoWhy is the refusal of a step that refused and said nothing, so no such step reads as a pass.
const roundNoWhy = "a step of merge's base rounds refused and said nothing"

// RoundArgs is what base_rounds reads of merge_pr's locals: the head merge read, the PR's base and URL,
// and the lock merge_pr holds (its path).
type RoundArgs struct {
	Head, Base, URL, Lock string
}

// RoundSteps are the steps the rounds run, each bash's, called in bash's order and only where bash
// calls it. The switch closes each over the PR (repo, number, base, branch, target) and the waits.
type RoundSteps struct {
	// Merged is base_merged <target> <head>: an earlier merge run made head by merging the base in.
	Merged func(head string) bool
	// MergedFrom is base_merged_from <target> <head>: the head that merge was made from, or "".
	MergedFrom func(head string) string
	// Moved is base_moved (BaseMoved): the commits the base has that head lacks, "" with none, or a
	// refusal; merged makes each refusal say to pull first.
	Moved func(head string, merged bool) (behind, refusal string)
	// Update is merge_base_update (BaseUpdate), which prints its own lines: the new head, true when
	// merge's Union made it itself, or a refusal.
	Update func(head, behind string, merged bool) (next string, resolved bool, refusal string)
	// PullForward is pull_forward <old> <next>, which never fails.
	PullForward func(old, next string)
	// Clock is merge_look --clock: `on <seconds>` or `limit <line>`, with `on -` for a look that failed.
	Clock func() string
	// CI is base_ci <old> <head> (BaseCI), given the seconds the whole wait has left: green, or the
	// cause (BaseCINoRun is the one the wait tells apart) and the refusal.
	CI func(old, head, left string) (green bool, cause, why string)
	// PRNow is base_pr_now (BasePRNow): the PR merged elsewhere, a refusal, or neither to go on.
	PRNow func(head string) (landed bool, refusal string)
	// Dropped is dropped_hold on head: "" to pass, else the refusal and its hold kind.
	Dropped func(head string) (refusal, hold string)
	// Take is merge_lock <repo> <base> <then> with its looks (TakeMergeLock): the lock's path, a look's
	// merged line (the take frees the lock first), or a refusal, which ends with then.
	Take func(then string) (lock, landed, refusal string)
	// Free frees a lock Take took (bash's rm -rf).
	Free func(lock string)
}

// RoundsOut is how the rounds ended: the head to merge, or the one they ended on, and the lock held,
// "" when none is (merge_pr's refusal path frees it, as bash's EXIT trap did). Landed is BASE_LANDED:
// the PR read MERGED after a wait. LandedLine is a look's merged line, which merge_landed ends the run
// with. Refusal and its hold kind are merge_fail's.
type RoundsOut struct {
	Head, Lock    string
	Landed        bool
	LandedLine    string
	Refusal, Hold string
}

// roundRun is one run of the rounds: their args, steps and outcome so far, and BASE_UNGREEN, set by a
// wait that ended on no workflow run.
type roundRun struct {
	a       RoundArgs
	s       RoundSteps
	out     RoundsOut
	ungreen bool
}

// roundsLanded is merge_landed's line for rounds that ended Landed on head: the PR merged elsewhere.
func roundsLanded(url, head string) string {
	return "already merged: " + url + " merged while this run waited on " + droppedShort(head) +
		", by another swarm.sh merge or by hand; reconciling"
}

// Rounds is base_rounds. A head an earlier run made (Merged) is waited on first. Then each round reads
// the PR again after a wait (PRNow), and the base (Moved): nothing behind gives the head. Past RoundsMax
// rounds it refuses; else it frees the lock, has the base merged in (Update), pulls the builder's
// worktree forward and waits on the new head, which the dropped-lines hold then checks when merge's
// Union made it.
func Rounds(a RoundArgs, s RoundSteps) RoundsOut {
	r := &roundRun{a: a, s: s, out: RoundsOut{Head: a.Head, Lock: a.Lock}}
	waited := false
	if s.Merged(a.Head) {
		old := s.MergedFrom(a.Head)
		if old == "" {
			old = a.Head
		}
		if !r.wait(old) {
			return r.out
		}
		waited = true
	}
	for n := 0; r.round(n, waited); n++ {
		waited = true
	}
	return r.out
}

// round is base_rounds' round n, from 0: true once it has merged the base in and waited, for the next
// round to read the base again; false when the rounds end, r.out saying how. From round 1, and for a
// head an earlier run made, the branch holds GitHub's merge, which the builder's worktree lacks, so each
// refusal says to pull first.
func (r *roundRun) round(n int, waited bool) bool {
	if waited && !r.prNow() {
		return false
	}
	old := r.out.Head
	merged := n > 0 || r.s.Merged(old)
	behind, refusal := r.s.Moved(old, merged)
	switch {
	case refusal != "":
		return r.refuse(refusal, "")
	case behind == "":
		return false
	case n >= RoundsMax:
		return r.refuse(r.capped(n), "")
	}
	r.free()
	next, resolved, refusal := r.s.Update(old, behind, merged)
	if refusal != "" {
		return r.refuse(refusal, "")
	}
	r.out.Head = next
	r.s.PullForward(old, next)
	if !r.wait(old) {
		return false
	}
	if !resolved {
		return true
	}
	// A head merge's Union made is merge's own merge, not GitHub's: the dropped-lines check runs on it.
	if refusal, hold := r.s.Dropped(next); refusal != "" || hold != "" {
		return r.refuse(refusal, hold)
	}
	return true
}

// capped is the refusal once the base has moved again after n rounds.
func (r *roundRun) capped(n int) string {
	h7 := cutRunes(r.out.Head, shortSHA)
	state := "is green on " + r.a.Base + " as it was"
	if r.ungreen {
		state = "had a pull_request workflow with no run when its wait ended"
	}
	return "base merged, still moving: " + r.a.Base + " gained code " + h7 + " lacks again after " + strconv.Itoa(n) +
		" rounds of merging it into " + r.a.URL + " and waiting for CI (MERGE_BASE_ROUNDS); " + h7 + " " + state +
		": once " + r.a.Base + " is quiet, " + r.toRun()
}

// toRun is what the rounds' refusals say to run next, on the head they ended on.
func (r *roundRun) toRun() string {
	h := r.out.Head
	return "wait-pr --head " + h + " " + r.a.URL + ", then merge --head " + h + " " + r.a.URL + "; " + PullFirst
}

// wait is base_wait on the head GitHub's merge of the base into old made: the lock freed, as the CI
// wait can be long and other merges into the base go on meanwhile, the wait no longer than the whole
// wait has left, then the lock taken again. A failed wait refuses with CI's why after PRNow's and the
// clock's own reasons, unless it ended on no workflow run while the base has moved since: the PR's
// merge ref follows the base, so a workflow the base gained after this head was made never runs here,
// and the next round merges the base in again, which starts it. Such a head is not called green after.
// True to go on; false when the rounds end, r.out saying how.
func (r *roundRun) wait(old string) bool {
	r.free()
	r.ungreen = false
	left, ok := r.clock()
	if !ok {
		return false
	}
	state := "which is green"
	if green, cause, why := r.s.CI(old, r.out.Head, left); !green {
		if !r.waitFailed(cause, why) {
			return false
		}
		r.ungreen = true
		state = "whose wait ended on no workflow run"
	}
	lock, landed, refusal := r.s.Take("GitHub's merge of " + r.a.Base + " made " + cutRunes(r.out.Head, shortSHA) + ", " +
		state + ": once that merge is done, " + r.toRun())
	r.out.Lock = lock
	switch {
	case refusal != "":
		return r.refuse(refusal, "")
	case landed != "":
		r.out.LandedLine = landed
		return false
	}
	return true
}

// waitFailed is base_wait after a CI wait that was not green: true only for a no workflow run whose
// base has moved since.
func (r *roundRun) waitFailed(cause, why string) bool {
	if !r.prNow() {
		return false
	}
	// A wait cut short at the whole wait's limit refuses with the limit's line.
	if _, ok := r.clock(); !ok {
		return false
	}
	if cause != BaseCINoRun {
		return r.refuse(why, "")
	}
	behind, refusal := r.s.Moved(r.out.Head, true)
	switch {
	case refusal != "":
		return r.refuse(refusal, "")
	case behind == "":
		return r.refuse(why, "")
	}
	return true
}

// prNow is base_pr_now after a wait: true while the PR is open at the head.
func (r *roundRun) prNow() bool {
	landed, refusal := r.s.PRNow(r.out.Head)
	if landed {
		r.out.Landed = true
		return false
	}
	return refusal == "" || r.refuse(refusal, "")
}

// clock is merge_waited --clock: the clock's look, acted on as merge_act acts on any look. `on` gives
// the seconds left; `merged` ends the rounds as merged elsewhere with its line; anything else refuses
// with what follows its first word.
func (r *roundRun) clock() (string, bool) {
	line := r.s.Clock()
	if left, ok := strings.CutPrefix(line, "on "); ok {
		return left, true
	}
	if landed, ok := strings.CutPrefix(line, "merged "); ok {
		r.out.LandedLine = landed
		return "", false
	}
	if _, why, ok := strings.Cut(line, " "); ok {
		line = why
	}
	return "", r.refuse(line, "")
}

// free frees the lock the rounds hold, if any.
func (r *roundRun) free() {
	if r.out.Lock != "" {
		r.s.Free(r.out.Lock)
		r.out.Lock = ""
	}
}

// refuse ends the rounds with why and its hold kind, and is false for its callers to return.
func (r *roundRun) refuse(why, hold string) bool {
	if why == "" {
		why = roundNoWhy
	}
	r.out.Refusal, r.out.Hold = why, hold
	return false
}
