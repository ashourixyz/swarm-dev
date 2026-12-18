package merge

// mergesonly.go is base_merges_only (bin/lib/merge.sh): whether a PR's head adds to the head a review
// passed nothing but git's own clean merges of its base, or merges of it that leave the PR's own diff
// as it was, so merge --head and review --head may take that head with no new review. The binary's
// _base-merges-only entry (cmd/swarm/merges_only.go) runs it for bash.

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// mergesOnlyWho starts each stop of the fetch, as bash's pr_fetch base-merges named it.
const mergesOnlyWho = "base-merges"

// The fields of one rev-list --parents line: the commit, then its parents.
const (
	mergesOnlyCommit = 0
	mergesOnlyFirst  = 1
	mergesOnlySecond = 2
	mergesOnlyMost   = 3 // a line with more fields merges more than two parents
)

// mergesOnlyDel is the one control character above the space: DEL, which tr -d '\000-\037\177' takes out too.
const mergesOnlyDel = 0x7f

// The carry's two kinds of refusal: the PR's own diff differs, or a read for the compare failed.
const (
	mergesOnlyDiffers    = "is not the same"
	mergesOnlyUncompared = "cannot be compared"
)

// mergesOnlyShow is the remerge read of one merge, the commit and -- after it: its diff from the tree
// git's own merge of its parents makes, in git's plain two-part conflict style. --no-show-signature
// keeps a signed merge's gpg lines (log.showSignature) out of it, and --ignore-submodules=none keeps a
// submodule pointer set by hand in it whatever diff.ignoreSubmodules or a .gitmodules ignore = all says.
var mergesOnlyShow = []string{"-c", "merge.conflictStyle=merge", "show", "--remerge-diff", "--format=", "--no-color",
	"--no-ext-diff", "--no-textconv", "--no-show-signature", "--ignore-submodules=none"}

// mergesOnlyDiff is the carry's read of a head's own diff, the merge base and the head after it, as
// cmd/swarm/carry.go's carryDiffArgs reads it for _review-carry.
var mergesOnlyDiff = []string{"diff-tree", "-r", "-z", "--no-renames", "--ignore-submodules=none"}

// mergesOnlyBreaks turns each line break in git's start error into a space, as carry.go's
// droppedBreaks does, so the line stays one line.
var mergesOnlyBreaks = strings.NewReplacer("\r\n", " ", "\n", " ", "\r", " ")

// MergesOnlyArgs are base_merges_only's: Fetch is the fetch's (PRFetch, its Who set here), whose Head
// is the PR's head and Base its base; Reviewed is the head the review passed, and GitMin the oldest git
// with git show --remerge-diff (bash's DROPPED_GIT_MIN).
type MergesOnlyArgs struct {
	Fetch            PRFetchArgs
	Reviewed, GitMin string
}

// MergesOnlyResult is what the read found: the head is Reviewed plus Merges, oldest first, each git's
// own clean merge of the base; or Carried, a merge that is not git's own leaving the PR's own diff as it
// was; or neither, with Why the one line that says why the head needs a new review.
type MergesOnlyResult struct {
	Merges  []string
	Carried bool
	Why     string
}

// MergesOnly is base_merges_only. It needs git at GitMin or newer (RemergeGit), fetches the PR's head
// and base (PRFetch, as base-merges) and walks the head's first parents back to Reviewed, which must
// be on that walk, not only somewhere in the head's history. Every commit on the walk must have two
// parents, the second on the fetched base, and an empty git show --remerge-diff: its tree is the one
// git's own merge of its parents makes, so it holds no resolved conflict, no dropped base line and no
// edit. At the first merge, oldest first, whose remerge-diff is not empty, the PR's own diff on both
// heads decides (mergesOnlyCarry). The error is the fetch's stop, which bash's pr_fetch died with; the
// refs the fetch made are deleted on every return after it, as the subshell's EXIT trap deleted them.
func MergesOnly(d PRFetchDeps, a MergesOnlyArgs) (MergesOnlyResult, error) {
	if ver, ok := RemergeGit(d.Repo, a.GitMin); !ok {
		if ver == "" {
			ver = RemergeUnknown // ${ver:-of unknown version}
		}
		return mergesOnlyNo("git " + ver + " is below " + a.GitMin + ", the first with git show --remerge-diff, which reads its merges"), nil
	}
	a.Fetch.Who = mergesOnlyWho
	f, err := PRFetch(d, a.Fetch)
	if err != nil {
		return MergesOnlyResult{}, err
	}
	defer DropRefs(d.Drop, f.Dir, f.Ref)
	g := mergesOnlyGit{repo: d.Repo, dir: f.Dir}
	merges, res := mergesOnlyWalk(g, f.Tip, a)
	if res.Why != "" {
		return res, nil
	}
	return mergesOnlyRemerge(g, f.Tip, a, merges), nil
}

