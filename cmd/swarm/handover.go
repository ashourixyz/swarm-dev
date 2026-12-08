package main

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/handover"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// handoverArgs is how many arguments _handover takes:
// <out> <swarm> <memory> <checkout> <commit> <branch> <project>.
const handoverArgs = 7

// handoverFailed is _handover's exit on a wrong argument count, a clock it cannot read, or a copy or
// write that failed: 1, the exit of a Python traceback, which handover_report dies on.
const handoverFailed = 1

// handoverWhen is how snapshot.md and RESTORE.md give the time: strftime's "%Y-%m-%d %H:%M UTC".
const handoverWhen = "2006-01-02 15:04 UTC"

// handoverBreaks turns each line break in a failure's text into a space, so the failure is one line.
var handoverBreaks = strings.NewReplacer("\r\n", " ", "\n", " ", "\r", " ")

func init() {
	// handover_report (bin/lib/handover.sh) runs it in place of python3 and handover.py.
	register("_handover", entry{needsFrame: true, run: func(c *call) int { return handoverCmd(c, git.Repo{}, os.LookupEnv) }})
}

// handoverCmd is the _handover entry, which handover_report runs as
// `binary_run _handover <out> <swarm> <memory> <checkout> <commit> <branch> <project>`, once it has
// checked <out> and written board.patch there. It reads the time through clock.UTCNow, then runs
// handover.Write over repo, the store and env, and prints Write's line. With any other number of
// arguments it writes nothing and exits handoverFailed with one line, and so it does on a time it
// cannot read; on a copy or write that fails, what was written stays. Run by hand as
// `swarm.sh _handover`, it skips handover_report's checks on <out>, as python3 bin/lib/handover.py
// run by hand did.
func handoverCmd(c *call, repo iface.Repo, env handover.Env) int {
	if len(c.args) != handoverArgs {
		return c.die(handoverFailed, "_handover takes <out> <swarm> <memory> <checkout> <commit> <branch> <project>, and was given "+
			strconv.Itoa(len(c.args))+" argument(s)")
	}
	now, err := clock.UTCNow()
	if err != nil {
		return handoverFail(c, err)
	}
	a := c.args
	args := handover.Args{Out: a[0], Swarm: a[1], Memory: a[2], Checkout: a[3],
		Commit: a[4], // outcome-scan: ok the entry's fifth argument, the commit; it reads no file's columns
		Branch: a[5], Project: a[6]}
	line, err := handover.Write(handover.Deps{Repo: repo, Store: c.store, Env: env, When: now.Format(handoverWhen)}, args)
	if err != nil {
		return handoverFail(c, err)
	}
	if _, err := fmt.Fprintln(c.stdout, line); err != nil {
		return handoverFail(c, err)
	}
	return 0
}

// handoverFail stops the entry as die() does, with err as one line, and gives handoverFailed.
func handoverFail(c *call, err error) int {
	return c.die(handoverFailed, "_handover: "+handoverBreaks.Replace(err.Error()))
}
