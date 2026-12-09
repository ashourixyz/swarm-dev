package main

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/gh"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/whatsnew"
)

// whatsNewUsage names _whats-new's arguments in its usage line.
const whatsNewUsage = "_whats-new takes <owner/repo> <old version> <new version>"

// whatsNewGhBound bounds each of _whats-new's gh reads on its own.
const whatsNewGhBound = 10 * time.Second

// whatsNewBudget bounds all of _whats-new's reads together, so an upgrade waits this long at most
// before it moves its agents. It is under the 30 seconds a detached upgrade's starter waits for the
// worker's will move: line (UPGRADE_LIST_TENTHS), which the block comes before.
const whatsNewBudget = 20 * time.Second

// whatsNewHost is the host every read goes to, whatever GH_HOST names: the release pages it prints are
// on github.com.
const whatsNewHost = "github.com"

// whatsNewRepo is the form of the plugin's repo, owner/name, as plugin_repo prints it.
var whatsNewRepo = regexp.MustCompile(`^[\w.-]+/[\w.-]+$`)

// errEarlierRead is why a release went unread after an earlier gh read failed: off the network each
// read would wait out its bound in turn.
var errEarlierRead = errors.New("an earlier gh read failed")

func init() {
	// upgrade_will_move (bin/lib/lifecycle.sh) runs it once, before swarm.sh upgrade moves any agent.
	register("_whats-new", entry{run: func(c *call) int {
		return whatsNewCmd(c, gh.Host{}, whatsNewBudget)
	}})
}

// whatsNewReader runs _whats-new's gh reads: each through host, under whatsNewGhBound, and all of them
// within budget, which ends limit after the first.
type whatsNewReader struct {
	host   iface.CodeHost
	budget context.Context
	limit  time.Duration
}

// whatsNewCmd is the _whats-new entry, which bash runs as `binary_run _whats-new <owner/repo> <old>
// <new>`. It reads repo's tags through host, then for each v<x.y.z> after <old> up to <new>, newest
// first, the PR whose merge commit the tag points at, and prints each one's "What every project gets
// on upgrade" section headed by its version, then a line naming the release pages
// (whatsnew.Write). All its reads together take limit at most. A gh read that fails, or one limit cuts
// off, leaves the rest unread and names their pages instead, and still exits 0, so an upgrade never
// fails for it. Arguments that are not a repo and two versions exit exitUsage and print nothing on
// stdout. It writes no file.
func whatsNewCmd(c *call, host iface.CodeHost, limit time.Duration) int {
	if len(c.args) != 3 {
		return c.die(exitUsage, whatsNewUsage+", and was given "+strconv.Itoa(len(c.args))+" argument(s)")
	}
	repo := c.args[0]
	old, okOld := whatsnew.ParseVersion(c.args[1])
	upTo, okNew := whatsnew.ParseVersion(c.args[2])
	if !whatsNewRepo.MatchString(repo) || !okOld || !okNew {
		return c.die(exitUsage, whatsNewUsage+": '"+repo+"' '"+c.args[1]+"' '"+c.args[2]+"' is not that")
	}
	budget, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	rd := whatsNewReader{host: host, budget: budget, limit: limit}
	var releases []whatsnew.Release
	out, listErr := rd.gh("repos/"+repo+"/tags?per_page=100", "--paginate")
	if listErr == nil {
		var tags []whatsnew.Tag
		if tags, listErr = whatsnew.ParseTags(out); listErr == nil {
			releases = rd.releases(repo, whatsnew.Between(tags, old, upTo))
		}
	}
	if err := whatsnew.Write(c.stdout, repo, old, upTo, releases, listErr); err != nil {
		_, _ = fmt.Fprintln(c.stderr, "swarm: _whats-new: writing its block: "+err.Error())
	}
	return 0
}

// releases reads the release PR of each tag in turn. Once one read fails, or the budget has run out,
// the tags after it are not read: each is marked with errEarlierRead.
func (rd whatsNewReader) releases(repo string, tags []whatsnew.Tag) []whatsnew.Release {
	out := make([]whatsnew.Release, 0, len(tags))
	var failed bool
	for _, t := range tags {
		r := whatsnew.Release{Tag: t}
		if failed {
			r.Err = errEarlierRead
		} else if body, err := rd.gh("repos/" + repo + "/commits/" + t.SHA + "/pulls"); err != nil {
			r.Err, failed = err, true
		} else if r.PR, r.Found, err = whatsnew.ReleasePR(body, t.SHA); err != nil {
			r.Err = err
		}
		out = append(out, r)
	}
	return out
}

// gh runs one gh api read of path on whatsNewHost, with flags before the path, under whatsNewGhBound
// and within the budget, and gives its stdout, or why it failed.
func (rd whatsNewReader) gh(path string, flags ...string) ([]byte, error) {
	past := "the " + rd.limit.String() + " all the reads may take"
	if rd.budget.Err() != nil {
		return nil, errors.New("the reads ran past " + past)
	}
	ctx, cancel := context.WithTimeout(rd.budget, whatsNewGhBound)
	defer cancel()
	args := append(append([]string{"api"}, flags...), path, "--hostname", whatsNewHost)
	got := rd.host.Run(ctx, args...)
	switch {
	case got.NoStart != nil:
		return nil, fmt.Errorf("gh could not start: %w", got.NoStart)
	case got.CutShort && rd.budget.Err() != nil:
		return nil, errors.New("gh api " + path + " ran past " + past)
	case got.CutShort:
		return nil, errors.New("gh api " + path + " ran past " + whatsNewGhBound.String())
	case got.Exit != 0:
		return nil, errors.New("gh api " + path + " failed (exit " + strconv.Itoa(got.Exit) + ")")
	}
	return got.Stdout, nil
}
