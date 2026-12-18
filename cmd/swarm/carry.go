package main

import (
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/merge"
)

// carryArgs is how many arguments _review-carry takes: <repo-dir> <base tip> <reviewed> <head>.
const carryArgs = 4

// carryUsage starts the line a run with the wrong arguments dies with.
const carryUsage = "_review-carry takes <repo-dir> <base tip> <reviewed head> <new head>, each head a full 40-character SHA"

// carryNotSame is _review-carry's exit when the PR's own diff is not the same on both heads, with why
// on stdout. A run that cannot tell dies with exitUsage, so bash never reads a failed read as an answer.
const carryNotSame = 1

// carryGitBound is the longest one git call of _review-carry may run, as long as one of the
// dropped-lines check's.
const carryGitBound = 120 * time.Second

// carrySHALen is how long a full commit SHA is, in hex digits.
const carrySHALen = 40

// carryShort is how many characters of a head a stop names.
const carryShort = 7

// carryDiffArgs are diff-tree's arguments before the two commits: every changed path with its modes and
// blob SHAs, NUL-ended and unquoted, no rename paired up, and a submodule pointer shown whatever
// diff.ignoreSubmodules or a .gitmodules ignore says, as the lead's force-push check reads it.
var carryDiffArgs = []string{"diff-tree", "-r", "-z", "--no-renames", "--ignore-submodules=none"}

func init() {
	// No bash runs it now: base_merges_only's entry, _base-merges-only, makes the same compare in-process.
	register("_review-carry", entry{needsFrame: true, run: func(c *call) int { return reviewCarry(c, git.Repo{}) }})
}

// reviewCarry is the _review-carry entry, `<repo-dir> <base tip> <reviewed> <head>`, run once a walk has
// found that each commit after <reviewed> merges the base in. base_merges_only ran it so; its entry,
// _base-merges-only, now makes the same reads in-process (internal/merge's MergesOnly), in the same
// words. For each head it reads, in <repo-dir> through repo, the
// merge base with <base tip> and the head's own diff from there (carryDiffArgs), then asks
// merge.CarryReview whether a review of <reviewed> carries to <head>. It exits 0, printing nothing,
// when it does, and carryNotSame with why on one line of stdout when it does not. A wrong argument,
// a git call that fails or runs past carryGitBound, and a list that does not parse die with exitUsage.
func reviewCarry(c *call, repo iface.Repo) int {
	if len(c.args) != carryArgs {
		return c.die(exitUsage, carryUsage+", and was given "+strconv.Itoa(len(c.args))+" argument(s)")
	}
	dir, tip := c.args[0], c.args[1]
	if dir == "" {
		return c.die(exitUsage, carryUsage+", and was given an empty <repo-dir>")
	}
	for _, s := range c.args[1:] {
		if !fullSHA(s) {
			return c.die(exitUsage, carryUsage+", not '"+s+"'")
		}
	}
	var diffs [2][]merge.DiffEntry
	for i, head := range c.args[2:] {
		base, err := carryGit(repo, dir, "merge-base", tip, head)
		if err != "" {
			return c.die(exitUsage, "_review-carry: cannot find the merge base of "+head[:carryShort]+" with the base: "+err)
		}
		raw, err := carryGit(repo, dir, append(append([]string{}, carryDiffArgs...), strings.TrimSpace(base), head)...)
		if err != "" {
			return c.die(exitUsage, "_review-carry: cannot list "+head[:carryShort]+"'s own diff: "+err)
		}
		list, perr := merge.ParseDiffTree(raw)
		if perr != nil {
			return c.die(exitUsage, "_review-carry: "+perr.Error())
		}
		diffs[i] = list
	}
	if ok, why := merge.CarryReview(diffs[0], diffs[1]); !ok {
		if _, err := io.WriteString(c.stdout, why+"\n"); err != nil {
			return c.die(exitUsage, "_review-carry: cannot print why: "+err.Error())
		}
		return carryNotSame
	}
	return 0
}

// carryGit runs git -C <dir> with args, bounded by carryGitBound, and gives its stdout, or empty stdout
// and why it failed on one line: git did not start, ran past the bound, or exited non-zero (its
// stderr's first line).
func carryGit(repo iface.Repo, dir string, args ...string) (stdout, why string) {
	got, err := repo.Run(iface.GitCall{Dir: dir, Bound: carryGitBound, Args: args})
	switch {
	case err != nil:
		return "", "git did not start: " + droppedBreaks.Replace(err.Error())
	case got.TimedOut:
		return "", "git did not finish within " + strconv.Itoa(int(carryGitBound/time.Second)) + " s"
	case got.Code != 0:
		line, _, _ := strings.Cut(strings.TrimSpace(got.Stderr), "\n")
		return "", "git exited " + strconv.Itoa(got.Code) + ": " + strings.TrimSpace(line)
	}
	return got.Stdout, ""
}

// fullSHA reports whether s is a full commit SHA in lower-case hex.
func fullSHA(s string) bool {
	if len(s) != carrySHALen {
		return false
	}
	for _, r := range s {
		if (r < '0' || r > '9') && (r < 'a' || r > 'f') {
			return false
		}
	}
	return true
}
