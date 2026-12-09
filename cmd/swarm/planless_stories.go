package main

import (
	"io"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/boardpr"
)

// planlessStoriesArgs is how many arguments _planless-stories takes:
// <worktree> <board rel> <swarm dir> <scope epic|->.
const planlessStoriesArgs = 4

func init() {
	// bash's board_pr open (bin/lib/lifecycle.sh) runs it.
	register("_planless-stories", entry{run: planlessStories})
}

// planlessStories is the _planless-stories entry, which bash runs as
// `binary_run _planless-stories <worktree> <board rel> <swarm dir> <scope epic|->` with the board
// PR's git diff --name-status lines on stdin. For each story file the PR adds (boardpr.AddedStories)
// that is a plain code story (boardpr.NeedsPlan) and that no plan wrote, it prints boardpr.Warning on
// stderr. A plan wrote a story when the PR is the scope-<epic> plan PR of the story's epic:
// (boardpr.InScope; bash passes - for any other PR, which no epic: cleans to), or when
// <swarm dir>/<epic>/lead.json names its slug. A story file it cannot read gets boardpr.Unreadable.
// It only warns: it exits 0 whatever it finds. With any other number of arguments, or stdin it
// cannot read, it exits exitUsage with one line.
func planlessStories(c *call) int {
	if len(c.args) != planlessStoriesArgs {
		return c.die(exitUsage, "_planless-stories takes <worktree> <board rel> <swarm dir> <scope epic|->, and was given "+
			strconv.Itoa(len(c.args))+" argument(s)")
	}
	wt, rel, swarm, scope := c.args[0], c.args[1], c.args[2], c.args[3]
	changes, err := io.ReadAll(c.stdin)
	if err != nil {
		return c.die(exitUsage, "cannot read the board PR's changes: "+err.Error())
	}
	var lines []string
	for _, f := range boardpr.AddedStories(changes, rel) {
		story, err := c.store.ReadFile(filepath.Join(wt, f))
		if err != nil {
			lines = append(lines, boardpr.Unreadable(f))
			continue
		}
		if !boardpr.NeedsPlan(story) {
			continue
		}
		slug, epic := boardpr.Slug(f), boardpr.Epic(story)
		if boardpr.InScope(epic, scope) {
			continue
		}
		// A plan with no lead.json, or one that cannot be read, names no story.
		if p, ok := boardpr.LeadPath(swarm, epic); ok {
			if lead, err := c.store.ReadFile(p); err == nil && boardpr.Named(slug, lead) {
				continue
			}
		}
		lines = append(lines, boardpr.Warning(slug))
	}
	if len(lines) > 0 {
		// A warning that fails to print cannot change the open: the warning never refuses it.
		_, _ = io.WriteString(c.stderr, strings.Join(lines, "\n")+"\n")
	}
	return 0
}