// mergesOnlyWalk is the walk from a's head back to Reviewed: the merges on it, oldest first, or the
// refusal that says which rule a commit broke, the newest such commit first.
func mergesOnlyWalk(g mergesOnlyGit, tip string, a MergesOnlyArgs) ([]string, MergesOnlyResult) {
	want, head, base := a.Reviewed, a.Fetch.Head, a.Fetch.Base
	if !g.ok("merge-base", "--is-ancestor", want, head) {
		return nil, mergesOnlyNo(droppedShort(want) + " is not in its history")
	}
	// Each line a commit and its parents, newest first, from the head down to the child of Reviewed.
	got, why := g.run("rev-list", "--first-parent", "--parents", want+".."+head, "--")
	if why != "" || got.Code != 0 {
		return nil, mergesOnlyNo("git cannot list its commits since " + droppedShort(want))
	}
	chain := strings.Split(prFetchSubst(got.Stdout), "\n")
	if mergesOnlyField(strings.Fields(chain[len(chain)-1]), mergesOnlyFirst) != want {
		return nil, mergesOnlyNo(droppedShort(want) + " is not on its first-parent chain")
	}
	merges := make([]string, 0, len(chain))
	for _, line := range chain {
		f := strings.Fields(line)
		c, p2 := droppedShort(mergesOnlyField(f, mergesOnlyCommit)), mergesOnlyField(f, mergesOnlySecond)
		switch {
		case p2 == "":
			return nil, mergesOnlyNo(c + ", after " + droppedShort(want) + ", is a commit of its own, not a merge of " + base)
		case len(f) > mergesOnlyMost:
			return nil, mergesOnlyNo(c + ", after " + droppedShort(want) + ", merges more than two parents")
		case !g.ok("merge-base", "--is-ancestor", p2, tip):
			return nil, mergesOnlyNo("merge " + c + "'s second parent " + droppedShort(p2) + " is not on " + base)
		}
		merges = append(merges, f[mergesOnlyCommit])
	}
	for i, j := 0, len(merges)-1; i < j; i, j = i+1, j-1 {
		merges[i], merges[j] = merges[j], merges[i] // oldest first
	}
	return merges, MergesOnlyResult{}
}

// mergesOnlyRemerge reads each merge's remerge-diff, oldest first: all empty gives the merges, and the
// first that is not hands the head to the carry. A read that fails refuses, naming its last line.
func mergesOnlyRemerge(g mergesOnlyGit, tip string, a MergesOnlyArgs, merges []string) MergesOnlyResult {
	for _, c := range merges {
		got, why := g.run(append(append([]string{}, mergesOnlyShow...), c, "--")...)
		out := prFetchSubst(got.Stdout + got.Stderr) // 2>&1: a warning on stderr is not an empty diff
		if why != "" || got.Code != 0 {
			if why != "" {
				out = why
			}
			return mergesOnlyNo("git cannot remerge " + droppedShort(c) + ": " + out[strings.LastIndexByte(out, '\n')+1:])
		}
		if out != "" {
			return mergesOnlyCarry(g, tip, a, c)
		}
	}
	return MergesOnlyResult{Merges: merges}
}

