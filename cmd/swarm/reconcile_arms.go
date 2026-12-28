package main

import (
	"bytes"
	"io"
	"strconv"

	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/restack"
	"github.com/redscaresu/swarm-dev/internal/tell"
)
import "github.com/redscaresu/swarm-dev/internal/idleclose"

// The rules reconcile's and review's Go call and do not own: the restack, a dispatch arm of bin/swarm.sh
// run through bridge(), and the pull and the close waiter's start, which are Go now. What each prints goes
// to the call's stdout and stderr, and a func gives its exit code. The arm goes when its rule is Go.

// What reconcile's and review's Go call that was a dispatch arm of bin/swarm.sh. The restack and the pull
// run in this process. The close's start is a bash rule still, run through bridge(): what its arm prints
// goes to the call's stdout and stderr, and its func gives the arm's exit code.

// reconcileArmsRestack is d, the reads r's rules share, with the rest of what restack.Children needs. The
// guard's record is `_stack-allow add` and the tell `_tell <child> nudge <file>`, each in this process
// with no stdin and no die or fields file, so a refusal ends that one alone and never becomes reconcile's
// outcome. The record's own line is dropped, as Children says one. A signal does not cut a tell, so one
// that went is recorded and is not sent again. One that failed after a signal ends the run with no
// record, and the next reconcile tells the child.
func reconcileArmsRestack(r *reconcileRun, d restack.Deps) restack.Deps {
	quiet := func(out io.Writer) *call {
		c := *r.call
		c.stdin, c.stdout, c.stderr, c.frame.dieFile, c.frame.fieldsFile = nil, out, out, "", ""
		return &c
	}
	d.Branches = r.frame.setting(baseBranchesKey)
	d.Allow = func(child, branch string) bool {
		return stackAllowAddRun(quiet(io.Discard), child, []string{branch}) == 0
	}
	d.Tell = func(child, file string) (string, int) {
		var printed bytes.Buffer
		code := (&tellWire{c: quiet(&printed)}).run([]string{child, tell.KindNudge, file})
		if code != 0 {
			r.here()
		}
		return printed.String(), code
	}
	d.Now, d.Out, d.Err = clock.Real, r.stdout, r.stderr
	return d
}

// reconcileArmsPull is the pull of the main checkout, the _pull-board-repo entry's wiring in-process
// (pullBoard). On a pull that fails, why says why, which the caller says in its own die, so it is not
// printed here.
func reconcileArmsPull(c *call) (code int, why string) { return pullBoard(c) }

// reconcileArmsCloseIdleStart starts the waiter that closes pane once pid has exited and name's turn has
// ended (idleclose.Start), from the project's root, never this command's folder: a merge run in the
// story's worktree removes that worktree (internal/clearbuild) right after, and from a deleted folder
// `claude agents` fails, so every poll would read unknown and the pane would never close. A call whose
// context has ended starts nothing. A frame without the close fields exits exitUsage.
func reconcileArmsCloseIdleStart(c *call, name, pane string, pid int) int {
	if c.readCtx().Err() != nil {
		return bridgeCutExit
	}
	dir, err := c.frame.closingDir()
	if err != nil {
		return c.die(exitUsage, err.Error())
	}
	secs, err := c.frame.frameStartField(frameEnvCloseIdleSeconds)
	if err != nil {
		return c.die(exitUsage, err.Error())
	}
	return idleclose.Start(idleclose.StartDeps{Store: c.store, Out: c.stdout, Err: c.stderr, Dir: dir, IdleSecs: secs,
		Run: func(log string, args ...string) (int, error) {
			return c.bridgeOrphan(log, c.frame.project, "_close-when-idle", args...)
		}}, name, pane, pid)
}
