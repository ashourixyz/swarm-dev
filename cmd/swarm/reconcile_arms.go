package main

import (
	"bytes"
	"io"

	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/idleclose"
	"github.com/redscaresu/swarm-dev/internal/restack"
	"github.com/redscaresu/swarm-dev/internal/tell"
)

// What reconcile's and review's Go call that was a dispatch arm of bin/swarm.sh: the restack, the pull and
// the close waiter's start. Each runs in this process; what the pull and the start print goes to the call's
// stdout and stderr, and each gives its exit code.

// reconcileArmsRestack is d, the reads r's rules share, with the rest of what restack.Children needs. The
// guard's record is `_stack-allow add` and the tell a nudge of <file> to <child>, each in this process
// with no stdin and no die line or fields kept, so a refusal ends that one alone and never becomes
// reconcile's outcome. The record's own line is dropped, as Children says one. A signal does not cut a tell, so one
// that went is recorded and is not sent again. One that failed after a signal ends the run with no
// record, and the next reconcile tells the child.
func reconcileArmsRestack(r *reconcileRun, d restack.Deps) restack.Deps {
	quiet := func(out io.Writer) *call {
		c := *r.call
		c.stdin, c.stdout, c.stderr, c.kept = nil, out, out, nil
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
// printed here. One that went puts merged board edits in place, so the parents they gave a started story
// go in the guard's record (stackAllowLate), whose failure is said and is not the pull's.
func reconcileArmsPull(c *call) (code int, why string) {
	if code, why = pullBoard(c); code == 0 {
		stackAllowLate(c)
	}
	return code, why
}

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
