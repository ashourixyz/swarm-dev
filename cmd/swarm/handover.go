package main

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/gh"
	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/herdr"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/handover"
	"github.com/redscaresu/swarm-dev/internal/reportwindow"
)

// handoverFailed is handover's exit on every failure: a wrong argument, an out folder it may not use,
// a board in no git repo, a clock it cannot read, or a copy or write that failed, as die gave it.
const handoverFailed = 1

// handoverWhen is how snapshot.md and RESTORE.md give the time: strftime's "%Y-%m-%d %H:%M UTC".
const handoverWhen = "2006-01-02 15:04 UTC"

// handoverWaitEnv sets how long each git, gh and herdr call may run, in within's seconds (at least 1);
// handoverWait is the bound without it, bash's HANDOVER_WAIT.
const (
	handoverWaitEnv = "SWARM_HANDOVER_WAIT"
	handoverWait    = 60 * time.Second
)

// handoverHerdrEnv is the variable herdr sets in its panes: herdr is asked for its agents only when it is 1.
const handoverHerdrEnv = "HERDR_ENV"

// handoverCopyHead starts the line a copy that failed prints first, its own error, as bash's
// `binary_run _handover` did before handover_report's own line.
const handoverCopyHead = "swarm: _handover: "

// handoverBreaks turns each line break in a failure's text into a space, so the failure is one line.
var handoverBreaks = strings.NewReplacer("\r\n", " ", "\n", " ", "\r", " ")

func init() {
	register("handover", entry{needsFrame: true, run: func(c *call) int {
		// gh runs in the project's folder whatever swarm.sh's cwd, as bash's `cd PROJECT_DIR` had it. Each
		// call runs in a group of its own that its bound kills whole, as within's did.
		d := handover.ReportDeps{Repo: git.Repo{Group: true}, Host: gh.Host{Dir: c.frame.project, Group: true}, Agents: herdr.Runner{Group: true}}
		return handoverCmd(c, d, os.Getenv)
	}})
}

// handoverCmd is `swarm.sh handover <dir> [--memory <dir>]`: handover.Report over d's git, gh and herdr,
// with the files, the copy of the project's store, the frame's board, project and board paths, HERDR_ENV, the
// bound and the clock filled in, then Report's two lines on stdout. Each failure is one die line and
// handoverFailed; a copy that failed prints its own error first, which is not kept.
func handoverCmd(c *call, d handover.ReportDeps, getenv func(string) string) int {
	paths, err := c.frame.boardPaths()
	if err != nil {
		return handoverFail(c, err)
	}
	now, err := clock.UTCNow()
	if err != nil {
		return handoverFail(c, err)
	}
	d.Store, d.Stderr, d.Board, d.Project, d.BoardPaths = c.store, c.stderr, c.frame.board, c.frame.project, paths
	d.HerdrEnv, d.Bound, d.When = getenv(handoverHerdrEnv), handoverBound(getenv), now.Format(handoverWhen)
	d.CopyStore = recordStore(c).CopyTo
	lines, err := handover.Report(d, c.args)
	if err != nil {
		return handoverFail(c, err)
	}
	if _, err := fmt.Fprintln(c.stdout, lines); err != nil {
		return handoverFail(c, err)
	}
	return 0
}

// handoverBound is SWARM_HANDOVER_WAIT read as within reads its seconds, or handoverWait when it is
// unset or empty.
func handoverBound(getenv func(string) string) time.Duration {
	v := getenv(handoverWaitEnv)
	if v == "" {
		return handoverWait
	}
	d, _ := reportwindow.Bound(v, clock.Real())
	return d
}

// handoverFail stops the entry as die() does, with err, and gives handoverFailed. A copy that failed has
// its own error printed first, as one line on stderr alone.
func handoverFail(c *call, err error) int {
	if copyErr, ok := errors.AsType[*handover.ReportCopyError](err); ok {
		_, _ = fmt.Fprintln(c.stderr, handoverCopyHead+handoverBreaks.Replace(copyErr.Err.Error()))
	}
	return c.die(handoverFailed, err.Error())
}
