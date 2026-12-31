package main

// ready.go is the wiring of swarm.sh ready, whose rules are internal/review's ReadyAnswer: may each PR be
// called ready to the user. It reads the PR as wait-pr does, its head's checks as merge does (headCall),
// its threads as _review-threads does, and its story's review and findings from .swarm.

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/merge"
	"github.com/redscaresu/swarm-dev/internal/review"
	"github.com/redscaresu/swarm-dev/internal/storyprs"
	"github.com/redscaresu/swarm-dev/internal/waitpr"
)

const (
	readyName  = "ready"
	readyUsage = "usage: swarm.sh ready <PR URL>..."
	// readyNo is the exit when a PR is not ready.
	readyNo = 1
	// readyBranch starts the branch of a story's PR.
	readyBranch = "story/"
	// readyChecksBound bounds the read of one PR's checks, GraphQL's try (merge.HeadGreenWait) and REST's.
	readyChecksBound = merge.HeadGreenWait + 2*time.Minute
)

func init() {
	register(readyName, entry{needsFrame: true, run: func(c *call) int { return readyCmd(c, mergeHost) }})
}

// readyCmd is `swarm.sh ready <PR URL>...`: review.ReadyAnswer's line for each PR, in order. It exits 0
// when every one is ready, readyNo when one is not, and exitUsage, with nothing read, for no argument or
// one that is no PR URL. It changes nothing on GitHub or the board.
func readyCmd(c *call, host iface.CodeHost) int {
	if len(c.args) == 0 {
		return c.die(exitUsage, readyUsage)
	}
	for _, url := range c.args {
		if !reviewThreadsURL(url) {
			return c.die(exitUsage, readyName+": not a GitHub PR URL: "+url)
		}
	}
	code := 0
	for _, url := range c.args {
		line, ok := review.ReadyAnswer(readyReads(c, host, url), url)
		if !ok {
			code = readyNo
		}
		if _, err := fmt.Fprintln(c.stdout, line); err != nil {
			return c.die(readyNo, readyName+": cannot print: "+err.Error())
		}
	}
	return code
}

// readyReads is ReadyAnswer's reads of the PR at url.
func readyReads(c *call, host iface.CodeHost, url string) review.ReadyAnswerReads {
	name, num, _ := review.PRRepo(url)
	n := strconv.Itoa(num)
	return review.ReadyAnswerReads{
		Head: func() waitpr.HeadRead {
			ctx, cancel := context.WithTimeout(c.readCtx(), review.ReadyBound)
			defer cancel()
			return waitpr.ReadHead(ctx, host, waitpr.Args{URL: url, Repo: name, N: n}, false)
		},
		Checks: func(f waitpr.HeadFields) (string, bool) {
			ctx, cancel := context.WithTimeout(c.readCtx(), readyChecksBound)
			defer cancel()
			sub := *c
			sub.stdout = c.stderr // a green head's note is no answer
			m := &mergeRun{c: &sub, head: f.Oid, a: merge.RouteArgs{URL: url, Repo: name, N: n},
				pr: merge.RoutePR{Head: f.Oid, Base: f.Base, Changed: f.Changed, HeadRef: f.Ref}}
			v := merge.HeadGreenRead(m.headCall(ctx))
			return v.Why, v.Unread
		},
		Threads: func() (review.Threads, error) { return reviewThreadsReader(c, host).Open(url) },
		Stories: func(ref string) ([]string, error) { return readyStories(c, host, url, ref) },
		Review: func(slug string) (string, error) {
			data, err := c.store.ReadFile(reviewPassFile(c, slug, reviewPassItemExt))
			return string(data), err
		},
		Events: func() (string, error) {
			data, err := c.store.ReadFile(filepath.Join(c.frame.project, ".swarm", "events.tsv"))
			if errors.Is(err, fs.ErrNotExist) {
				err = nil
			}
			return string(data), err
		},
		Carried: func(slug string) (map[string]string, error) { return prReadyCarried(c, slug) },
	}
}

// readyStories is the PR's stories: each whose prs: lists it, a moved repo's PR under its old owner's URL
// too, and the one its branch, story/<slug>, names when that story is on the board, since swarm.sh review
// writes prs: only once a review has passed. It fails when gh cannot say which repo a listed URL is, so
// that story is never missed. The branch counts whatever the PR's repo: two repos that share a slug can
// only make a PR read as not ready.
func readyStories(c *call, host iface.CodeHost, url, ref string) ([]string, error) {
	fm := frontmatter.Reader{Store: c.store, Board: c.frame.board, ProjectDir: c.frame.project}
	var unnamed error
	slugs, err := storyprs.Stories(fm, url, func(name string) string {
		full, err := leadPRRepo(host, name)
		unnamed = errors.Join(unnamed, err)
		return full
	})
	if err = errors.Join(err, unnamed); err != nil {
		return nil, err
	}
	slug, ok := strings.CutPrefix(ref, readyBranch)
	if ok && review.HeldSlug(slug) == nil && !slices.Contains(slugs, slug) &&
		c.store.IsFile(c.frame.board+mergeChecksStories+slug+boardFileExt) {
		slugs = append(slugs, slug)
	}
	return slugs, nil
}
