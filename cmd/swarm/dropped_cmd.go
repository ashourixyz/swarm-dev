package main

// dropped_cmd.go is the dropped-lines command: bin/swarm.sh execs the binary for it (EXEC_PORTED, its
// marker bin/ported/dropped-lines), so internal/merge's DroppedCmd is the one copy of the rules bash's
// dropped_lines and merged_parent held, the check run in-process. The _dropped-hold entry
// (dropped_hold.go) runs the same command for merge's hold.

import (
	"context"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/base"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/eventreads"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/merge"
	"github.com/redscaresu/swarm-dev/internal/reportwindow"
	"github.com/redscaresu/swarm-dev/internal/stackparents"
)

// The waits bash's merge.sh gave dropped_lines, which the command reads itself, as no bash runs it:
// each one's variable, which only tests set, and its default, bash's BASE_MOVED_WAIT and
// DROPPED_FETCH_WAIT.
const (
	droppedCmdMovedEnv     = "SWARM_BASE_MOVED_WAIT"
	droppedCmdMovedDefault = "60"
	droppedCmdFetchEnv     = "SWARM_DROPPED_FETCH_WAIT"
	droppedCmdFetchDefault = "120"
)

// droppedCmdGitMin is bash's DROPPED_GIT_MIN: the oldest git with show --remerge-diff, which the check
// reads.
const droppedCmdGitMin = "2.36"

// droppedCmdStop is the command's exit for every stop that is no dropped line, a signal's too, as
// swarm.sh's EXIT trap made each one: 0 and 1 are the check's answers.
const droppedCmdStop = 2

// droppedCmdDie starts each stop line on stderr, as bash's die wrote it.
const droppedCmdDie = "swarm: "

func init() {
	register("dropped-lines", entry{needsFrame: true, run: func(c *call) int { return droppedCmdEntry(c, prFetchRepo, prFetchHost) }})
}

// droppedCmdEntry is `dropped-lines [--story <slug>] <owner/repo> <n> <head> <base>`: merge.DroppedCmd
// for the frame's project, its gh reads within SWARM_BASE_MOVED_WAIT and its fetch within
// SWARM_DROPPED_FETCH_WAIT (droppedCmdOpts). It prints the check's lines on stdout and each stop's line
// on stderr after "swarm: ", and exits 0 with nothing dropped, 1 with dropped lines and 2 for every other
// end: a stop, a SWARM_BASE_MOVED_WAIT that is no whole number, and a TERM, HUP or INT, which kills git's
// and gh's groups and deletes the refs the fetch made (refsStopped).
func droppedCmdEntry(c *call, repo func(context.Context) iface.Repo, host iface.CodeHost) int {
	wait, err := strconv.Atoi(droppedCmdEnv(droppedCmdMovedEnv, droppedCmdMovedDefault))
	if err != nil {
		return c.die(droppedCmdStop, "dropped-lines: "+droppedCmdMovedEnv+" must be a whole number of seconds")
	}
	code := refsStopped(func(stop context.Context) int {
		res := merge.DroppedCmd(droppedCmdDeps(c, repo, host, stop), droppedCmdOpts(c, wait), c.args)
		out, errs := droppedCmdText(res)
		if _, err := io.WriteString(c.stdout, out); err != nil {
			return droppedCmdStop
		}
		_, _ = io.WriteString(c.stderr, errs)
		return res.Code
	})
	if code != 0 && code != 1 {
		return droppedCmdStop
	}
	return code
}

// droppedCmdDeps are DroppedCmd's reads for the frame's project: git and gh through repo and host, under
// stop, with the refs deleted by a git no stop ends; the check's --pr reads through them too, each gh
// read ended by stop as well as its own bound; the origin
// read with red_scan.go's memory of names; and events.tsv's base-merged and base-resolved lines, one
// that cannot be read recording no base_resolved merge, as bash's base_resolved failed then.
func droppedCmdDeps(c *call, repo func(context.Context) iface.Repo, host iface.CodeHost, stop context.Context) merge.DroppedCmdDeps {
	g := repo(stop)
	return merge.DroppedCmdDeps{
		Fetch: merge.PRFetchDeps{Repo: g, Drop: repo(context.Background()), Host: host, Nap: clock.Nap, Stop: stop,
			RepoDir: func(name string) (string, error) {
				return base.RepoDir(c.store, c.frame.project, c.frame.setting(reposDirKey), name)
			}},
		// The check's gh reads bound themselves from no context of the caller's, so watchHost ends each with
		// stop too: gh runs in a group of its own, which no signal to the command's group reaches.
		Check: merge.DroppedDeps{Repo: g, Host: watchHost{host: host, ctx: stop}, Parents: stackparents.Parents},
		Origin: merge.OriginReads{Repo: g, Host: host, Stop: stop,
			Kept: func(origin string) string { return redScanKept(c, origin) },
			Keep: func(origin, own string) { redScanKeep(c, origin, own) }},
		BaseMerged: func(sha string) bool { return eventreads.BaseMerged(c.store, c.frame.eventsLog, "", sha) },
		BaseResolved: func(sha string) bool {
			found, err := eventreads.BaseResolved(c.store, c.frame.eventsLog, sha)
			return err == nil && found
		},
	}
}

// droppedCmdOpts are DroppedCmd's settings: the frame's project and board, wait (BASE_MOVED_WAIT's
// seconds), the fetch's bound from SWARM_DROPPED_FETCH_WAIT (within's seconds, or an @<epoch> deadline),
// read as the fetch starts, droppedCmdGitMin, and refs named for this process's pid, as bash's were for
// swarm.sh's.
func droppedCmdOpts(c *call, wait int) merge.DroppedCmdOpts {
	spec := droppedCmdEnv(droppedCmdFetchEnv, droppedCmdFetchDefault)
	return merge.DroppedCmdOpts{Project: c.frame.project, BoardRel: c.frame.boardRel, BoardInRepo: c.frame.boardInRepo,
		Wait: wait, Fetch: func() time.Duration {
			bound, ok := reportwindow.Bound(spec, clock.Real())
			if !ok {
				return 0 // the deadline has passed: within starts no fetch
			}
			return bound
		}, FetchSpec: spec, GitMin: droppedCmdGitMin, ID: strconv.Itoa(os.Getpid())}
}

// droppedCmdEnv is the variable name's value, or def when it is unset or empty, as ${name:-def} reads it.
func droppedCmdEnv(name, def string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return def
}

// droppedCmdText is what the command prints for res: its lines on stdout, one a line, and each stop line
// on stderr after "swarm: ".
func droppedCmdText(res merge.DroppedCmdResult) (stdout, stderr string) {
	if len(res.Lines) > 0 {
		stdout = strings.Join(res.Lines, "\n") + "\n"
	}
	var errs strings.Builder
	for _, l := range res.Stderr {
		_, _ = fmt.Fprintln(&errs, droppedCmdDie+l)
	}
	return stdout, errs.String()
}
