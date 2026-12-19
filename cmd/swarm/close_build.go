package main

// This file holds newCloseBuilds, closeagent.Builds over the adapters and the frame, and the
// _clear-build form (runClearBuild), clear_build for board.sh's merged_build and reconcile. Neither is
// registered: an entry with no marker fails TestTableMatchesMarkers, so close-switch registers
// _clear-build beside its marker and passes newCloseBuilds to the close entries.

import (
	"bytes"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/gh"
	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/herdr"
	"github.com/redscaresu/swarm-dev/internal/base"
	"github.com/redscaresu/swarm-dev/internal/boardstate"
	"github.com/redscaresu/swarm-dev/internal/clearbuild"
	"github.com/redscaresu/swarm-dev/internal/closeagent"
	"github.com/redscaresu/swarm-dev/internal/closebuild"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/unpushed"
)

// The _clear-build form, the arm Resolve reads the story's repo through, and the lines they print.
const (
	closeBuildName       = "_clear-build"
	closeBuildArgs       = 3 // <slug> <why> <prs>
	closeBuildFmGone     = "_fm-gone"
	closeBuildRepoKey    = "repo"
	closeBuildStories    = "/stories/"
	closeBuildItem       = ".md"
	closeBuildDied       = 1 // die()'s exit
	closeBuildHerdrBound = 10 * time.Second
	// closeBuildNothing is clear_build's line for a repo that is not found (bin/lib/lifecycle.sh).
	closeBuildNothing = "swarm: %s: %s; nothing cleared\n"
)

// newCloseBuilds is closeagent.Builds over the frame and the adapters. Resolve is closeBuildResolve.
// Failed and Impossible are internal/closebuild's, over the board, repos_dir, .swarm/state, the frame's
// AGENT_NAME_MAX and AGENT_KINDS, and herdr's agent list within closeBuildHerdrBound. Unpushed is
// internal/unpushed's, each git call in a group of its own. Clear is internal/clearbuild's, its board
// state written under the item's lock (stateLock), as state_set wrote it.
func newCloseBuilds(c *call) closeagent.Builds {
	d := closebuild.Deps{
		FM:       frontmatter.Reader{Store: c.store, Board: c.frame.board, ProjectDir: c.frame.project},
		ReposDir: c.frame.setting(reposDirKey),
		State:    c.frame.project + "/" + closeCutState,
		Kinds:    c.frame.agentKinds,
		List: func() []byte {
			out, _ := herdr.Runner{}.Agents(closeBuildHerdrBound) // whatever its exit, as agent_field reads it
			return out
		},
		Repo:   git.Repo{},
		Host:   gh.Host{Group: true},
		Stderr: c.stderr,
	}
	nameMax, nameErr := strconv.Atoi(c.frame.agentNameMax)
	d.NameMax = nameMax
	u := unpushed.Deps{Repo: git.Repo{Group: true}, Store: c.store, Bound: unpushed.GitBound, Stderr: c.stderr}
	return closeagent.Builds{
		Resolve: func(slug string) (string, string, error) { return closeBuildResolve(c, slug) },
		Failed: func(slug string, drop bool) (string, closeagent.FailedResult) {
			if nameErr != nil {
				_, _ = fmt.Fprintf(c.stderr, "swarm: %s: the frame's AGENT_NAME_MAX is %q, not a whole number, so this close counts no failed build and clears nothing\n", slug, c.frame.agentNameMax)
				return "", closeagent.FailedNone
			}
			prs, code := d.FailedBuild(slug, drop)
			return prs, closeBuildFound(code)
		},
		Impossible: d.ImpossibleRefused,
		Unpushed:   u.Unpushed,
		Clear: func(src, wt, slug, why, prs string, drop bool) error {
			b := clearbuild.Build{Slug: slug, Why: why, PRs: prs, Src: src, Worktree: wt, Drop: drop}
			return clearbuild.Clear(closeBuildClearDeps(c), b)
		},
	}
}

// closeBuildFound is FailedBuild's exit status as closeagent reads it.
func closeBuildFound(code int) closeagent.FailedResult {
	switch code {
	case closebuild.Failed:
		return closeagent.FailedBuild
	case closebuild.BuildMerging:
		return closeagent.FailedMerging
	}
	return closeagent.FailedNone
}

// closeBuildClearDeps is clearbuild's Deps: git and gh each in a group of their own, and the item writer
// under the item's lock, its holder file naming the caller's command, with no key check, as state_set
// has none.
func closeBuildClearDeps(c *call) clearbuild.Deps {
	wait, waitErr := stateLockWait()
	w := frontmatter.Writer{
		Reader: frontmatter.Reader{Store: c.store, Board: c.frame.board, ProjectDir: c.frame.project},
		Lock:   c.stateLock(waitErr),
		Wait:   wait,
	}
	return clearbuild.Deps{Repo: git.Repo{Group: true}, Host: gh.Host{Group: true}, Writer: w, Out: c.stdout, Err: c.stderr}
}

// closeBuildResolve is clear_build's `repo_dir "$(fm_gone <story> repo)"` and worktree_for: the repo
// fm_gone reads through the _fm-gone arm, its stdout cut of its newlines as $( ) cuts it, so a story a
// pull took off the board is read from git's copy; then base.RepoDir and boardstate.WorktreeFor. The
// error's text is repo_dir's line for a repo that is not found. An arm that fails (fm_gone's die, or a
// bash that cannot run) is an error too, its die already on stderr: bash's $( ) read that as an empty
// repo:, the project, and so would clear another repo's story there.
func closeBuildResolve(c *call, slug string) (src, wt string, err error) {
	var out bytes.Buffer
	item := c.frame.board + closeBuildStories + slug + closeBuildItem
	if code := c.swarm(&out, closeBuildFmGone, item, closeBuildRepoKey); code != 0 {
		return "", "", fmt.Errorf("the repo: of %s could not be read (%s exited %d)", item, closeBuildFmGone, code)
	}
	repo := strings.TrimRight(out.String(), "\n")
	src, err = base.RepoDir(c.store, c.frame.project, c.frame.setting(reposDirKey), repo)
	if err != nil {
		return "", "", err
	}
	return src, boardstate.WorktreeFor(src, slug), nil
}

// runClearBuild is `_clear-build <slug> <why> <prs>`, clear_build for merged_build and reconcile: Resolve,
// then Clear with no --drop. A repo that is not found prints clear_build's nothing cleared line and
// exits 0, as clear_build returned 0. A board-state write that fails dies with its die text, after the
// step's own error (stateCause), and exits 1. Any other number of arguments exits exitUsage.
func runClearBuild(c *call) int {
	if len(c.args) != closeBuildArgs {
		return c.die(exitUsage, closeBuildName+" takes <slug> <why> <prs>, and was given "+strconv.Itoa(len(c.args))+" argument(s)")
	}
	slug, why, prs := c.args[0], c.args[1], c.args[2]
	b := newCloseBuilds(c)
	src, wt, err := b.Resolve(slug)
	if err != nil {
		_, _ = fmt.Fprintf(c.stderr, closeBuildNothing, slug, err)
		return 0
	}
	if err := b.Clear(src, wt, slug, why, prs, false); err != nil {
		c.stateCause(stateSetName, err)
		return c.die(closeBuildDied, err.Error())
	}
	return 0
}
