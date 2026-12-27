package merge

// BaseUpdate, merge_base_update's request to GitHub to merge a PR's base in, its reads of the head
// after it and its hand-off of a conflict to a resolver (bin/lib/merge.sh:783-820,850-852), with
// base_union_try's lines around the resolver (:862-879), as bin/lib/merge.sh had them before
// base-update-switch. The checks on the head GitHub made are NewHeadCheck's (basecheck.go). The
// binary's _base-update entry (cmd/swarm/base_update.go) runs it for bash's merge_base_update, with
// Union as its resolver.

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// baseupdateReads is how many times BaseUpdate reads the head after GitHub takes the request (bash's
// MERGE_UPDATE_READS, before base-update-switch).
const baseupdateReads = 20

// baseupdate422 is gh's mark for a 422 on its error line, after a space at the line's end.
const baseupdate422 = "(HTTP 422)"

// baseupdateNoWhy is the not-resolved line's why when the resolver gave none.
const baseupdateNoWhy = "the try said nothing"

// BaseUpdateArgs is what merge_base_update reads: its arguments and the merge_pr locals it uses.
type BaseUpdateArgs struct {
	Repo, N, URL string // the PR: <owner/repo>, its number and its URL
	Head, Base   string // the head merge read, and the base it asks GitHub to merge in
	Branch       string // the PR's branch, which the resolved line names (merge_pr's branch)
	Behind       int    // the commits Head lacks (bash's $5)
	// Merged says Head is GitHub's earlier merge of the base, which the builder's worktree lacks
	// (bash's $6 set), so the conflict refusal says to pull the branch first.
	Merged bool
	// CISeconds is MERGE_CI_SECONDS's value as the base merged line names it.
	CISeconds string
	Wait      time.Duration // how long each gh call may take (BASE_MOVED_WAIT)
	ReadWait  time.Duration // the sleep between reads of the head (MERGE_READ_WAIT)
	// Resolve is the try on a conflict, base_union's: the signed merge it pushed and the files it
	// resolved, with ok; or why it could not, as the last line of what it printed, with !ok.
	Resolve func() (head string, files []string, why string, ok bool)
	// Record logs one outcome of merge's on the PR's slug: base-resolved, base-merged.
	Record func(outcome string)
}

// baseupdateText is the words every refusal shares.
type baseupdateText struct {
	why   string // what is wrong: the base moved past the head's CI
	again string // a failure GitHub's next request may not have: run merge again
	fix   string // a conflict's: the builder merges the base in
}

// BaseUpdate is merge_base_update, rule for rule. It asks GitHub to merge a.Base into a.Head
// (update-branch, pinned to a.Head). On a 422 it reads the head once more: still a.Head, it is a
// conflict, which goes to a.Resolve; once moved, that head is checked. On a yes it reads the head up to
// baseupdateReads times, a.ReadWait apart, until it moves. A moved head must pass NewHeadCheck. It
// prints the resolved and base merged lines to d.Stdout, records base-resolved and base-merged, and
// gives the new head, with true when a.Resolve made it: merge's own signed commit, which no new-head
// check would pass, so it goes to none. Every refusal is bash's merge_fail text, word for word. It
// never merges.
func BaseUpdate(d Deps, a BaseUpdateArgs) (string, bool, error) {
	w := baseupdateWords(a)
	head, resolved, err := baseupdateAsk(d, a, w)
	if err != nil || resolved {
		return head, resolved, err
	}
	if head == "" {
		if head, err = baseupdatePoll(d, a, w); err != nil {
			return "", false, err
		}
	}
	if _, err := NewHeadCheck(d, NewHead{Repo: a.Repo, URL: a.URL, Head: a.Head, New: head, Base: a.Base, Wait: a.Wait}); err != nil {
		return "", false, err
	}
	a.Record("base-merged " + head + " from " + a.Head)
	baseupdateMerged(d, a, head)
	return head, false, nil
}

