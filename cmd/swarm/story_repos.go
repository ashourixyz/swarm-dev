package main

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/review"
	"github.com/redscaresu/swarm-dev/internal/touchesrows"
)

// storyReposUsage names _story-repos' arguments in its usage line.
const storyReposUsage = "_story-repos takes <story file>..."

// The exits of _story-repos beside exitUsage: a story names two repos or more, or a story file could
// not be read.
const (
	storyReposSpan   = 1
	storyReposFailed = 3
)

func init() {
	// board_pr open (bin/lib/lifecycle.sh) runs it over each story file the board PR adds or changes.
	register("_story-repos", entry{needsFrame: true, run: storyRepos})
}

// storyRepos is the _story-repos entry: for each story file named, the repos it names (review.Repos:
// its repo:, then each touches entry's, as touchesrows.Entries reads them against the project and the
// repos_dir setting). It prints review.SpanLine for each story that names two repos or more, one
// line each, and exits storyReposSpan; with none it prints nothing and exits 0. The slug is the
// file's name less .md. A file it cannot read stops it with one line and storyReposFailed.
func storyRepos(c *call) int {
	if len(c.args) == 0 {
		return c.die(exitUsage, storyReposUsage+", and was given none")
	}
	project := filepath.Base(c.frame.project)
	var lines []string
	for _, f := range c.args {
		data, err := c.store.ReadFile(f)
		if err != nil {
			return c.die(storyReposFailed, "_story-repos: cannot read "+f+": "+err.Error())
		}
		fm := touchesrows.FrontText(string(data))
		entries := touchesrows.Entries(c.store, fm, c.frame.project, c.frame.setting(reposDirKey))
		slug := strings.TrimSuffix(filepath.Base(f), boardFileExt)
		if l := review.SpanLine(slug, review.Repos(fm, entries, project)); l != "" {
			lines = append(lines, l)
		}
	}
	if len(lines) == 0 {
		return 0
	}
	if _, err := fmt.Fprintln(c.stdout, strings.Join(lines, "\n")); err != nil {
		return c.die(storyReposFailed, "_story-repos: writing its lines: "+err.Error())
	}
	return storyReposSpan
}
