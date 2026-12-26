package main

import (
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/gosiblings"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/touchesrows"
)

// goSiblingsUsage is _go-siblings' usage line.
const goSiblingsUsage = "_go-siblings takes <slug> [--refs]"

// goSiblingsRefsFlag asks _go-siblings for the refs a builder's sibling build merges.
const goSiblingsRefsFlag = "--refs"

// goSiblingsFailed is _go-siblings' exit when the board, the clone's branches or origin's cannot be
// read, or the board has no story <slug>.
const goSiblingsFailed = 1

// goSiblingsGitBound bounds each git run: a local ref list, or one ls-remote to origin.
const goSiblingsGitBound = 30 * time.Second

// The ref prefixes of a story's branch: the clone's own, origin's as last fetched, and origin's own
// as ls-remote names it.
const (
	goSiblingsLocalPrefix   = "refs/heads/story/"
	goSiblingsTrackedPrefix = "refs/remotes/origin/story/"
)

// goSiblingsReadme is the stories folder's own README, which is no story.
const goSiblingsReadme = "README.md"

func init() {
	// story_brief (bin/lib/build.sh) runs it for a story whose touches name a .go file.
	register("_go-siblings", entry{needsFrame: true, run: func(c *call) int { return goSiblings(c, git.Repo{}) }})
}

// goSiblings is the _go-siblings entry, `_go-siblings <slug> [--refs]`. It reads the board's
// stories through the store (front matter as touchesrows.Front gives it, state file first) and the
// story branches of <slug>'s repo's clone through git, as they are when it runs, and writes nothing.
// It prints one `sibling <slug> <package dir>` line for each story gosiblings.Siblings names. With
// --refs it also asks origin for its story branches (git ls-remote), so a branch this clone has not
// fetched counts as a started build, and prints the refs gosiblings.Refs gives in place of those
// lines, one a line, the last always origin/main; a ref this clone has not fetched yet needs a git
// fetch before a merge. A board it cannot read, no story
// <slug>, or a git run that fails exits goSiblingsFailed with one line. Any other arguments exit
// exitUsage.
func goSiblings(c *call, repo iface.Repo) int {
	refs := len(c.args) == 2 && c.args[1] == goSiblingsRefsFlag
	if len(c.args) != 1 && !refs {
		return c.die(exitUsage, goSiblingsUsage+", and was given "+strconv.Itoa(len(c.args))+" argument(s): "+strings.Join(c.args, " "))
	}
	me := c.args[0]
	stories, myRepo, err := goSiblingsStories(c, me)
	if err != nil {
		return c.die(goSiblingsFailed, "_go-siblings: "+err.Error())
	}
	dir := goSiblingsCheckout(c, myRepo)
	started, why := goSiblingsBranches(repo, dir, []string{"for-each-ref", "--format=%(refname)", goSiblingsLocalPrefix, goSiblingsTrackedPrefix})
	if why != "" {
		return c.die(goSiblingsFailed, "_go-siblings: cannot list the story branches in "+dir+": "+why)
	}
	var onOrigin map[string]bool
	if refs {
		// Asked before the siblings are chosen: a branch pushed from another clone, which this clone has
		// not fetched, is a started build too.
		if onOrigin, why = goSiblingsBranches(repo, dir, []string{"ls-remote", "--heads", "origin", goSiblingsLocalPrefix + "*"}); why != "" {
			return c.die(goSiblingsFailed, "_go-siblings: cannot list origin's story branches from "+dir+": "+why)
		}
	}
	for i := range stories {
		stories[i].Started = started[stories[i].Slug] || onOrigin[stories[i].Slug]
	}
	sibs, ok := gosiblings.Siblings(stories, me)
	if !ok {
		return c.die(goSiblingsFailed, "_go-siblings: no story "+me+" on the board")
	}
	var lines []string
	if refs {
		lines = gosiblings.Refs(sibs, onOrigin)
	} else {
		for _, s := range sibs {
			lines = append(lines, s.Line())
		}
	}
	if len(lines) == 0 {
		return 0
	}
	if _, err := c.stdout.Write([]byte(strings.Join(lines, "\n") + "\n")); err != nil {
		return c.die(goSiblingsFailed, "_go-siblings: writing the lines: "+err.Error())
	}
	return 0
}

// goSiblingsStories reads every story on the frame's board, and me's repo: (empty for none).
func goSiblingsStories(c *call, me string) ([]gosiblings.Story, string, error) {
	storiesDir := c.frame.board + "/stories"
	state := c.frame.project + "/.swarm/board-state/stories"
	paths, err := c.store.Glob(storiesDir, "*.md")
	if err != nil {
		return nil, "", err
	}
	var out []gosiblings.Story
	myRepo := ""
	for _, p := range paths {
		if path.Base(p) == goSiblingsReadme {
			continue
		}
		fm, err := touchesrows.Front(c.store, p, state)
		if err != nil {
			return nil, "", err
		}
		slug := strings.TrimSuffix(path.Base(p), ".md")
		if slug == me {
			myRepo = fm["repo"]
		}
		out = append(out, gosiblings.Story{
			Slug: slug, Status: fm["status"], Held: fm["held_by"] != "", Links: touchesrows.Links(fm),
			Entries: touchesrows.Entries(c.store, fm, c.frame.project, c.frame.setting(reposDirKey)),
		})
	}
	return out, myRepo, nil
}

// goSiblingsCheckout is the clone a story of repo r is built from, as bash's repo_dir picks it: the
// project for no repo, or for the project's own name when the project is a git repo (it has a .git,
// a folder or a worktree's file), else r's folder under repos_dir.
func goSiblingsCheckout(c *call, r string) string {
	if r == "" {
		return c.frame.project
	}
	if _, err := c.store.Stat(c.frame.project + "/.git"); err == nil && r == path.Base(c.frame.project) {
		return c.frame.project
	}
	return c.frame.setting(reposDirKey) + "/" + r
}

// goSiblingsBranches runs git -C dir with args and gives the slug of each story branch its output
// names: the last field of a line, past one of the story ref prefixes. why is one line saying why git
// failed, and empty when it did not.
func goSiblingsBranches(repo iface.Repo, dir string, args []string) (slugs map[string]bool, why string) {
	got, err := repo.Run(iface.GitCall{Dir: dir, Bound: goSiblingsGitBound, Args: args})
	switch {
	case err != nil:
		return nil, "git did not start: " + err.Error()
	case got.TimedOut:
		return nil, "git did not finish within " + goSiblingsGitBound.String()
	case got.Code != 0:
		line, _, _ := strings.Cut(strings.TrimSpace(got.Stderr), "\n")
		return nil, "git exited " + strconv.Itoa(got.Code) + ": " + strings.TrimSpace(line)
	}
	slugs = map[string]bool{}
	for _, line := range strings.Split(got.Stdout, "\n") {
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		ref := fields[len(fields)-1]
		for _, prefix := range []string{goSiblingsLocalPrefix, goSiblingsTrackedPrefix} {
			if slug, ok := strings.CutPrefix(ref, prefix); ok && slug != "" {
				slugs[slug] = true
			}
		}
	}
	return slugs, ""
}
