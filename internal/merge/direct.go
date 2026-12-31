package merge

import (
	"fmt"
	"io"
	"strings"
	"time"
)

// merge_pr's direct branch (bin/lib/merge.sh), with merged_state and review_required, and pull_forward's
// glue, rule for rule. The binary's merge (cmd/swarm/merge.go) fills each step from its own Go. Every step
// the branch calls that is not its own comes in as a func of DirectSteps: the lock, release_moved,
// base_moved, the rounds, ci_gate admin, the red-base step and record_event. gh's calls go through
// Deps.Host under Deps.Context, with no bound of their own, as bash gives them none.

// directReads is MERGE_READS: how many times the PR is read back after gh pr merge.
const directReads = 5

// DirectHoldReview is the hold kind of a merge GitHub refused only for a required review, or of a PR
// whose auto-merge waited on one.
const DirectHoldReview = "review"

// DirectReviewWhat is the what a merge held for DirectHoldReview records on the item in review
// (ProtectedNote), which status's row, wait --lead's merge: line and stalls read back.
const DirectReviewWhat = "the repo requires an approving review"

// DirectRelease is merge_pr's --release route. LeadFlag is --lead's, "" a story PR's, and any other
// route --board's.
const DirectRelease = "--release"

const (
	directUnreadable     = "unreadable"      // merged_state's state when its last read failed
	directMergedState    = "MERGED"          // GitHub's state of a merged PR
	directReviewRequired = "REVIEW_REQUIRED" // gh's word, and the reviewDecision, for a review the base requires
	directAdminHint      = "--admin"         // gh's hint to merge past the base's rules, a required review among them
	directTell           = "tell: "          // starts the pull's answer when it left the worktree as it is
)

// DirectArgs is what the direct branch reads of merge_pr's locals.
type DirectArgs struct {
	Route    string        // merge_pr's only: "", --board, --release or --lead
	Target   string        // MERGE_TARGET, which the merge ok line names
	URL      string        // the PR's URL
	Repo     string        // owner/repo
	PR       string        // the PR's number
	Base     string        // the base it merges into
	Head     string        // the pinned head
	Method   string        // squash, merge or rebase
	Admin    bool          // merge_admin = on
	ReadWait time.Duration // MERGE_READ_WAIT, between the reads back
}

// DirectSteps is what the direct branch runs through, each in bash's order and only where bash runs it.
type DirectSteps struct {
	// Lock is merge_lock <repo> <base>: the lock's path once taken; or a look's line that ends the run as
	// merged elsewhere, or why it refused, with no lock held.
	Lock func() (lock, landed, why string)
	// Free is the lock's rm -rf.
	Free func(lock string)
	// ReleaseMoved is release_moved, on --release: why it refused, or "".
	ReleaseMoved func() string
	// BaseMoved is base_moved <repo> <head> <base> <pr>, on --lead: the commits to merge in ("" for
	// none), or why it refused.
	BaseMoved func() (count, why string)
	// Rounds is base_rounds, on a story PR, given the head and the lock held.
	Rounds func(head, lock string) DirectRounds
	// AdminCheck is ci_gate admin <repo> <base> <head> <method>: whether it passed, and what it said.
	AdminCheck func(head string) (why string, ok bool)
	// RedBase is red_base <repo> <base>, on a story PR: why it refused, or "".
	RedBase func() string
	// Record is record_event, given its fields in order.
	Record func(fields ...string)
}

// DirectRounds is how base_rounds ended. At most one of Landed, Why and BaseLanded is set.
type DirectRounds struct {
	Head       string // the head to merge, which a round's merge of the base moves
	Lock       string // the lock held now: "" once a wait freed it and no retake followed
	Landed     string // a look's line that ends the run as merged elsewhere
	BaseLanded bool   // the PR merged elsewhere while a wait ran (BASE_LANDED)
	Why, Hold  string // a refusal, and its hold kind
}

