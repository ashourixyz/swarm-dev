package main

// pull_forward.go is the _pull-forward entry: bash's pull_forward (bin/lib/merge.sh) runs it in one
// binary_run line for its git step, so internal/merge's PullForward is the one copy of those rules.
// The story lookup and the tell to the builder, with its nudged: and warning lines, stay in bash.

import (
	"context"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/eventreads"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/merge"
	"github.com/redscaresu/swarm-dev/internal/reportwindow"
)

// pullForwardArgs is how many arguments the entry takes: <slug> <worktree> <old> <new> <branch> <base>
// <fetch wait>.
const pullForwardArgs = 7

// pullForwardTell starts the line that says the worktree was left as it is, and why; the message for
// the builder follows it.
const pullForwardTell = "tell: "

// pullForwardRepo is the git the entry runs through, its group killed whole at its bound or stop's end.
func pullForwardRepo(stop context.Context) iface.Repo { return git.Repo{Group: true, Stop: stop} }

func init() {
	register("_pull-forward", entry{needsFrame: true, run: func(c *call) int { return pullForwardEntry(c, pullForwardRepo) }})
}

// pullForwardEntry is `_pull-forward <slug> <worktree> <old> <new> <branch> <base> <fetch wait>`:
// merge.PullForward on the worktree, the fetch within <fetch wait> (within's seconds, or an @<epoch>
// deadline; PULL_FORWARD_WAIT), and base_resolved read from the frame's events.tsv (one it cannot read
// names no head, as bash's ! base_resolved read it). It prints nothing when there was nothing to do,
// the pulled: line when it fast-forwarded the worktree, or `tell: <why>` and then the two lines of the
// message for the builder; and exits 0. A wrong number of arguments exits exitUsage with the line on
// stderr. A TERM, HUP or INT kills git's group and exits 128 plus its number (refsStopped).
func pullForwardEntry(c *call, repo func(context.Context) iface.Repo) int {
	if len(c.args) != pullForwardArgs {
		return c.die(exitUsage, "_pull-forward takes <slug> <worktree> <old> <new> <branch> <base> <fetch wait>, and was given "+
			strconv.Itoa(len(c.args))+" argument(s)")
	}
	wait, ok := reportwindow.Bound(c.args[6], clock.Real())
	if !ok {
		wait = 0 // the deadline has passed: within starts no fetch
	}
	a := merge.PullForwardArgs{Slug: c.args[0], Worktree: c.args[1], Old: c.args[2], New: c.args[3],
		Branch: c.args[4], Base: c.args[5], Wait: wait} // outcome-scan: ok the entry's own arguments, no file
	return refsStopped(func(stop context.Context) int {
		r := merge.PullForward(merge.PullForwardDeps{Repo: repo(stop), Store: c.store,
			BaseResolved: func(head string) bool {
				found, err := eventreads.BaseResolved(c.store, c.frame.eventsLog, head)
				return err == nil && found
			}}, a)
		if stop.Err() != nil {
			return 1 // refsStopped gives the signal's code
		}
		if err := pullForwardPrint(c.stdout, r); err != nil {
			return c.die(1, "_pull-forward: cannot print: "+err.Error())
		}
		return 0
	})
}

// pullForwardPrint writes r as the entry prints it: nothing, the pulled: line, or the tell: line and
// the message.
func pullForwardPrint(w io.Writer, r merge.PullForwardResult) error {
	var err error
	switch {
	case r.Pulled != "":
		_, err = fmt.Fprintln(w, r.Pulled)
	case r.Why != "":
		_, err = io.WriteString(w, pullForwardTell+r.Why+"\n"+strings.Join(r.Tell, "\n")+"\n")
	}
	return err
}
