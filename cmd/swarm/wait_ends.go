package main

import (
	"io"
	"strconv"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/herdr"
	"github.com/redscaresu/swarm-dev/internal/bgtasks"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/sessions"
	"github.com/redscaresu/swarm-dev/internal/stall"
)

// The three forms _wait-ends takes, and how many arguments each takes with its form word.
const (
	waitEndsClaimForm   = "claim"
	waitEndsReleaseForm = "release"
	waitEndsCheckForm   = "check"
	waitEndsClaimArgs   = 4 // claim <name> <caller pane> <pid>, and release the same
	waitEndsCheckArgs   = 6 // check <name> <target> <slug|-> <agents.tsv> <projects>
)

// waitEndsNo is _wait-ends's exit code when a claim is held by another wait, or a check finds the
// wait goes on.
const waitEndsNo = 1

// waitEndsBound is how long herdr's agent list may take before the check reads it as unread.
const waitEndsBound = 10 * time.Second

// waitEndsDir is the folder under the project that holds the claims, one file per agent and pane.
const waitEndsDir = "/.swarm/stall-waits"

// waitEndsNone is the argument that says there is no story, or no caller pane.
const waitEndsNone = "-"

func init() {
	// bash's wait --stall ran it; the wait (wait.go) now claims and checks in process (waitEndsLine).
	register("_wait-ends", entry{needsFrame: true, run: func(c *call) int { return waitEndsCmd(c, herdr.Runner{}) }})
}

// waitEndsCmd is the _wait-ends entry, run by bash for a wait --stall in one of three forms:
//   - `claim <name> <caller pane> <pid>` makes the wait with <pid> the one wait --stall on <name> from
//     that pane (stall.WaitEndsClaimer, under <project>/.swarm/stall-waits). It exits 0, printing
//     nothing, when this wait holds the claim, and waitEndsNo with stall.WaitEndsHeldLine on stdout
//     when another that still runs, or is still taking it, holds it. A claim it cannot make is said on stderr, and exits 0:
//     the wait then runs unclaimed.
//   - `release <name> <caller pane> <pid>` removes that claim if <pid> holds it, and exits 0.
//   - `check <name> <target> <slug|-> <agents.tsv> <projects>` reads herdr's agent list once and
//     prints the line stall.WaitEnds gives, exiting 0, or exits waitEndsNo printing nothing when the
//     wait goes on. The story is <board>/stories/<slug>.md; the turn is over when bgtasks.Stopped
//     says so over the log of the session agents.tsv records for <name>, under <projects> as a glob.
//
// With another form, or another count of arguments, it exits exitUsage with one line.
func waitEndsCmd(c *call, runner iface.AgentRunner) int {
	usage := "_wait-ends takes claim|release <name> <caller pane> <pid>, or check <name> <target> <slug|-> <agents.tsv> <projects>, and was given "
	if len(c.args) == 0 {
		return c.die(exitUsage, usage+"no argument")
	}
	form := c.args[0]
	switch {
	case (form == waitEndsClaimForm || form == waitEndsReleaseForm) && len(c.args) == waitEndsClaimArgs:
		pid, err := strconv.Atoi(c.args[3])
		if err != nil || pid <= 0 {
			return c.die(exitUsage, "_wait-ends: <pid> is a positive number, not "+strconv.Quote(c.args[3]))
		}
		if form == waitEndsReleaseForm {
			return waitEndsRelease(c, pid)
		}
		return waitEndsClaim(c, pid)
	case form == waitEndsCheckForm && len(c.args) == waitEndsCheckArgs:
		return waitEndsCheck(c, runner)
	}
	return c.die(exitUsage, usage+strconv.Itoa(len(c.args))+" argument(s), the form "+strconv.Quote(form))
}

// waitEndsClaim is the claim form.
func waitEndsClaim(c *call, pid int) int {
	name := c.args[1]
	held, err := waitEndsClaimer(c, pid).Claim(name)
	if err != nil {
		// A stderr that fails to take the line leaves the wait to run unclaimed all the same.
		_, _ = io.WriteString(c.stderr, "swarm: wait --stall on "+name+" runs unclaimed: "+err.Error()+"\n")
		return 0
	}
	if held == 0 {
		return 0
	}
	_, _ = io.WriteString(c.stdout, stall.WaitEndsHeldLine(name, held)+"\n")
	return waitEndsNo
}

// waitEndsRelease is the release form: a claim it cannot remove is left for the next claim, which
// takes it over once its pid no longer runs.
func waitEndsRelease(c *call, pid int) int {
	_ = waitEndsClaimer(c, pid).Release(c.args[1])
	return 0
}

// waitEndsClaimer is the claimer for the call's pane (its args[2]) and pid, on the real clock.
func waitEndsClaimer(c *call, pid int) stall.WaitEndsClaimer {
	return stall.WaitEndsClaimer{Store: c.store, Dir: c.frame.project + waitEndsDir, Caller: c.args[2], Pid: pid, Now: clock.Real()}
}

// waitEndsCheck is the check form.
func waitEndsCheck(c *call, runner iface.AgentRunner) int {
	line := waitEndsLine(c, runner, c.args[1], c.args[2], c.args[3], c.args[4], c.args[5]) // outcome-scan: ok the entry's own arguments; c.args[4] names agents.tsv, and no events.tsv is read
	if line == "" {
		return waitEndsNo
	}
	_, _ = io.WriteString(c.stdout, line+"\n")
	return 0
}

// waitEndsLine is the check form's line, "" while the wait goes on: the wait entry (wait.go) asks it in
// process.
func waitEndsLine(c *call, runner iface.AgentRunner, name, target, slug, log, projects string) string {
	w := stall.WaitEndsWatch{Name: name, Target: target}
	there := true
	if slug != waitEndsNone && slug != "" {
		w.Story = slug
		there = c.store.IsFile(c.frame.board + "/stories/" + slug + ".md")
	}
	list, err := runner.Agents(waitEndsBound)
	if err != nil {
		list = nil
	}
	stopped := func(status string) bool {
		s := sessions.Sessions{Store: c.store, Projects: projects}
		lines, ok := s.Log(s.SessionID(log, name))
		if !ok {
			return false
		}
		done, err := bgtasks.Stopped(lines, status, runner)
		return err == nil && done
	}
	return stall.WaitEnds(w, list, there, stopped)
}
