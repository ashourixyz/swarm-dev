package merge

// basemoved.go is base_moved (bin/lib/merge.sh): whether a story PR's base gained commits its head lacks,
// which merge then merges in first. The binary's _base-moved entry runs it for bash's base_moved, and
// PullFirst is pull_first's sentence, which the _pull-first entry prints.

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"time"
)

// PullFirst is pull_first's sentence, its one copy: what each refusal after a base merge tells the
// builder, as GitHub's merge commit is on the PR's branch but not in the builder's worktree.
const PullFirst = "the builder pulls its branch (git pull --ff-only) before it pushes: GitHub's merge commit is not in its worktree"

// BaseMovedCall is one base_moved: the PR's repo, the head merge would merge, its base, the board's
// paths one a line (board_paths), the compare's bound and its words (BASE_MOVED_WAIT, as given), the
// seconds between the compare's reads (MERGE_READ_WAIT, as given), the project, and whether head is
// GitHub's merge of the base, which the builder's worktree lacks.
type BaseMovedCall struct {
	Repo, Head, Base, Board string
	Wait                    time.Duration
	Limit, ReadWait         string
	Project                 string
	Merged                  bool
}

// BaseMovedReads are what BaseMoved reads through: the behind mode's Deps (its Stdout and Context are
// BaseMoved's own), and git and gh for the board's repo, as OriginReads has them. Stop, when set, ends
// every read early (a signal the entry caught).
type BaseMovedReads struct {
	Gate   Deps
	Origin OriginReads
	Stop   context.Context
}

// BaseMoved is base_moved: the commits the base has that the head lacks, from the behind mode run
// in-process within c.Wait. It gives the count to merge in, or "" with nothing to merge in, or a
// refusal, word for word as base_moved gave merge_fail: a compare it cannot read, one that cannot list
// what the base gained (with base_moved's merge-in text), the compare past the wait, a count that is no
// whole number. A gain only on board paths is nothing to merge in when the PR is in the board's own repo,
// as OriginRepo names it with no memory of names, lowered on both sides; when that repo cannot be read,
// it refuses naming the read, with the merge-in text. With c.Merged set each refusal says to pull first.
func BaseMoved(c BaseMovedCall, r BaseMovedReads) (count, refusal string) {
	head := cutRunes(c.Head, shortSHA)
	why := "cannot tell whether " + c.Base + " moved past " + head + "'s CI"
	fix, tail := "merge origin/"+c.Base+" in, push, and merge the new head", ""
	if c.Merged {
		fix, tail = "pull the branch first (it holds GitHub's merge "+head+"), then "+fix, "; "+PullFirst
	}
	fix = "merge cannot go ahead until the head has " + c.Base + " in it, and then nothing is left to check: " + fix
	out, rc, cut := baseMovedCompare(c, r)
	switch {
	case rc == unlistedExit:
		return "", why + ": " + strings.TrimPrefix(out, "error ") + ": " + fix
	case cut:
		return "", why + ": the compare took over " + c.Limit + "s" + tail
	case rc != 0:
		return "", why + ": " + strings.TrimPrefix(out, "error ") + tail
	}
	n, _, listed := strings.Cut(out, "\n") // past the count, the paths off the board: any one is code
	if n == "" || strings.Trim(n, "0123456789") != "" {
		return "", why + ": " + out + tail
	}
	if strings.TrimLeft(n, "0") == "" {
		return "", ""
	}
	if listed {
		return n, ""
	}
	return baseMovedOwn(c, r, n, why, fix)
}

// baseMovedCompare is base_moved's `ci_gate behind`, run in-process within c.Wait: its stdout as a
// command substitution keeps it, its exit, and whether the wait cut it short, as within's 142 said.
func baseMovedCompare(c BaseMovedCall, r BaseMovedReads) (string, int, bool) {
	stop := r.Stop
	if stop == nil {
		stop = context.Background()
	}
	ctx, cancel := context.WithTimeout(stop, c.Wait)
	defer cancel()
	var out bytes.Buffer
	d := r.Gate
	d.Stdout, d.Context = &out, ctx
	rc := CIGate(d, []string{"behind", c.Repo, c.Head, c.Base, c.Board, c.ReadWait})
	cut := rc != 0 && errors.Is(ctx.Err(), context.DeadlineExceeded)
	return originSubst(out.String()), rc, cut
}

// baseMovedOwn is base_moved's own-repo check on a gain of n commits only on board paths: those paths
// are the board's repo's alone, as in another repo a stories/ file is code. It gives n to merge in when
// c.Repo is not the board's repo, nothing when it is, and a refusal when that repo cannot be read.
func baseMovedOwn(c BaseMovedCall, r BaseMovedReads, n, why, fix string) (string, string) {
	why += ": its " + n + " commits change only board paths, and"
	o := r.Origin
	o.Stop = r.Stop
	// base_moved keeps no name and reads none: every merge asks gh.
	o.Kept, o.Keep = func(string) string { return "" }, func(string, string) {}
	own, cause := OriginRepo(o, c.Project, c.Wait)
	if cause != nil {
		return "", why + " " + baseMovedCause(cause, c) + ": " + fix
	}
	if prHLDLower(c.Repo) == own {
		return "", ""
	}
	return n, ""
}

// baseMovedCause is the cause's words as base_moved gave them, between its why and its fix.
func baseMovedCause(cause *OriginCause, c BaseMovedCall) string {
	switch cause.Kind {
	case OriginNoAnswer:
		return "gh did not say within " + c.Limit + "s which GitHub repo the board's origin is"
	case OriginFailed:
		return "gh repo view failed (" + cause.Last + ")"
	case OriginNoName:
		return "gh repo view named no GitHub repo"
	}
	return c.Project + ", the board's repo, has no origin"
}