// mergesOnlyCarry is the carry for merge c, whose remerge-diff is not empty: CarryReview over each
// head's own diff from its merge base with the fetched base (as _review-carry reads them, its words
// kept), so the head is Carried when the PR's own diff is the same on both, and refused, saying the
// diff is not the same or cannot be compared, when it is not or a read fails.
func mergesOnlyCarry(g mergesOnlyGit, tip string, a MergesOnlyArgs, c string) MergesOnlyResult {
	refuse := func(kind, why string) MergesOnlyResult {
		if why = mergesOnlyClean(why); why == "" {
			why = "the compare said nothing"
		}
		return mergesOnlyNo("merge " + droppedShort(c) + " is not git's own merge of its parents: its remerge-diff is not empty" +
			" (a resolved conflict, a dropped line or an edit), and the PR's own diff " + kind + ": " + why)
	}
	var diffs [2][]DiffEntry
	for i, head := range []string{a.Reviewed, a.Fetch.Head} {
		base, why := g.carryRead("merge-base", tip, head)
		if why != "" {
			return refuse(mergesOnlyUncompared, "_review-carry: cannot find the merge base of "+droppedShort(head)+" with the base: "+why)
		}
		raw, why := g.carryRead(append(append([]string{}, mergesOnlyDiff...), strings.TrimSpace(base), head)...)
		if why != "" {
			return refuse(mergesOnlyUncompared, "_review-carry: cannot list "+droppedShort(head)+"'s own diff: "+why)
		}
		list, err := ParseDiffTree(raw)
		if err != nil {
			return refuse(mergesOnlyUncompared, "_review-carry: "+err.Error())
		}
		diffs[i] = list
	}
	if ok, why := CarryReview(diffs[0], diffs[1]); !ok {
		return refuse(mergesOnlyDiffers, why)
	}
	return MergesOnlyResult{Carried: true}
}

// mergesOnlyNo is the refusal whose line is why.
func mergesOnlyNo(why string) MergesOnlyResult { return MergesOnlyResult{Why: why} }

// mergesOnlyField is the i'th of a line's fields, as read -r gives it: empty past the last.
func mergesOnlyField(f []string, i int) string {
	if i < len(f) {
		return f[i]
	}
	return ""
}

// mergesOnlyClean is a compare's why as bash read it: its last line, with every control character
// (bytes 0 to 31 and 127) taken out, as tr -d '\000-\037\177' did.
func mergesOnlyClean(why string) string {
	why = prFetchSubst(why)
	why = why[strings.LastIndexByte(why, '\n')+1:]
	kept := make([]byte, 0, len(why))
	for i := range len(why) {
		if why[i] >= ' ' && why[i] != mergesOnlyDel {
			kept = append(kept, why[i])
		}
	}
	return string(kept)
}

// mergesOnlyGit runs the read's git calls in the PR's clone through iface.Repo.
type mergesOnlyGit struct {
	repo iface.Repo
	dir  string
}

// run runs git -C <dir> with args, bounded by droppedGitBound, as bash's git ran them with no bound. It
// gives what git left, and, where git did not start or ran past the bound, the line that says so.
func (g mergesOnlyGit) run(args ...string) (iface.GitResult, string) {
	got, err := g.repo.Run(iface.GitCall{Dir: g.dir, Bound: droppedGitBound, Args: args})
	switch {
	case err != nil:
		return iface.GitResult{}, droppedNoStart + mergesOnlyBreaks.Replace(err.Error())
	case got.TimedOut:
		return got, fmt.Sprintf(droppedPastBound, droppedGitBound/time.Second)
	}
	return got, ""
}

// ok reports whether git -C <dir> args ran and exited 0, as `git ... 2>/dev/null` in a test reads it.
func (g mergesOnlyGit) ok(args ...string) bool {
	got, why := g.run(args...)
	return why == "" && got.Code == 0
}

// carryRead is carry.go's carryGit: git's stdout, or why it failed on one line: git did not start, ran
// past the bound, or exited non-zero (its stderr's first line).
func (g mergesOnlyGit) carryRead(args ...string) (string, string) {
	got, why := g.run(args...)
	switch {
	case why != "":
		return "", why
	case got.Code != 0:
		line, _, _ := strings.Cut(strings.TrimSpace(got.Stderr), "\n")
		return "", "git exited " + strconv.Itoa(got.Code) + ": " + strings.TrimSpace(line)
	}
	return got.Stdout, ""
}
