package main

import (
	"context"
	"slices"

	"github.com/redscaresu/swarm-dev/internal/adapter/gh"
	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/tidy"
)

// tidyOriginFlag is the one argument of the form that deletes ended board and release branches on
// origin. The user or the lead types it; the drive's tidy never holds it (internal/drive's KindTidy).
const tidyOriginFlag = "--delete-origin"

// Why the form refuses to run.
const (
	tidyOriginDieArgs  = "tidy: " + tidyOriginFlag + " takes nothing before or after it (swarm.sh tidy " + tidyOriginFlag + ")"
	tidyOriginDieAgent = "tidy: an agent's session deletes no branch on origin (" + leadCmdEnvAgent + " or " + leadCmdEnvGhCaller + " is set)"
)

// tidyOriginAsked reports whether args hold the flag anywhere, so `tidy --yes --delete-origin` is
// refused here and never runs as tidy --yes.
func tidyOriginAsked(args []string) bool { return slices.Contains(args, tidyOriginFlag) }

// tidyOriginForm is `tidy --delete-origin`: tidy.DeleteOrigin over git and gh, each call in a process
// group of its own under board-pr's bound for a call that reaches origin or GitHub. It dies with exit 1,
// before any git or gh call, on any other argument and in an agent's session, and dies the same way on
// DeleteOrigin's error. It exits 1 too when a branch could not be settled. A TERM, HUP or INT stops the
// run and exits 128 plus its number (refsStopped). It needs no herdr and makes no herdr call.
func tidyOriginForm(c *call, args []string) int {
	if len(args) != 1 {
		return c.die(1, tidyOriginDieArgs)
	}
	if c.frame.env[leadCmdEnvAgent] != "" || c.frame.env[leadCmdEnvGhCaller] != "" {
		return c.die(1, tidyOriginDieAgent)
	}
	return refsStopped(func(stop context.Context) int {
		settled, err := tidy.DeleteOrigin(stop, tidy.OriginDeps{
			Repo: git.Repo{Group: true, Stop: stop}, CodeHost: gh.Host{Group: true}, Project: c.frame.project,
			Bases: c.frame.setting(tidyBasesKey), Bound: boardPRNetBound, Out: c.stdout,
		})
		if err != nil {
			return c.die(1, err.Error())
		}
		if !settled {
			return 1
		}
		return 0
	})
}