// DirectResult is how the branch ended: merged (Merge, the merge commit), landed (Landed, the line
// merge_landed prints), or refused (Why, with Hold the hold kind or ""). The lock is free in each.
type DirectResult struct {
	Merge  string
	Landed string
	Why    string
	Hold   string
}

// DirectMerge is merge_pr's direct branch: it takes the lock, runs the route's steps under it, merges
// with gh pr merge pinned to the head and reads the PR back. On a merge it frees the lock, records
// `merge <target> ok` and prints the merged: line, as bash does. On a refusal it frees the lock before
// it returns, where bash's EXIT trap freed it once merge_fail had recorded the refusal: the caller's
// refusal path records it, and frees no lock of this branch's.
func DirectMerge(d Deps, s DirectSteps, a DirectArgs) DirectResult {
	lock, landed, why := s.Lock()
	if landed != "" || why != "" {
		return DirectResult{Landed: landed, Why: why}
	}
	r, head, lock := directLocked(d, s, a, lock)
	if lock != "" {
		s.Free(lock)
	}
	if r.Merge != "" {
		s.Record("merge", a.Target, "ok")
		_, _ = fmt.Fprintf(d.Stdout, "merged: %s (%s, head %s, merge commit %s); waiting for CI on %s\n",
			a.URL, a.Method, droppedShort(head), droppedShort(r.Merge), a.Base)
	}
	return r
}

// directLocked is the branch under the lock: the route's steps, then the merge. It gives the head
// merged (the rounds may move it) and the lock still held, "" for none.
func directLocked(d Deps, s DirectSteps, a DirectArgs, lock string) (DirectResult, string, string) {
	head := a.Head
	switch a.Route {
	case DirectRelease:
		if why := s.ReleaseMoved(); why != "" {
			return DirectResult{Why: why}, head, lock
		}
	case LeadFlag:
		count, why := s.BaseMoved()
		if why == "" && count != "" {
			why = LeadFlag + ": " + a.Base + " has " + count + " commits " + droppedShort(head) +
				" lacks, so its CI never ran with them: merge origin/" + a.Base + " in, push, and run swarm.sh merge " +
				LeadFlag + " again once the new head is green"
		}
		if why != "" {
			return DirectResult{Why: why}, head, lock
		}
	case "":
		rd := s.Rounds(head, lock)
		head, lock = rd.Head, rd.Lock
		if r, done := directRounded(s, a, rd); done {
			return r, head, lock
		}
	}
	return directCall(d, a, head), head, lock
}

// directRounded is what follows the rounds on a story PR, done when it ends the branch: the rounds'
// own end, the admin check again when the head moved under merge_admin = on, and the red-base step.
func directRounded(s DirectSteps, a DirectArgs, rd DirectRounds) (DirectResult, bool) {
	switch {
	case rd.Landed != "":
		return DirectResult{Landed: rd.Landed}, true
	case rd.Why != "":
		return DirectResult{Why: rd.Why, Hold: rd.Hold}, true
	case rd.BaseLanded:
		return DirectResult{Landed: roundsLanded(a.URL, rd.Head)}, true
	}
	// --admin skips every rule on the base, and ci_gate admin read the head before the base merged in.
	if rd.Head != a.Head && a.Admin {
		if why, ok := s.AdminCheck(rd.Head); !ok {
			return DirectResult{Why: "--admin may not merge " + droppedShort(rd.Head) + " into " + a.Base + ": " + why + "; " + PullFirst}, true
		}
	}
	if why := s.RedBase(); why != "" {
		return DirectResult{Why: why}, true
	}
	return DirectResult{}, false
}

