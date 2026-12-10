package main

import (
	"io"
	"math"
	"strconv"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/base"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// baseBranchesKey is the setting that lists the branches to try as the base, in order.
const baseBranchesKey = "base_branches"

func init() {
	// `swarm.sh base [<repo>]`: the base branch of the repo a story's repo: line names, or the project's.
	register("base", entry{needsFrame: true, run: func(c *call) int { return baseByName(c, git.Repo{}) }})
	// bash's base_for (bin/swarm.sh) runs `binary_run _base <repo dir>`, and status's (status_reads in
	// bin/lib/merge.sh) adds the report's deadline and skip file.
	register("_base", entry{needsFrame: true, run: func(c *call) int { return baseByDir(c, git.Repo{}) }})
}

// baseByName is the base entry. It finds the repo as base.RepoDir does, from the frame's project and
// repos_dir, then prints its base as basePrint does. A repo it cannot find dies with RepoDir's line.
// More than one argument exits exitUsage with one line, where bash ignored the rest.
func baseByName(c *call, repo iface.Repo) int {
	if len(c.args) > 1 {
		return c.die(exitUsage, "base takes one repo name or none (swarm.sh base [<repo>]), and was given "+strconv.Itoa(len(c.args)))
	}
	name := ""
	if len(c.args) == 1 {
		name = c.args[0]
	}
	dir, err := base.RepoDir(c.store, c.frame.project, c.frame.setting(reposDirKey), name)
	if err != nil {
		return c.die(1, err.Error())
	}
	return basePrint(c, repo, dir, nil)
}

// baseByDir is the _base entry: `_base <repo dir> [<deadline> <skip file>]`, the base of the checkout
// <repo dir> names, as basePrint gives it. With a deadline (report_start's REPORT_END: epoch seconds,
// fraction kept) Pick runs fetch and ls-remote within the time left before it, on the real clock, and
// a read cut there is added to <skip file> as a line, as report_read adds it; an empty <skip file>
// records none. Any other number of arguments, an empty <repo dir> (git -C "" would read the cwd's
// repo) or a deadline that is no positive number exits exitUsage with one line.
func baseByDir(c *call, repo iface.Repo) int {
	if n := len(c.args); n != 1 && n != 3 || c.args[0] == "" {
		return c.die(exitUsage, "_base takes one repo dir, not empty, then optionally a report's deadline and skip file, and was given "+
			strconv.Itoa(n)+" argument(s)")
	}
	var report *base.Report
	if len(c.args) == 3 {
		secs, err := strconv.ParseFloat(c.args[1], 64)
		if err != nil || math.IsInf(secs, 0) || math.IsNaN(secs) || secs <= 0 || secs >= math.MaxInt64 {
			return c.die(exitUsage, "_base: '"+c.args[1]+"' is not a deadline in epoch seconds")
		}
		whole := math.Floor(secs)
		until := time.Unix(int64(whole), int64(math.Round((secs-whole)*float64(time.Second))))
		skip := c.args[2]
		report = &base.Report{
			Left: func() time.Duration { return until.Sub(clock.Real()) },
			Cut: func(read string) {
				// As report_read's echo >>, a skip file that cannot take the line loses it, not the read.
				if skip != "" {
					_ = c.store.AppendLine(skip, read)
				}
			},
		}
	}
	return basePrint(c, repo, c.args[0], report)
}

// basePrint prints dir's base branch, as base.Pick picks and fetches it under the frame's
// base_branches and report (nil for none), and a LF, and exits 0. When Pick fails it dies with Pick's
// line and exits 1, as base_for did; a stdout that fails to take the line exits 1 too.
func basePrint(c *call, repo iface.Repo, dir string, report *base.Report) int {
	b, err := base.Pick(base.Input{Repo: repo, Dir: dir, Branches: c.frame.setting(baseBranchesKey),
		Stdout: c.stdout, Stderr: c.stderr, Report: report})
	if err != nil {
		return c.die(1, err.Error())
	}
	if _, err := io.WriteString(c.stdout, b+"\n"); err != nil {
		return c.die(1, "base: cannot print: "+err.Error())
	}
	return 0
}
