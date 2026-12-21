package main

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/gh"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/review"
	"github.com/redscaresu/swarm-dev/internal/touchesrows"
)

// unreviewedUsage names _unreviewed's one form in its usage line.
const unreviewedUsage = "_unreviewed takes record <slug> <origin URL> <PR URL> <what was not done>"

// unreviewedRecord is the form's word, and unreviewedArgs how many arguments it takes with it.
const (
	unreviewedRecord = "record"
	unreviewedArgs   = 5
)

// unreviewedDir is the folder of records, under the project: one file per story slug.
const unreviewedDir = ".swarm/unreviewed"

// The exits of _unreviewed record beside 0 (the PR is in the worktree's repo, or either URL is not
// GitHub's) and exitUsage: the PR is in another repo, so it was recorded and the refusal printed; or
// the record could not be read or written.
const (
	unreviewedOther  = 1
	unreviewedFailed = 3
)

func init() {
	// reviewagent's AtHead runs it in process (review-agent's record) before it compares the worktree with the PR's head.
	register("_unreviewed", entry{needsFrame: true, run: func(c *call) int { return unreviewed(c, gh.Host{}) }})
}

// unreviewedGhBound bounds each gh read of a repo's current name, and unreviewedGhHost is the host it
// reads from: review.OtherRepo reads only github.com's URLs.
const (
	unreviewedGhBound = 30 * time.Second
	unreviewedGhHost  = "github.com"
)

// unreviewed is the _unreviewed entry, `record <slug> <origin URL> <PR URL> <what was not done>`,
// which reviewagent's AtHead runs before it compares the story's worktree with the PR's head. When
// review.OtherRepo finds the PR in another repo than origin, the worktree's remote, it asks gh for each
// repo's current owner/name (gh api follows GitHub's redirect from a renamed or moved repo), and a PR
// of the same repo under both names prints nothing and exits 0. For a PR in another repo still, it
// adds a record of the PR, at the clock's now and under the story's epic (review.NoEpic for none, read
// from its story file and the board's state), to .swarm/unreviewed/<slug>, a new line on each refusal
// (review.UnreviewedSection lists each PR once). It then prints review-agent's refusal, which names
// both repos and <what was not done>, and exits unreviewedOther. Otherwise it prints nothing, writes
// nothing and exits 0, and AtHead's own refusal follows. A gh read that fails stops it with
// unreviewedFailed, which AtHead refuses on.
func unreviewed(c *call, host iface.CodeHost) int {
	if len(c.args) != unreviewedArgs || c.args[0] != unreviewedRecord {
		return c.die(exitUsage, unreviewedUsage+", and was given "+strconv.Itoa(len(c.args))+" argument(s)")
	}
	// The form's own arguments, after its word: no events.tsv row.
	arg := c.args[1:]
	slug, origin, url, undone := arg[0], arg[1], arg[2], arg[3]
	pr, own, other := review.OtherRepo(origin, url)
	if !other {
		return 0
	}
	prNow, err := unreviewedRepoNow(host, pr)
	if err != nil {
		return c.die(unreviewedFailed, "_unreviewed: "+err.Error())
	}
	ownNow, err := unreviewedRepoNow(host, own)
	if err != nil {
		return c.die(unreviewedFailed, "_unreviewed: "+err.Error())
	}
	if strings.EqualFold(prNow, ownNow) {
		return 0
	}
	path := filepath.Join(c.frame.project, unreviewedDir, slug)
	if code := unreviewedAdd(c, path, slug, url, review.OtherRepoWhy(pr, own)); code != 0 {
		return code
	}
	line := review.OtherRepoRefusal(slug, url, pr, own, undone, filepath.Join(unreviewedDir, slug))
	if _, err := fmt.Fprintln(c.stdout, line); err != nil {
		return c.die(unreviewedFailed, "_unreviewed: writing its line: "+err.Error())
	}
	return unreviewedOther
}

// unreviewedAdd appends the record of url to path, and gives 0, or the die's exit when the story's
// file or the clock cannot be read or the record cannot be written.
func unreviewedAdd(c *call, path, slug, url, why string) int {
	fm, err := touchesrows.Front(c.store, filepath.Join(c.frame.board, "stories", slug+boardFileExt),
		filepath.Join(c.frame.project, ".swarm", "board-state", "stories"))
	if err != nil {
		return c.die(unreviewedFailed, "_unreviewed: cannot read "+slug+"'s story: "+err.Error())
	}
	epic := fm["epic"]
	if epic == "" {
		epic = review.NoEpic
	}
	now, err := clock.Now()
	if err != nil {
		return c.die(unreviewedFailed, "_unreviewed: "+err.Error())
	}
	r := review.Unreviewed{At: now, Epic: epic, Slug: slug, URL: url, Why: why}
	if err := c.store.AppendLine(path, r.Line()); err != nil {
		return c.die(unreviewedFailed, "_unreviewed: cannot write "+path+": "+err.Error())
	}
	return 0
}

// unreviewedRepoNow is repo's current owner/name as gh api reads it, following GitHub's redirect from
// an old name, or why it could not be read.
func unreviewedRepoNow(host iface.CodeHost, repo string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), unreviewedGhBound)
	defer cancel()
	// Both URLs were read as github.com's, so GH_HOST (a GitHub Enterprise server) must not move the read.
	got := host.Run(ctx, "api", "repos/"+repo, "--jq", ".full_name", "--hostname", unreviewedGhHost)
	switch {
	case got.NoStart != nil:
		return "", fmt.Errorf("gh could not start to read %s: %w", repo, got.NoStart)
	case got.CutShort:
		return "", errors.New("gh api repos/" + repo + " ran past " + unreviewedGhBound.String())
	case got.Exit != 0:
		return "", errors.New("gh api repos/" + repo + " failed (exit " + strconv.Itoa(got.Exit) + ")")
	}
	name := strings.TrimSpace(string(got.Stdout))
	if !strings.Contains(name, "/") {
		return "", errors.New("gh api repos/" + repo + " gave no owner/name: " + strconv.Quote(name))
	}
	return name, nil
}