// baseupdateWords is the refusals' shared words for a.
func baseupdateWords(a BaseUpdateArgs) baseupdateText {
	h7 := cutRunes(a.Head, shortSHA)
	fix := "merge origin/" + a.Base + " in, push, and merge the new head"
	if a.Merged {
		fix = "pull the branch first (it holds GitHub's merge " + h7 + "), then " + fix
	}
	return baseupdateText{
		why:   fmt.Sprintf("the base %s moved past %s's CI (%d commits it lacks)", a.Base, h7, a.Behind),
		again: fmt.Sprintf("merge brings %s in itself, with no merge-in from the builder: run merge --head %s %s again", a.Base, a.Head, a.URL),
		fix:   fix,
	}
}

// baseupdateAsk is the request and its answer. It gives "" when GitHub took it, a head that moved
// since a.Head after a 422, or the head a.Resolve made, with true; or the refusal.
func baseupdateAsk(d Deps, a BaseUpdateArgs, w baseupdateText) (string, bool, error) {
	ctx, cancel := context.WithTimeoutCause(cigateContext(d), a.Wait, errBasecheckWait)
	defer cancel()
	run := d.Host.Run(ctx, "api", "-X", "PUT", "-f", "expected_head_sha="+a.Head, "repos/"+a.Repo+"/pulls/"+a.N+"/update-branch")
	if run.CutShort && errors.Is(context.Cause(ctx), errBasecheckWait) {
		return "", false, fmt.Errorf("%s, and GitHub did not answer the request to merge it in within %ss (it may yet push its merge, a head to review): %s",
			w.why, baseupdateSecs(a.Wait), w.again)
	}
	if run.Exit == 0 {
		return "", false, nil
	}
	out := strings.TrimPrefix(baseupdateLast(string(run.Stderr)), "gh: ")
	if !strings.Contains(out, baseupdate422) {
		return "", false, fmt.Errorf("%s, and asking GitHub to merge it in failed (%s): %s", w.why, cmp.Or(out, "no error given"), w.again)
	}
	// A 422 is a conflict while the head is still a.Head. GitHub gives one too once the head has
	// moved: a push since merge read it, or GitHub's merge for another merge of this PR.
	out = strings.TrimSuffix(out, " "+baseupdate422)
	head, ok := baseupdateHead(d, a)
	if !ok || head == "" {
		return "", false, fmt.Errorf("%s, and GitHub would not merge it in (HTTP 422: %s), and gh cannot read the head again to tell a conflict from a branch that moved: %s",
			w.why, out, w.again)
	}
	if head != a.Head {
		return head, false, nil
	}
	return baseupdateResolve(d, a, w, out)
}

// baseupdateResolve is BaseResolve on a conflict GitHub would not merge in, with out, GitHub's 422
// message, for the refusal when it gives no head.
func baseupdateResolve(d Deps, a BaseUpdateArgs, w baseupdateText, out string) (string, bool, error) {
	head, ok := BaseResolve(d, a)
	if !ok {
		return "", false, fmt.Errorf("%s, and GitHub cannot merge it in, a conflict (HTTP 422: %s), which only the builder can resolve: %s", w.why, out, w.fix)
	}
	return head, true, nil
}

// BaseResolve is base_union_try: a.Resolve's merge of a.Base into a.Head, on a conflict GitHub will not
// merge itself. It records base-resolved then base-merged and prints the resolved and base merged lines,
// and gives the new head, whose CI the caller then waits for; or it prints why not and gives false, for
// the caller to refuse. base-resolved goes first, so a reader of a slug's last merge line
// (internal/next's MergeRefused) still finds base-merged. A try that says ok with no commit SHA is no
// merge, as bash's needs a `union: <sha>` line.
func BaseResolve(d Deps, a BaseUpdateArgs) (string, bool) {
	head, files, why, ok := a.Resolve()
	if !ok || !basecheckSHA.MatchString(head) {
		_, _ = fmt.Fprintf(d.Stdout, "not resolved: %s's conflict with %s: %s\n", a.URL, a.Base, baseupdateWhy(why))
		return "", false
	}
	a.Record("base-resolved " + head)
	a.Record("base-merged " + head + " from " + a.Head)
	_, _ = fmt.Fprintf(d.Stdout, "resolved: %s's conflict with %s was only in %s, where both sides only added lines: merge kept both sides (ours, then theirs) in %s, a signed commit it pushed to %s\n",
		a.URL, a.Base, strings.Join(files, ", "), cutRunes(head, shortSHA), a.Branch)
	baseupdateMerged(d, a, head)
	return head, true
}

