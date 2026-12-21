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

// redRunsUsage names _red-runs's one form in its usage line, and redRunsArgs is how many arguments it takes.
const (
	redRunsUsage = "_red-runs takes <slug> <PR URL>, the story whose review passed and its PR"
	redRunsArgs  = 2
)

// redRunsDir is the folder of red runs left open, under the project: one file per story slug.
const redRunsDir = ".swarm/red-runs"

// The exits of _red-runs beside 0 (every red run found was closed, or none was found) and exitUsage:
// a red run was left open, or its red runs could not be looked for, so it was recorded; or that record
// could not be written.
const (
	redRunsLeft   = 1
	redRunsFailed = 3
)

// redRunsGhBound bounds each gh call, redRunsHostName is the host it asks (PRRepo reads only github.com's
// URLs, so GH_HOST must not move the call), and redRunsLimit is how many open PRs it lists at most.
const (
	redRunsGhBound  = 30 * time.Second
	redRunsHostName = "github.com"
	redRunsLimit    = "1000"
)

func init() {
	// The review brief's pass step (internal/brief's Handoff) has the review agent run it once review has put its story in review.
	register("_red-runs", entry{needsFrame: true, run: func(c *call) int { return redRuns(c, gh.Host{}) }})
}

// redRuns is the _red-runs entry, `<slug> <PR URL>`, which a review agent runs once its pass has put
// story <slug> in review. It lists the open PRs of the PR's repo and reads the PR's body, then closes
// each red run of the story (review.RedRuns) with gh pr close and review.RedRunComment, printing
// `closed: <url> (a red run of <slug>)` for each. A close that fails prints `not closed: <url>: <why>`
// and adds a record of the red run to .swarm/red-runs/<slug>, at the clock's now and under the story's
// epic (review.NoEpic for none), for the lead's drive to name in the conductor's report. A list or body
// read that fails closes nothing: it records the story with no PR (review.NoRedRun, never the story's
// own PR, which the lead must not close; review.RedRunsUnlisted) and prints
// `not closed: the red runs of <slug>: <why>`. Either exits redRunsLeft; a record that cannot be
// written exits redRunsFailed. Bad arguments touch nothing.
func redRuns(c *call, host iface.CodeHost) int {
	if len(c.args) != redRunsArgs {
		return c.die(exitUsage, redRunsUsage+", and was given "+strconv.Itoa(len(c.args))+" argument(s)")
	}
	slug, url := c.args[0], c.args[1]
	if err := review.HeldSlug(slug); err != nil {
		return c.die(exitUsage, "_red-runs: "+slug+" is not a board slug")
	}
	repo, _, ok := review.PRRepo(url)
	if !ok {
		return c.die(exitUsage, "_red-runs: not a GitHub PR URL: "+url)
	}
	found, err := redRunsFind(c, host, slug, url, repo)
	if err != nil {
		if code := redRunsRecord(c, slug, review.NoRedRun, review.RedRunsUnlisted(url, err.Error())); code != 0 {
			return code
		}
		redRunsSay(c, "not closed: the red runs of "+slug+": "+err.Error())
		return redRunsLeft
	}
	left := false
	for _, pr := range found {
		why := redRunsGh(host, "pr", "close", pr.URL, "--comment", review.RedRunComment(slug, url))
		if why == "" {
			redRunsSay(c, "closed: "+pr.URL+" (a red run of "+slug+")")
			continue
		}
		if code := redRunsRecord(c, slug, pr.URL, review.RedRunUnclosed(url, why)); code != 0 {
			return code
		}
		redRunsSay(c, "not closed: "+pr.URL+": "+why)
		left = true
	}
	if left {
		return redRunsLeft
	}
	return 0
}

// redRunsFind lists repo's open PRs and reads url's body, and gives the red runs of slug among them,
// or why they could not be read.
func redRunsFind(c *call, host iface.CodeHost, slug, url, repo string) ([]review.OpenPR, error) {
	out, why := redRunsRead(host, "pr", "list", "--repo", redRunsHostName+"/"+repo, "--state", "open",
		"--limit", redRunsLimit, "--json", "number,url,headRefName")
	if why != "" {
		return nil, errors.New(why)
	}
	open, err := review.ParseOpenPRs(out)
	if err != nil {
		return nil, err
	}
	body, why := redRunsRead(host, "pr", "view", url, "--json", "body", "--jq", ".body")
	if why != "" {
		return nil, errors.New(why)
	}
	isStory := func(s string) bool {
		return review.HeldSlug(s) == nil && c.store.IsFile(filepath.Join(c.frame.board, "stories", s+boardFileExt))
	}
	return review.RedRuns(slug, url, string(body), open, isStory), nil
}

// redRunsGh runs gh with args within redRunsGhBound, and says why it failed, or "".
func redRunsGh(host iface.CodeHost, args ...string) string {
	_, why := redRunsRead(host, args...)
	return why
}

// redRunsRead runs gh with args within redRunsGhBound, and gives its stdout, or why it failed: one
// line, with the first line of gh's stderr when it wrote one.
func redRunsRead(host iface.CodeHost, args ...string) ([]byte, string) {
	ctx, cancel := context.WithTimeout(context.Background(), redRunsGhBound)
	defer cancel()
	got := host.Run(ctx, args...)
	what := "gh " + args[0] + " " + args[1]
	switch {
	case got.NoStart != nil:
		return nil, "gh could not start: " + redRunsOneLine(got.NoStart.Error())
	case got.CutShort:
		return nil, what + " ran past " + redRunsGhBound.String()
	case got.Exit != 0:
		why := what + " failed (exit " + strconv.Itoa(got.Exit) + ")"
		if e := redRunsOneLine(string(got.Stderr)); e != "" {
			why += ": " + e
		}
		return nil, why
	}
	return got.Stdout, ""
}

// redRunsOneLine is s's first non-empty line, trimmed, with its tabs as spaces, so it fits a record's
// last column.
func redRunsOneLine(s string) string {
	for _, l := range strings.Split(s, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			return strings.ReplaceAll(l, "\t", " ")
		}
	}
	return ""
}

// redRunsRecord appends the record of url (review.NoRedRun for none), left open with why, to slug's
// file in redRunsDir, and gives
// 0, or the die's exit when the story's file or the clock cannot be read or the record cannot be written.
func redRunsRecord(c *call, slug, url, why string) int {
	fm, err := touchesrows.Front(c.store, filepath.Join(c.frame.board, "stories", slug+boardFileExt),
		filepath.Join(c.frame.project, ".swarm", "board-state", "stories"))
	if err != nil {
		return c.die(redRunsFailed, "_red-runs: what "+slug+"'s red runs left open cannot be recorded: its story cannot be read: "+err.Error())
	}
	epic := fm["epic"]
	if epic == "" {
		epic = review.NoEpic
	}
	now, err := clock.Now()
	if err != nil {
		return c.die(redRunsFailed, "_red-runs: what "+slug+"'s red runs left open cannot be recorded: "+err.Error())
	}
	path := filepath.Join(c.frame.project, redRunsDir, slug)
	r := review.Unreviewed{At: now, Epic: epic, Slug: slug, URL: url, Why: why}
	if err := c.store.AppendLine(path, r.Line()); err != nil {
		return c.die(redRunsFailed, "_red-runs: what "+slug+"'s red runs left open cannot be recorded in "+path+": "+err.Error())
	}
	return 0
}

// redRunsSay prints line on stdout; a stream that fails to take it changes nothing the run did.
func redRunsSay(c *call, line string) { _, _ = fmt.Fprintln(c.stdout, line) }
