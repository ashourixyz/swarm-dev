package main

import (
	"fmt"
	"path"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/watch"
)

// The flags _watch-names takes, before its story files.
const (
	watchNamesAgentFlag  = "--agent"
	watchNamesClonedFlag = "--cloned"
)

// watchNamesStorySuffix ends a story file's name; the slug is what comes before it.
const watchNamesStorySuffix = ".md"

func init() {
	// watch_scope and epic_repo_names (bin/lib/merge.sh) run it.
	register("_watch-names", entry{needsFrame: true, run: watchNames})
}

// watchNames is the _watch-names entry, which bash runs as
// `binary_run _watch-names [--agent] [--cloned] [<story file>...]`. It prints, on one line, the repo
// names a watch's default list holds (watch.Names): the project's own name when the project is a git
// repo, then each repo the story files name. With --agent it leaves out each story an agent does not
// build, so a scoped watch never needs a lead story's repo. With --cloned it leaves out each repo that
// has no clone where repo_dir looks for it (<repos_dir>/<name>/.git), and says each on stderr with the
// story that names it. A story file it cannot read names no repo, as watch_scope's sed skipped it; a
// kind it cannot read is the kind of a story with none. It writes no file. A flag it does not know
// exits exitUsage with one line, and so does a stdout that fails to take the list.
func watchNames(c *call) int {
	rule := watch.NameRule{}
	args := c.args
	for len(args) > 0 && strings.HasPrefix(args[0], "--") {
		switch args[0] {
		case watchNamesAgentFlag:
			rule.AgentOnly = true
		case watchNamesClonedFlag:
			rule.Cloned = func(name string) bool {
				_, err := c.store.Stat(goSiblingsCheckout(c, name) + "/.git")
				return err == nil
			}
		default:
			return c.die(exitUsage, "_watch-names takes [--agent] [--cloned] [<story file>...], and was given "+args[0])
		}
		args = args[1:]
	}
	if _, err := c.store.Stat(c.frame.project + "/.git"); err == nil {
		rule.Own = path.Base(c.frame.project)
	}
	r := frontmatter.Reader{Store: c.store, Board: c.frame.board, ProjectDir: c.frame.project}
	stories := make([]watch.NameStory, 0, len(args))
	for _, f := range args {
		stories = append(stories, watchNamesStory(c, r, f))
	}
	names, skipped := watch.Names(rule, stories)
	for _, s := range skipped {
		// The warning is the line's only use; a stderr that fails to take it changes nothing.
		_, _ = fmt.Fprintf(c.stderr, "warning: watch: %s has no clone at %s (story %s names it), so watch leaves it out\n",
			s.Name, goSiblingsCheckout(c, s.Name), s.Slug)
	}
	if _, err := fmt.Fprintln(c.stdout, strings.Join(names, " ")); err != nil {
		return c.die(exitUsage, "_watch-names: writing the list: "+err.Error())
	}
	return 0
}

// watchNamesStory reads one story file as watch.Names takes it: its kind: as fm gives it, and the
// words of its repo: lines (watch.RepoWords).
func watchNamesStory(c *call, r frontmatter.Reader, file string) watch.NameStory {
	s := watch.NameStory{Slug: strings.TrimSuffix(path.Base(file), watchNamesStorySuffix)}
	if kind, _, err := r.FM(file, "kind"); err == nil {
		s.Kind = strings.TrimRight(string(kind), "\n")
	}
	if text, err := c.store.ReadFile(file); err == nil {
		s.Repos = watch.RepoWords(string(text))
	}
	return s
}