// directCall is gh pr merge and the read back: a merge, or the refusal for a PR that does not read as
// merged. A failed gh pr merge on a PR that reads open or closed never reached a merge, and one GitHub
// refused only for a required review is held for the user.
func directCall(d Deps, a DirectArgs, head string) DirectResult {
	args := []string{"pr", "merge", a.PR, "--repo", a.Repo, "--" + a.Method, "--match-head-commit", head}
	if a.Admin {
		args = append(args, directAdminHint)
	}
	r := d.Host.Run(cigateContext(d), args...)
	why := directSaid(r.Stdout, r.Stderr, r.NoStart)
	state, oid := directState(d, a)
	if state == directMergedState && fullSHA.MatchString(oid) {
		return DirectResult{Merge: oid}
	}
	if !directRan(r.Exit, r.Signal, r.NoStart, r.CutShort) && state != directUnreadable {
		if directReview(d, a, why) {
			return DirectResult{Why: directReviewHeld(a.URL), Hold: DirectHoldReview}
		}
		return DirectResult{Why: "gh pr merge failed: " + directLast(why)}
	}
	if state == directMergedState {
		state = "MERGED, no merge commit"
	}
	return DirectResult{Why: "unconfirmed (" + state + "): gh pr merge ran, but " + a.URL + " does not read as merged; check it by hand"}
}

// directState is merged_state: the PR read back up to directReads times, a.ReadWait apart, until it
// reads MERGED with a full merge commit. It gives the last read's state and merge commit, the state
// unreadable when that read failed or gave none.
func directState(d Deps, a DirectArgs) (string, string) {
	ctx := cigateContext(d)
	sleep := cigateSleep(ctx, d.Sleep)
	state, oid := "", ""
	for try := 1; try <= directReads; try++ {
		state, oid = directRead(d, a)
		if state == directMergedState && fullSHA.MatchString(oid) {
			break
		}
		if try != directReads {
			sleep(a.ReadWait)
		}
	}
	if state == "" {
		state = directUnreadable
	}
	return state, oid
}

// directRead is one of merged_state's reads: gh pr view's state and merge commit, as its json helper
// prints them and read -r splits the line. A gh that fails, or an answer the helper's Python raises on,
// reads as unreadable.
func directRead(d Deps, a DirectArgs) (string, string) {
	r := d.Host.Run(cigateContext(d), "pr", "view", a.PR, "--repo", a.Repo, "--json", "state,mergeCommit")
	if !directRan(r.Exit, r.Signal, r.NoStart, r.CutShort) {
		return directUnreadable, ""
	}
	line, ok := directStateLine(string(r.Stdout))
	if !ok {
		return directUnreadable, ""
	}
	line, _, _ = strings.Cut(line, "\n")
	f := strings.FieldsFunc(line, func(c rune) bool { return c == ' ' || c == '\t' })
	switch len(f) {
	case 0:
		return "", ""
	case 1:
		return f[0], ""
	}
	return f[0], strings.Join(f[1:], " ")
}

// directStateLine is the json helper's d['state'] + ' ' + ((d['mergeCommit'] or {}).get('oid') or ""),
// false where Python raises: no JSON object, a state that is missing or no string, no mergeCommit key,
// a mergeCommit that is neither falsy nor an object, or an oid that is neither falsy nor a string.
func directStateLine(text string) (string, bool) {
	v, err := Loads(text)
	o, isObj := v.(*Object)
	if err != nil || !isObj {
		return "", false
	}
	st, hasState := o.Get("state")
	s, isStr := st.(string)
	mc, hasCommit := o.Get("mergeCommit")
	if !hasState || !isStr || !hasCommit {
		return "", false
	}
	ov, err := pyOrGet(mc, "oid")
	if err != nil {
		return "", false
	}
	oid, ok := pyOrStr(ov)
	return s + " " + oid, ok
}

// directReview is review_required: the failed merge's output says REVIEW_REQUIRED or gives gh's --admin
// hint, and the PR's reviewDecision reads REVIEW_REQUIRED. gh gives the hint for other rules on the base
// too, so the read decides; its stdout alone counts, whatever its exit, so a read that fails is no.
func directReview(d Deps, a DirectArgs, why string) bool {
	if !strings.Contains(why, directReviewRequired) && !strings.Contains(why, directAdminHint) {
		return false
	}
	r := d.Host.Run(cigateContext(d), "pr", "view", a.PR, "--repo", a.Repo, "--json", "reviewDecision", "-q", ".reviewDecision")
	return originSubst(string(r.Stdout)) == directReviewRequired
}

