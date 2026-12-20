package boardpr

import (
	"bytes"
	"context"
	"io"
	"regexp"
	"strconv"
	"time"

	"github.com/redscaresu/swarm-dev/internal/base"
	"github.com/redscaresu/swarm-dev/internal/boardstate"
	"github.com/redscaresu/swarm-dev/internal/epicguard"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// Deps is what each board-pr step is handed. Git runs through Repo and gh through CodeHost, each call
// under NetBound when it reaches origin or GitHub and LocalBound when it stays on this machine. The rest is the frame's: the project, whether the board is in its
// repo, the board's path in the repo (BoardRel, with its trailing slash, empty for a board at the
// root) and its paths there (BoardPaths, for a board at the root), and base_branches for the base
// read. Stderr takes what bash let through to the terminal from a call that went on; a call that
// stops the step carries its own in the Refusal or Bare it returns. The rest is for Open alone: hld's
// Grants, the lead_epics, repos_dir and sign_commits settings, and Trailers, which gives the lines that
// close the commit's message (empty for none).
type Deps struct {
	Repo         iface.Repo
	CodeHost     iface.CodeHost
	Store        iface.Store
	NetBound     time.Duration
	LocalBound   time.Duration
	Project      string
	BoardInRepo  bool
	BoardRel     string
	BoardPaths   []string
	BaseBranches string
	Stderr       io.Writer
	Grants       epicguard.Grants
	LeadEpics    bool
	ReposDir     string
	SignCommits  bool
	Trailers     func() string
}

// Refusal is a step's die: Text is die's text past "swarm: ", whose first line main's board-pr:<step>
// event line keeps, and Stderr the failing call's stderr, which the entry writes first, as bash let
// it through ahead of the die line.
type Refusal struct {
	Text   string
	Stderr string
}

func (r Refusal) Error() string { return r.Text }

// Bare is a step that stopped as set -e stops bash: Stderr is all the failing call wrote there, and
// Code the exit it ends with. There is no die line, so main's event line keeps no reason.
type Bare struct {
	Stderr string
	Code   int
}

func (b Bare) Error() string { return "exit " + strconv.Itoa(b.Code) }

// The exits within (bin/lib/merge.sh) gives a call that did not end on its own: 127 for one that did
// not start, 142 for one killed at its bound, and 128+N for one signal N killed.
const (
	depsNoStart = 127
	depsCut     = 142
	depsSignal  = 128
)

// depsNamePattern is the name rule: a-z and 0-9, with - after the first.
const depsNamePattern = `^[a-z0-9][a-z0-9-]*$`

var depsName = regexp.MustCompile(depsNamePattern)

// A board PR's worktree is <repo>-wt/_board-<name>, a path no story slug makes, on branch board/<name>.
const (
	depsTreePrefix   = "_board-"
	depsBranchPrefix = "board/"
)

// checkName refuses, in bash's order, a name the rule above does not take, then a board outside the
// project's repo, where a board PR could not hold it.
func (d Deps) checkName(name string) error {
	if !depsName.MatchString(name) {
		return Refusal{Text: "board-pr: '" + name + "' is not a name (a-z, 0-9 and -)"}
	}
	if !d.BoardInRepo {
		return Refusal{Text: "board-pr: the board is not in the project's repo"}
	}
	return nil
}

// worktree is board PR name's worktree, beside the project as worktree_for puts it.
func (d Deps) worktree(name string) string {
	return boardstate.WorktreeFor(d.Project, depsTreePrefix+name)
}

// branchOf is board PR name's branch.
func branchOf(name string) string { return depsBranchPrefix + name }

// pickBase is base_for: the project's base branch, fetched to origin/<branch> (base.Pick), and what git
// wrote on the way, which bash let through to the terminal. With an error, said ends in the die line the
// _base entry printed.
func (d Deps) pickBase() (branch, said string, err error) {
	var out bytes.Buffer
	branch, err = base.Pick(base.Input{Repo: d.Repo, Dir: d.Project, Branches: d.BaseBranches, Stdout: &out, Stderr: &out})
	if err != nil {
		return "", out.String() + startDiePrefix + err.Error() + "\n", err
	}
	return branch, out.String(), nil
}

// git runs git -C dir args, killed once bound passes, as within <bound> git -C <dir> <args> ran it.
// Its Code is within's exit: git's own, depsSignal+N for a git signal N killed, depsCut for one cut
// at bound and depsNoStart for one that did not start, with no output, as within printed none.
func (d Deps) git(bound time.Duration, dir string, args ...string) iface.GitResult {
	got, err := d.Repo.Run(iface.GitCall{Dir: dir, Bound: bound, Args: args})
	switch {
	case err != nil:
		return iface.GitResult{Code: depsNoStart}
	case got.TimedOut:
		got.Code = depsCut
	case got.Code < 0:
		got.Code = depsSignal - got.Code
	}
	return got
}

// gh runs gh args, killed once bound passes, as within <bound> gh <args> ran it. Its Exit is within's
// exit, as git's Code is: gh's own, or depsNoStart, depsCut or depsSignal+N.
func (d Deps) gh(bound time.Duration, args ...string) iface.GhResult {
	ctx, cancel := context.WithTimeout(context.Background(), bound)
	defer cancel()
	got := d.CodeHost.Run(ctx, args...)
	switch {
	case got.NoStart != nil:
		got.Exit = depsNoStart
	case got.CutShort:
		got.Exit = depsCut
	case got.Signal != 0:
		got.Exit = depsSignal + got.Signal
	}
	return got
}
