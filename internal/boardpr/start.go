package boardpr

import (
	"bytes"
	"io"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/base"
)

// startFrom is where a board PR starts from: origin's copy of the base, as base.Pick fetched it.
const startFrom = "origin/"

// startDiePrefix is what the _base entry's die put before Pick's text, which bash's base read let
// through to the terminal.
const startDiePrefix = "swarm: "

// The exits show-ref --verify and ls-remote --exit-code give for a ref that is not there.
const (
	startNoRef    = 1
	startNoRemote = 2
)

// Start is board_pr start: it makes board PR name's worktree, <repo>-wt/_board-<name>, on a new branch
// board/<name> from origin/<base>, and gives its path. In bash's order it refuses a name the rule does
// not take, a board outside the repo, a path that resolves into the main checkout (through a symlink
// or ..), a path that is there (a dangling symlink too), a branch board/<name> here, and one on
// origin. It reads the base as base_for did, a failure there stopping it as set -e stopped bash (a
// Bare), then adds the worktree, git's stdout and stderr going to Stderr. A branch here or on origin
// that git cannot answer for stops it too ("cannot tell"), so it never starts from a guess.
func (d Deps) Start(name string) (string, error) {
	if err := d.checkName(name); err != nil {
		return "", err
	}
	wt, b := d.worktree(name), branchOf(name)
	if real := d.startReal(wt); real == d.Project || strings.HasPrefix(real, d.Project+"/") {
		return "", Refusal{Text: "board-pr: " + wt + " resolves to " + real + ", in the main checkout"}
	}
	if _, err := d.Store.Lstat(wt); err == nil {
		return "", Refusal{Text: "board-pr: " + wt + " exists"}
	}
	if err := d.startLocal(b); err != nil {
		return "", err
	}
	if err := d.startOrigin(name, b); err != nil {
		return "", err
	}
	var out bytes.Buffer
	branch, err := base.Pick(base.Input{Repo: d.Repo, Dir: d.Project, Branches: d.BaseBranches, Stdout: &out, Stderr: &out})
	if err != nil {
		return "", Bare{Stderr: out.String() + startDiePrefix + err.Error() + "\n", Code: 1}
	}
	_, _ = io.WriteString(d.Stderr, out.String())
	got := d.git(d.LocalBound, d.Project, "worktree", "add", "-q", "-b", b, wt, startFrom+branch)
	if got.Code != 0 {
		return "", Refusal{Text: "board-pr: git worktree add failed for " + wt + " from " + startFrom + branch,
			Stderr: got.Stdout + got.Stderr}
	}
	_, _ = io.WriteString(d.Stderr, got.Stdout+got.Stderr)
	return wt, nil
}

// startReal is wt with its folder resolved through every symlink and .., when that folder is there:
// `cd <folder> && pwd -P`, then wt's last part. A folder that cannot be resolved gives "", as bash's
// failed cd left it.
func (d Deps) startReal(wt string) string {
	i := strings.LastIndexByte(wt, '/')
	dir, last := wt[:i], wt[i:]
	if fi, err := d.Store.Stat(dir); err != nil || !fi.IsDir() {
		return wt
	}
	real, _ := d.Store.RealPath(dir)
	return real + last
}

// startLocal is local_has' refusal: the branch b here, or show-ref failing any other way than "no
// such ref". show-ref's stderr went to the terminal either way.
func (d Deps) startLocal(b string) error {
	got := d.git(d.LocalBound, d.Project, "show-ref", "-q", "--verify", "refs/heads/"+b)
	switch got.Code {
	case 0:
		return Refusal{Text: "board-pr: the branch " + b + " exists", Stderr: got.Stderr}
	case startNoRef:
		_, _ = io.WriteString(d.Stderr, got.Stderr)
		return nil
	}
	return Refusal{Text: "board-pr: cannot tell whether " + b + " is here", Stderr: got.Stderr}
}

// startOrigin is origin_has' refusal: origin has b (ls-remote --exit-code exits 0), or ls-remote ends
// any other way than its exit 2, "no such ref", so whether it has b is unknown. Its output is dropped,
// as bash sent both streams to /dev/null.
func (d Deps) startOrigin(name, b string) error {
	switch d.git(d.NetBound, d.Project, "ls-remote", "--exit-code", "origin", "refs/heads/"+b).Code {
	case 0:
		return Refusal{Text: "board-pr: origin has " + b + "; run swarm.sh board-pr done " + name + ", or delete it there"}
	case startNoRemote:
		return nil
	}
	return Refusal{Text: "board-pr: cannot tell whether origin has " + b}
}