// baseupdatePoll reads the head until it moves from a.Head, as GitHub merges in the background: the
// head moves a moment after it says yes. A read that gives "" ends the reads, as bash's does. Each
// sleep between reads ends with d.Context, so a stop ends the reads at once.
func baseupdatePoll(d Deps, a BaseUpdateArgs, w baseupdateText) (string, error) {
	seen, head, sleep := false, "", cigateSleep(cigateContext(d), d.Sleep)
	for i := 1; i <= baseupdateReads; i++ {
		if out, ok := baseupdateHead(d, a); ok {
			seen = true
			if out != a.Head {
				head = out
				break
			}
		}
		if i < baseupdateReads {
			sleep(a.ReadWait)
		}
	}
	if head != "" {
		return head, nil
	}
	still := "its head was still " + cutRunes(a.Head, shortSHA)
	if !seen {
		still = "gh could not read its head"
	}
	return "", fmt.Errorf("%s; GitHub took the request to merge it in, but %s after %d reads %s s apart (it may yet push its merge, a head to review): %s",
		w.why, still, baseupdateReads, baseupdateSecs(a.ReadWait), w.again)
}

// baseupdateHead is gh pr view's headRefOid, cut at a.Wait, as bash's pipe into json prints it: false
// when gh fails or is cut short, or its answer is no JSON object with the key.
func baseupdateHead(d Deps, a BaseUpdateArgs) (string, bool) {
	ctx, cancel := context.WithTimeout(cigateContext(d), a.Wait)
	defer cancel()
	out, err := hostCalls{d.Host}.gh(ctx, "pr", "view", a.N, "--repo", a.Repo, "--json", "headRefOid")
	if err != nil {
		return "", false
	}
	v, err := Loads(out)
	if err != nil {
		return "", false
	}
	if v, ok := basecheckKeys(v, "headRefOid"); ok {
		return strings.TrimRight(Str(v), "\n"), true
	}
	return "", false
}

// baseupdateMerged prints the base merged line for head, a.Head with a.Base merged in.
func baseupdateMerged(d Deps, a BaseUpdateArgs, head string) {
	_, _ = fmt.Fprintf(d.Stdout, "base merged: %s is now %s (%s with %s merged in); waiting up to %ss for its CI\n",
		a.URL, cutRunes(head, shortSHA), cutRunes(a.Head, shortSHA), a.Base, a.CISeconds)
}

// baseupdateWhy is the not-resolved line's why from the resolver's: its last line, each tab made a
// space and every other control character dropped, less a leading "swarm: " then "base-union: ", or
// baseupdateNoWhy when nothing is left.
func baseupdateWhy(why string) string {
	last := baseupdateLast(why)
	b := make([]byte, 0, len(last))
	for i := 0; i < len(last); i++ {
		switch c := last[i]; {
		case c == '\t':
			b = append(b, ' ')
		case c >= 0x20 && c != 0x7f:
			b = append(b, c)
		}
	}
	s := strings.TrimPrefix(strings.TrimPrefix(string(b), "swarm: "), "base-union: ")
	return cmp.Or(s, baseupdateNoWhy)
}

// baseupdateLast is the last line of s as $(...) then ${s##*$'\n'} give it: trailing newlines dropped.
func baseupdateLast(s string) string {
	s = strings.TrimRight(s, "\n")
	return s[strings.LastIndexByte(s, '\n')+1:]
}

// baseupdateSecs is a wait in seconds as the words name it.
func baseupdateSecs(w time.Duration) string {
	return strconv.FormatFloat(w.Seconds(), 'f', -1, 64)
}
