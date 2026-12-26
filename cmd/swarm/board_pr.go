package main

// board_pr.go is swarm.sh board-pr, the lead's board edits each in a worktree of its own: its entry, and
// boardPRDeps, the one place internal/boardpr's Deps is built. bash's board_pr (bin/lib/lifecycle.sh)
// runs the entry for finish's and drop's board PR.

import (
	"context"
	"errors"
	"io"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/gh"
	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/boardpr"
)

// boardPRUsage is the usage line for a step that is none of the three.
const boardPRUsage = `usage: swarm.sh board-pr start <name> | open <name> "<title>" <body-file> | done <name>`

// The steps, and how many arguments open takes, itself included.
const (
	boardPRStart    = "start"
	boardPROpen     = "open"
	boardPRDone     = "done"
	boardPROpenArgs = 4
)

// boardPRFailed is the exit of a step that refuses.
const boardPRFailed = 1

// boardPRNetVar and boardPRLocalVar set the bound, in seconds, of each git and gh call of a step: the
// first is for one that reaches origin or GitHub, the second for every local git call.
const (
	boardPRNetVar   = "SWARM_BOARD_PR_WAIT"
	boardPRLocalVar = "SWARM_BOARD_PR_LOCAL_WAIT"
	// The bounds with neither set. The local one is longer, since a kill mid-write can leave index.lock,
	// and a signer may wait on the user.
	boardPRNetBound   = 60 * time.Second
	boardPRLocalBound = 600 * time.Second
)

// boardPRName is the entry's name, which the lead file's warning names.
const boardPRName = "board-pr"

func init() {
	register(boardPRName, entry{needsFrame: true, run: boardPR})
}

// boardPR is `board-pr start|open|done <name> ...`: boardpr's Start, Open or Done over the frame, in
// bash's order: the step, then what the step itself checks, the name first. Between the two it refuses a
// superseded lead with the superseded: line (boardPRSuperseded). start prints the worktree's
// path, open the PR's URL and done what it removed. A refusal prints the failing call's stderr, then its
// die line, which main's board-pr:<step> event keeps, and exits boardPRFailed. A call whose failure has
// no message of its own gives its stderr and its exit, with no die line. A TERM, HUP or INT kills the git
// or gh call under way and every later one, and exits 128 plus its number (refsStopped).
func boardPR(c *call) int {
	step, name := tellArg(c.args, 0), tellArg(c.args, 1)
	if step != boardPRStart && step != boardPROpen && step != boardPRDone {
		return c.die(boardPRFailed, boardPRUsage)
	}
	if line := boardPRSuperseded(c); line != "" {
		return c.die(boardPRFailed, line)
	}
	return refsStopped(func(stop context.Context) int {
		d, err := boardPRDeps(c, stop)
		if err != nil {
			return c.die(exitUsage, "board-pr: "+err.Error())
		}
		out := ""
		switch step {
		case boardPRStart:
			out, err = d.Start(name)
		case boardPROpen:
			// With any other number of arguments Open gets no title, which it refuses with its usage.
			title, body := "", ""
			if len(c.args) == boardPROpenArgs {
				title, body = c.args[2], c.args[3]
			}
			out, err = d.Open(name, title, body)
		case boardPRDone:
			out, err = d.Done(name)
		}
		return boardPREnd(c, out, err)
	})
}

// boardPRSuperseded is the superseded: line when this session's lead was superseded, else "": next's
// check (nextLeadSuperseded), which board-pr, and finish and drop (finishSuperseded), make before
// boardPRDeps, so a superseded lead starts no board worktree and opens no board PR.
func boardPRSuperseded(c *call) string {
	return nextLeadSuperseded(c, boardPRName, nextLeadPs(c))
}

// boardPREnd prints what a step gave, out on a line of its own on stdout, and ends on err.
func boardPREnd(c *call, out string, err error) int {
	if out = strings.TrimSuffix(out, "\n"); out != "" {
		_, _ = io.WriteString(c.stdout, out+"\n")
	}
	var refusal boardpr.Refusal
	var bare boardpr.Bare
	switch {
	case err == nil:
		return 0
	case errors.As(err, &refusal):
		_, _ = io.WriteString(c.stderr, refusal.Stderr)
		return c.die(boardPRFailed, refusal.Text)
	case errors.As(err, &bare):
		_, _ = io.WriteString(c.stderr, bare.Stderr)
		return bare.Code
	}
	return c.die(boardPRFailed, "board-pr: "+err.Error())
}

// boardPRDeps is what each step of board-pr runs on: git and gh, each call in a process group of its own
// that its bound kills whole, and that stop's end kills too; the frame's store, project, board and
// settings; the epic guard's grants; and the brief's trailers, read when open asks for them. It fails on
// a frame field binary_run did not set.
func boardPRDeps(c *call, stop context.Context) (boardpr.Deps, error) {
	f := c.frame
	paths, err := f.boardPaths()
	if err != nil {
		return boardpr.Deps{}, err
	}
	brief, err := f.projectBrief()
	if err != nil {
		return boardpr.Deps{}, err
	}
	return boardpr.Deps{
		Repo:         git.Repo{Group: true, Stop: stop},
		CodeHost:     watchHost{host: gh.Host{Group: true}, ctx: stop},
		Store:        c.store,
		NetBound:     pullBoardBound(boardPRNetVar, boardPRNetBound),
		LocalBound:   pullBoardBound(boardPRLocalVar, boardPRLocalBound),
		Project:      f.project,
		BoardInRepo:  f.boardInRepo,
		BoardRel:     f.boardRel,
		BoardPaths:   paths,
		BaseBranches: f.setting(baseBranchesKey),
		Stderr:       c.stderr,
		Grants:       readerEpicguardGrants,
		LeadEpics:    readerEpicguardLead(c),
		ReposDir:     f.setting(reposDirKey),
		SignCommits:  f.setting(briefSignKey) == boardPRSign,
		Trailers:     func() string { return strings.TrimRight(briefTrailersText(c, brief), "\n") },
	}, nil
}

// boardPRSign is sign_commits' one value that signs a commit.
const boardPRSign = "true"
