package merge

// union.go is base_union (bin/lib/merge.sh, before union-switch): merge's own merge of the base into a
// PR's head when their conflict is only in append-only list files, keeping both sides, pushed to the
// PR's branch. The binary's _base-update entry (cmd/swarm/base_update.go) runs it as BaseUpdate's
// resolver, for bash's merge_base_update; the _base-union entry (cmd/swarm/base_union.go) runs it alone.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

const (
	// UnionGitMin is the oldest git with merge-tree --write-tree, which Union merges with (UNION_GIT_MIN).
	UnionGitMin = "2.38"
	// UnionSignWait is how long Union's signed commit may take: gpg may wait on a locked key (UNION_SIGN_WAIT).
	UnionSignWait = 60 * time.Second
	// unionWho starts each of PRFetch's stops, as bash's `pr_fetch base-union` named them.
	unionWho = "base-union"
	// unionCrossKey is the field of gh pr view's answer that says the PR's branch is in a fork.
	unionCrossKey = "isCrossRepository"
	// unionHeads starts the branch's ref on origin.
	unionHeads = "refs/heads/"
	// unionSpace is [[:space:]], where the first word of ls-remote's answer ends.
	unionSpace = " \t\n\v\f\r"
)

// UnionDeps are what Union reads through: Fetch's Repo runs every git call and Fetch's Host the gh
// read, both under Fetch's Stop (PRFetchDeps says how each is bounded), Store makes UnionTree's temp
// folder and IsList is the list-file test (listfile.Is, from cmd/swarm).
type UnionDeps struct {
	Fetch  PRFetchDeps
	Store  iface.Store
	IsList func(path string) bool
}

// UnionArgs are base_union's: Repo is <owner/repo>, N the PR's number, Head the head it must have,
// Base the base branch merged in and Branch the PR's branch on origin. ID keeps this run's refs from
// another's. FetchWait bounds the fetch, the ls-remote and the push, each in full, and FetchSpec is
// that wait as given (DROPPED_FETCH_WAIT): a fixed wait, never a deadline, as the push's bound is set
// before the signed commit, which may take UnionSignWait. Moved is the seconds the gh read and the
// fetch's GitHub lookup have (BASE_MOVED_WAIT). Trailers are the brief's (brief_trailers).
type UnionArgs struct {
	Repo, N, Head, Base, Branch, ID string
	FetchWait                       time.Duration
	FetchSpec                       string
	Moved                           int
	Trailers                        string
}

// UnionResult is the merge Union pushed and the list files it resolved, in git's order.
type UnionResult struct {
	Commit string
	Files  []string
}

// Union is base_union. It needs a.Branch, git at UnionGitMin or newer, and gh saying the PR's branch is
// in a.Repo itself (isCrossRepository false): a fork's PR is never pushed to, though origin may have a
// branch of the same name at the same commit. It fetches as dropped_lines does (PRFetch), and origin's
// a.Branch must be a.Head (git ls-remote), so a push since stops it. UnionTree merges the fetched base
// into a.Head, resolving each list file with UnionHunks, and UnionCommit signs that tree as a merge with
// the brief's trailers and pushes it to a.Branch with a plain push. Otherwise its error is why on one
// line, in base_union's words, and nothing was pushed, unless the push ran past its wait, which the
// error says. The refs PRFetch made go on every return.
func Union(d UnionDeps, a UnionArgs) (UnionResult, error) {
	if a.Branch == "" {
		return UnionResult{}, errors.New("merge does not know the PR's branch")
	}
	if ver, ok := RemergeGit(d.Fetch.Repo, UnionGitMin); !ok {
		if ver == "" {
			ver = RemergeUnknown // ${ver:-of unknown version}
		}
		return UnionResult{}, fmt.Errorf("git %s is below %s, the first with merge-tree --write-tree", ver, UnionGitMin)
	}
	if err := unionOwnBranch(d.Fetch, a); err != nil {
		return UnionResult{}, err
	}
	f, err := PRFetch(d.Fetch, PRFetchArgs{Who: unionWho, Repo: a.Repo, N: a.N, Head: a.Head, Base: a.Base, ID: a.ID,
		Fetch: func() time.Duration { return a.FetchWait }, FetchSpec: a.FetchSpec, Moved: a.Moved})
	if err != nil {
		return UnionResult{}, err
	}
	defer DropRefs(d.Fetch.Drop, f.Dir, f.Ref)
	if err := unionBranchAt(d.Fetch.Repo, f.Dir, a); err != nil {
		return UnionResult{}, err
	}
	tree, err := UnionTree(d.Fetch.Repo, d.Store, UnionTreeCall{Dir: f.Dir, Head: a.Head, Tip: f.Tip, Base: a.Base,
		IsList: d.IsList, Resolve: UnionHunks})
	if err != nil {
		return UnionResult{}, err
	}
	commit, err := UnionCommit(d.Fetch.Repo, UnionCommitCall{Dir: f.Dir, Tree: tree.Tree, Head: a.Head, Tip: f.Tip,
		Message: unionMessage(a.Base, a.Branch, tree.Files), Trailers: a.Trailers,
		SignWait: UnionSignWait, PushWait: a.FetchWait, Branch: a.Branch})
	if err != nil {
		return UnionResult{}, err
	}
	return UnionResult{Commit: commit, Files: tree.Files}, nil
}

