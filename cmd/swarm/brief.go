package main

import (
	"bytes"
	"fmt"
	"strconv"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/base"
	"github.com/redscaresu/swarm-dev/internal/brief"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
)

// briefUsage is _brief's usage line.
const briefUsage = "_brief takes <slug> [<src> <base>]"

// briefBase is the base a run with the slug alone builds on, as bash's _brief test hook gave it.
const briefBase = "main"

// briefNoRepo is _brief's exit when the story's repo cannot be found, as repo_dir's die was.
const briefNoRepo = 1

// briefRepoKey is the story's front-matter key that names its repo.
const briefRepoKey = "repo"

// The settings the brief reads, by their config keys.
const (
	briefMergeKey        = "merge"
	briefCodexKey        = "codex"
	briefBuilderCodexKey = "builder_codex"
	briefCodexMinutesKey = "codex_minutes"
	briefStallMinutesKey = "stall_minutes"
	briefSignKey         = "sign_commits"
	briefTrailersKey     = "commit_trailers"
)

func init() {
	// The story entry (story.go) runs it in process, story_brief (bin/lib/build.sh) for the handover brief (bin/lib/lifecycle.sh),
	// and the tests run `swarm.sh _brief <slug>` for a story's builder brief.
	register("_brief", entry{needsFrame: true, run: briefEntry})
}

// briefEntry is the _brief entry, `_brief <slug> [<src> <base>]`: brief.StoryBrief for the story, in
// the repo at <src> on <base>, on stdout, and what it says meanwhile on stderr; it exits 0. With the
// slug alone, <src> is the story's repo: (base.RepoDir) and <base> main; a repo it cannot find exits
// briefNoRepo with RepoDir's line. It writes nothing. Any other number of arguments exits exitUsage.
// Its git runs under the call's context, nil but for step-up's stop.
func briefEntry(c *call) int {
	if len(c.args) != 1 && len(c.args) != 3 {
		return c.die(exitUsage, briefUsage+", and was given "+strconv.Itoa(len(c.args))+" argument(s)")
	}
	slug, src, on := c.args[0], "", briefBase
	if len(c.args) == 3 {
		src, on = c.args[1], c.args[2]
	} else {
		fm := frontmatter.Reader{Store: c.store, Board: c.frame.board, ProjectDir: c.frame.project}
		repo, _, _ := fm.FM(c.frame.board+"/stories/"+slug+".md", briefRepoKey)
		dir, err := base.RepoDir(c.store, c.frame.project, c.frame.setting(reposDirKey), string(bytes.TrimRight(repo, "\n")))
		if err != nil {
			return c.die(briefNoRepo, err.Error())
		}
		src = dir
	}
	f := c.frame
	s := brief.Story{
		Rules: brief.Rules{Store: c.store, Home: f.home, Project: f.project, Board: f.board,
			Merge: f.setting(briefMergeKey), Codex: f.setting(briefCodexKey), BuilderCodex: f.setting(briefBuilderCodexKey),
			CodexMinutes: f.setting(briefCodexMinutesKey), StallMinutes: f.setting(briefStallMinutesKey), SignCommits: f.setting(briefSignKey)},
		Repo: git.Repo{Stop: c.ctx}, BoardRel: f.boardRel, BoardInRepo: f.boardInRepo, Trailers: f.setting(briefTrailersKey),
		Siblings: func(slug string) (string, bool) { return briefSiblings(c, slug) },
	}
	var err error
	if s.ProjectBrief, err = f.projectBrief(); err != nil {
		return c.die(exitUsage, "_brief: "+err.Error())
	}
	text, warn := s.StoryBrief(slug, src, on)
	// The brief is the run's whole answer; a stream that fails to take it cannot be told so, as bash's
	// cat and printf went on too.
	_, _ = fmt.Fprint(c.stderr, warn)
	_, _ = fmt.Fprint(c.stdout, text)
	return 0
}

// briefSiblings runs the _go-siblings entry for slug in this process, as story_brief's
// `binary_run _go-siblings <slug> 2>&1` ran it: what it printed, stdout and stderr together, and
// whether it exited 0. It runs with no die or fields file, as a binary_run inside $( ) got none.
func briefSiblings(c *call, slug string) (string, bool) {
	var out bytes.Buffer
	sub := *c
	sub.args, sub.stdin, sub.stdout, sub.stderr = []string{slug}, nil, &out, &out
	sub.frame.dieFile, sub.frame.fieldsFile = "", ""
	ok := goSiblings(&sub, git.Repo{Stop: c.ctx}) == 0
	return out.String(), ok
}
