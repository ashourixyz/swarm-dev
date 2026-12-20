package main

import (
	"github.com/redscaresu/swarm-dev/internal/adapter/gh"
	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/epicguard"
)

// This file builds the epic guard's two readers over the real git and gh, for the binary's forms of
// bash's epic_unticketed and stage_gate (reader_epicguard.go).

// epicReaderBoard is board-pr open's reader, over its worktree wt, the base branch and the changes
// since it (internal/boardpr's Changes). git runs in wt, and the call's store reads wt's files. open
// builds its own in the binary (internal/boardpr's Checks), so no bash hands these over any more.
func epicReaderBoard(c *call, wt, base, changes string) epicguard.BoardPRReader {
	return epicguard.BoardPRReader{Repo: git.Repo{}, Store: c.store, Worktree: wt, BaseBranch: base, Changes: changes}
}

// epicReaderMerge is bash's merge_read for merge, over pr: the PR as merge_pr's locals hold it (repo,
// n, base, head and only) and the waits, every field but the adapters and the project. gh reads the
// PR, and git fetches the base into the frame's project, PROJECT_DIR, as merge_read ref does.
func epicReaderMerge(c *call, pr epicguard.MergeReader) *epicguard.MergeReader {
	pr.Host, pr.Repo, pr.ProjectDir = gh.Host{}, git.Repo{}, c.frame.project
	return &pr
}