// unionOwnBranch asks gh, once within a.Moved seconds (at least one, as within runs it), whether PR
// a.N's branch is in a fork. Only a JSON object whose isCrossRepository is false passes; true is a
// fork's PR, and any other answer, or a gh that fails, cannot say.
func unionOwnBranch(d PRFetchDeps, a UnionArgs) error {
	stop := d.Stop
	if stop == nil {
		stop = context.Background()
	}
	ctx, cancel := context.WithTimeout(stop, time.Duration(max(a.Moved, 1))*time.Second)
	defer cancel()
	got := d.Host.Run(ctx, "pr", "view", a.N, "--repo", a.Repo, "--json", unionCrossKey)
	var answer map[string]any
	if got.Exit != 0 || json.Unmarshal(got.Stdout, &answer) != nil {
		return unionCannotSay(a.Repo)
	}
	cross, ok := answer[unionCrossKey].(bool)
	switch {
	case !ok:
		return unionCannotSay(a.Repo)
	case cross:
		return fmt.Errorf("the PR's branch is in a fork, not %s, so merge does not push to it", a.Repo)
	}
	return nil
}

// unionCannotSay is the stop for a gh read that does not say where the PR's branch is.
func unionCannotSay(repo string) error {
	return fmt.Errorf("gh cannot say whether the PR's branch is in %s", repo)
}

// unionBranchAt reads origin's a.Branch with git ls-remote in dir, within a.FetchWait, and stops
// unless its first word is a.Head: origin has no such branch, or it moved.
func unionBranchAt(repo iface.Repo, dir string, a UnionArgs) error {
	got, err := repo.Run(iface.GitCall{Dir: dir, Bound: a.FetchWait, Args: []string{"ls-remote", "origin", unionHeads + a.Branch}})
	switch {
	case err != nil:
		return fmt.Errorf("git cannot read %s on origin: %v", a.Branch, err)
	case got.TimedOut:
		return fmt.Errorf("git did not read %s on origin within %ss", a.Branch, a.FetchSpec)
	case got.Code != 0:
		return fmt.Errorf("git cannot read %s on origin: %s", a.Branch, unionCommitLastLine(got.Stdout+got.Stderr))
	}
	out := prFetchSubst(got.Stdout)
	if out == "" {
		return fmt.Errorf("origin has no branch %s", a.Branch)
	}
	at := out
	if i := strings.IndexAny(out, unionSpace); i >= 0 {
		at = out[:i] // ${out%%[[:space:]]*}
	}
	if at != a.Head {
		return fmt.Errorf("origin's %s is at %s, not %s: the branch moved", a.Branch, droppedShort(out), droppedShort(a.Head))
	}
	return nil
}

// unionMessage is the merge commit's message before the trailers.
func unionMessage(base, branch string, files []string) string {
	return "Merge " + base + " into " + branch + ", keeping both sides of " + strings.Join(files, ", ") + "\n\n" +
		"GitHub could not merge " + base + " in: it conflicted only in append-only list files, where both sides only added lines. " +
		"swarm.sh merge kept both sides' lines, ours then theirs."
}
