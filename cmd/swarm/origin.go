package main

// origin.go is the _origin-repo entry: bash's origin_repo (bin/lib/merge.sh) runs it in one binary_run
// line, so internal/merge's OriginRepo is the one copy of its rules for story_elsewhere and merge_pr, and
// for the dropped-lines command and fix_main.go's newFixMain, which run it in-process.

import (
	"context"
	"fmt"
	"strconv"

	"github.com/redscaresu/swarm-dev/internal/adapter/gh"
	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/merge"
	"github.com/redscaresu/swarm-dev/internal/reportwindow"
)

// originArgs is how many arguments the entry takes: <wait>.
const originArgs = 1

// originHost is the gh the entry reads through: in a process group of its own, which the end of the
// wait kills whole, as within killed gh and all it ran.
var originHost iface.CodeHost = gh.Host{Group: true}

// originRepo is the git the entry reads through, its group killed whole at its bound or stop's end.
func originRepo(stop context.Context) iface.Repo { return git.Repo{Group: true, Stop: stop} }

func init() {
	register("_origin-repo", entry{needsFrame: true, run: func(c *call) int { return originEntry(c, originRepo, originHost) }})
}

// originEntry is the _origin-repo entry, `<wait>`: origin_repo for the frame's project, gh's read
// within <wait> (within's seconds, or an @<epoch> deadline; BASE_MOVED_WAIT). It prints the name, lower
// case, and exits 0; or prints origin_repo's line (none for no origin) and exits 1. The memory of names
// is red_scan.go's redScanKept and redScanKeep, their one copy. A wrong number of arguments exits 1 with
// the line on stderr, as a failure every caller reads. A TERM, HUP or INT kills gh's group and exits
// 128 plus its number (refsStopped), as within did.
func originEntry(c *call, repo func(context.Context) iface.Repo, host iface.CodeHost) int {
	if len(c.args) != originArgs {
		return c.die(1, "_origin-repo takes <wait>, and was given "+strconv.Itoa(len(c.args))+" argument(s)")
	}
	limit := c.args[0]
	wait, ok := reportwindow.Bound(limit, clock.Real())
	if !ok {
		wait = 0 // the deadline has passed: within starts no gh
	}
	return refsStopped(func(stop context.Context) int {
		name, cause := merge.OriginRepo(merge.OriginReads{
			Repo: repo(stop), Host: host, Stop: stop,
			Kept: func(origin string) string { return redScanKept(c, origin) },
			Keep: func(origin, own string) { redScanKeep(c, origin, own) },
		}, c.frame.project, wait)
		if stop.Err() != nil {
			return 1 // refsStopped gives the signal's code
		}
		if cause != nil {
			if line := cause.Words(limit); line != "" {
				_, _ = fmt.Fprintln(c.stdout, line)
			}
			return 1
		}
		if _, err := fmt.Fprintln(c.stdout, name); err != nil {
			return 1
		}
		return 0
	})
}