// directReviewHeld is the refusal of the PR at url that waits on a review the repo requires, which goes
// with DirectHoldReview; the queue branch gives it too.
func directReviewHeld(url string) string {
	return "held: " + url + " (the repo requires an approving review); the user merges it"
}

// directRan reports whether gh started, ran to its end and exited 0.
func directRan(exit, signal int, noStart error, cut bool) bool {
	return noStart == nil && !cut && signal == 0 && exit == 0
}

// directSaid is what gh wrote, as $(... 2>&1) keeps it: stdout then stderr, NUL bytes and trailing
// newlines off. A gh that did not start gives why.
func directSaid(stdout, stderr []byte, noStart error) string {
	if noStart != nil {
		return noStart.Error()
	}
	return originSubst(string(stdout) + string(stderr))
}

// directLast is ${s##*$'\n'} of s as a command substitution keeps it: its last line.
func directLast(s string) string {
	s = originSubst(s)
	return s[strings.LastIndexByte(s, '\n')+1:]
}

// DirectPullSteps is what DirectPullForward runs through.
type DirectPullSteps struct {
	// Worktree is the story's worktree (its story file, repo_dir of its repo: line, worktree_for there);
	// false for a target with no story file, or a repo dir that cannot be named.
	Worktree func(slug string) (string, bool)
	// Pull is PullForward on a: what it printed, and its exit.
	Pull func(a PullForwardArgs) (out string, code int)
	// Nudge is swarm.sh tell <slug> nudge with msg as its file's text, within wait: what it wrote to
	// stdout and stderr, and its exit; err when the message's file could not be made.
	Nudge func(slug, msg string, wait time.Duration) (out string, code int, err error)
}

// DirectPullForward is pull_forward's glue: after a merge of the base into story a.Slug's PR (its head
// a.New, from a.Old), bring the builder's worktree along with PullForward, a.Wait (PULL_FORWARD_WAIT)
// bounding its fetch, or, when it left the worktree as it is (`tell: <why>`, then the message), tell
// the builder to pull within a.Wait, printing the nudged: line or a warning. A target with no story
// file is left as it is. It never fails, so merge goes on, or refuses, as before.
func DirectPullForward(w io.Writer, s DirectPullSteps, a PullForwardArgs) {
	wt, ok := s.Worktree(a.Slug)
	if !ok {
		return
	}
	a.Worktree = wt
	out, code := s.Pull(a)
	out = originSubst(out)
	new7 := droppedShort(a.New)
	if code != 0 || !strings.HasPrefix(out, directTell) {
		if out != "" {
			_, _ = fmt.Fprintln(w, out)
		}
		if code != 0 {
			_, _ = fmt.Fprintf(w, "warning: %s's worktree may lack %s, and its builder was not told: _pull-forward failed (exit %d)\n", a.Slug, new7, code)
		}
		return
	}
	first, msg, found := strings.Cut(out, "\n")
	why := strings.TrimPrefix(first, directTell)
	if !found {
		msg = out // ${out#*$'\n'} with no newline keeps the whole
	}
	said, code, err := s.Nudge(a.Slug, msg+"\n", a.Wait)
	if err != nil {
		_, _ = fmt.Fprintf(w, "warning: %s's worktree lacks %s (%s), and its builder was not told: mktemp failed\n", a.Slug, new7, why)
		return
	}
	if code == 0 {
		_, _ = fmt.Fprintf(w, "nudged: %s's builder to pull %s into its worktree (%s): %s\n", a.Slug, new7, why, directLast(said))
		return
	}
	_, _ = fmt.Fprintf(w, "warning: %s's worktree lacks %s (%s), and telling its builder failed (exit %d: %s); it pulls origin's %s before its next push\n",
		a.Slug, new7, why, code, directLast(said), a.Branch)
}
