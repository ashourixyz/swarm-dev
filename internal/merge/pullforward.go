package merge

import (
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// pull_forward's git step (bin/lib/merge.sh), rule for rule: after GitHub, or merge's own base_union,
// merged the base into a story PR's branch (its head <new>, from <old>), bring the builder's worktree
// to <new>, or say why not and what to tell the builder. The story lookup and the tell itself, with
// its nudged: and warning lines, stay in the bash that runs swarm.sh tell.

// pullForwardGitBound bounds each git call but the fetch, which bash runs with no bound.
// ponytail: fixed, not a setting; PULL_FORWARD_WAIT-style knob if a worktree's status ever needs longer.
const pullForwardGitBound = 120 * time.Second

// PullForwardDeps is what PullForward reads through.
type PullForwardDeps struct {
	Repo  iface.Repo  // runs git in the worktree
	Store iface.Store // says whether the worktree folder is there
	// BaseResolved reports whether head is one merge's own base_union made, keeping both sides of a
	// list-file conflict (base_resolved), not GitHub's merge.
	BaseResolved func(head string) bool
}

// PullForwardArgs names the worktree and the base merge, as pull_forward's arguments and locals do.
type PullForwardArgs struct {
	Slug     string        // the story whose PR it is, as its lines name it
	Worktree string        // the builder's worktree
	Old, New string        // the PR's head before the base merge, and after
	Branch   string        // the PR's branch on origin
	Base     string        // the base merged in
	Wait     time.Duration // how long the fetch may take (PULL_FORWARD_WAIT)
}

// PullForwardResult is what PullForward did. All empty: nothing to do (no worktree folder, or one
// that already holds New). Pulled set: it fast-forwarded the worktree. Why set: it left the worktree
// as it is, for Why, and Tell is the two lines to tell the builder.
type PullForwardResult struct {
	Pulled string   // the pulled: line
	Why    string   // why the worktree was left as it is
	Tell   []string // the message for the builder, its two lines
}

// PullForward brings a's worktree to a.New when it is clean and at a.Old, with a fetch of origin's
// a.Branch within a.Wait and a fast-forward; any other worktree, and a fetch or fast-forward that
// fails, it leaves as it is and says what to tell its builder. It never fails.
func PullForward(d PullForwardDeps, a PullForwardArgs) PullForwardResult {
	if info, err := d.Store.Stat(a.Worktree); err != nil || !info.IsDir() {
		return PullForwardResult{}
	}
	at := ""
	if r := pullForwardGit(d, a, pullForwardGitBound, "rev-parse", "HEAD"); pullForwardOK(r) {
		at = strings.TrimSpace(r.Stdout)
	}
	if pullForwardOK(pullForwardGit(d, a, pullForwardGitBound, "merge-base", "--is-ancestor", a.New, "HEAD")) {
		return PullForwardResult{}
	}
	by, did := "GitHub's merge of "+a.Base, "had GitHub merge "+a.Base+" into"
	if d.BaseResolved(a.New) {
		by = "merge's own merge of " + a.Base + ", keeping both sides of a list-file conflict"
		did = "merged " + a.Base + " itself, keeping both sides of a list-file conflict, into"
	}
	why := pullForwardWhy(d, a, at)
	if why == "" {
		return PullForwardResult{Pulled: "pulled: " + a.Slug + "'s worktree " + a.Worktree + " is now at " +
			droppedShort(a.New) + ", fast-forwarded from " + droppedShort(a.Old) + " to " + by}
	}
	return PullForwardResult{Why: why, Tell: []string{
		"swarm.sh merge " + did + " your PR's branch " + a.Branch + ": its head is now " + a.New + " (" +
			droppedShort(a.Old) + " with " + a.Base + " merged in), which your worktree lacks, and merge left your worktree as it is: " + why + ".",
		"Before your next push, run git pull --ff-only origin " + a.Branch + "; a push without it is refused. " +
			"Commit your changes first if git refuses to pull over them, and if your branch has commits of its own since " +
			droppedShort(a.Old) + ", run git pull --no-rebase origin " + a.Branch + " instead.",
	}}
}

// pullForwardWhy fast-forwards a clean worktree at a.Old and gives "", or gives why it left the
// worktree as it is; at is the worktree's HEAD, "" where git could not read it.
func pullForwardWhy(d PullForwardDeps, a PullForwardArgs, at string) string {
	// bash's status has no bound: one cut at this bound, or that did not start, has not shown the
	// worktree clean, so it is left as it is. A status that exits non-zero reads as bash's does.
	st := pullForwardGit(d, a, pullForwardGitBound, "status", "--porcelain")
	if st.err != nil || st.TimedOut {
		return "git status --porcelain failed: " + pullForwardLast(st)
	}
	if st.Stdout != "" {
		return "it has uncommitted changes"
	}
	if at != a.Old {
		return "it is at " + droppedShort(at) + ", not " + droppedShort(a.Old)
	}
	if r := pullForwardGit(d, a, a.Wait, "fetch", "-q", "origin", a.Branch); !pullForwardOK(r) {
		return "git fetch origin " + a.Branch + " failed: " + pullForwardLast(r)
	}
	if r := pullForwardGit(d, a, pullForwardGitBound, "merge", "-q", "--ff-only", a.New); !pullForwardOK(r) {
		return "git merge --ff-only " + droppedShort(a.New) + " failed: " + pullForwardLast(r)
	}
	return ""
}

// pullForwardRun is one git call's result, with the error for a git that did not start.
type pullForwardRun struct {
	iface.GitResult
	err error
}

// pullForwardGit runs git -C <worktree> args, with no stdin, killed once bound passes.
func pullForwardGit(d PullForwardDeps, a PullForwardArgs, bound time.Duration, args ...string) pullForwardRun {
	r, err := d.Repo.Run(iface.GitCall{Dir: a.Worktree, Bound: bound, Args: args})
	return pullForwardRun{GitResult: r, err: err}
}

// pullForwardOK reports whether git started, exited 0 and ended within its bound.
func pullForwardOK(r pullForwardRun) bool { return r.err == nil && !r.TimedOut && r.Code == 0 }

// pullForwardLast is the last line of what git wrote, stdout then stderr, as bash's ${out##*$'\n'} of
// a $( 2>&1) reads it: trailing newlines dropped. A git that did not start gives the error's text.
func pullForwardLast(r pullForwardRun) string {
	if r.err != nil {
		return r.err.Error()
	}
	out := strings.TrimRight(r.Stdout+r.Stderr, "\n")
	return out[strings.LastIndex(out, "\n")+1:]
}
