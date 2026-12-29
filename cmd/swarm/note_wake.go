package main

// The _note-wake entry: note_wake_later's background check (bin/lib/agents.sh, until tell-switch), which
// wakes a conductor once the minute after a note is up, through internal/notes' Run. tell's Go starts it
// apart from its own pane and folder (cmd/swarm/tell.go's startCheck).

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/herdr"
	"github.com/redscaresu/swarm-dev/internal/agentnames"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/notes"
	"github.com/redscaresu/swarm-dev/internal/prompt"
	"github.com/redscaresu/swarm-dev/internal/tells"
)

const (
	noteWakeUsage = "_note-wake takes [--herdr-wait <secs>] <name> <base> <token>"
	// noteWakeWaitFlag gives the caller's bound on herdr, whole seconds of at least 1.
	noteWakeWaitFlag = "--herdr-wait"
	// noteWakeSecsEnv sets NOTE_WAKE_SECS, noteWakeSecsDefault without it.
	noteWakeSecsEnv     = "SWARM_NOTE_WAKE_SECS"
	noteWakeSecsDefault = 60
	// noteWakeListWait bounds herdr's agent list with no --herdr-wait: TELL_LIST_WAIT's value.
	noteWakeListWait = 30 * time.Second
)

func init() {
	register("_note-wake", entry{needsFrame: true, run: noteWakeCmd})
}

// noteWakeWire fills notes.Deps for one check. wait is --herdr-wait, 0 with none.
type noteWakeWire struct {
	c     *call
	wait  time.Duration
	state string
}

// noteWakeCmd is `_note-wake [--herdr-wait <secs>] <name> <base> <token>`: notes.Run for the conductor
// name, its inbox base, and the token its base.later holds. It writes no outcome, as the detached start
// drops its output, and exits 0; exitUsage for other arguments, a bad --herdr-wait or a
// SWARM_NOTE_WAKE_SECS that is no whole number. Started as a background job (the tell's), it keeps
// SIGQUIT ignored with SIGINT (signalsKeepBackground), so its herdr calls run with both ignored, as
// the subshell bash's note_wake_later forked did.
func noteWakeCmd(c *call) int {
	signalsKeepBackground()
	args := c.args
	w := noteWakeWire{c: c}
	if len(args) > 1 && args[0] == noteWakeWaitFlag {
		n, err := strconv.Atoi(args[1])
		if err != nil || n < 1 {
			return c.die(exitUsage, "_note-wake: --herdr-wait is "+strconv.Quote(args[1])+", not whole seconds of at least 1")
		}
		w.wait, args = time.Duration(n)*time.Second, args[2:]
	}
	if len(args) != 3 {
		return c.die(exitUsage, noteWakeUsage+", and was given "+strings.Join(c.args, " "))
	}
	secs := noteWakeSecsDefault
	if v := os.Getenv(noteWakeSecsEnv); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 {
			return c.die(exitUsage, "_note-wake: "+noteWakeSecsEnv+" is "+strconv.Quote(v)+", not whole seconds")
		}
		secs = n
	}
	state, err := c.frame.stateDir()
	if err != nil {
		return c.die(exitUsage, "_note-wake: "+err.Error())
	}
	w.state = state
	notes.Run(w.deps(secs), args[0], args[1], args[2])
	return 0
}

// deps are Run's reads and writes: the real clock, tells' note_lock, herdr, and the conductor's state and turn
// read in process.
func (w noteWakeWire) deps(secs int) notes.Deps {
	dir := tells.Dir{Store: w.c.store, Now: clock.Real, Sleep: clock.Sleep}
	return notes.Deps{
		Store: w.c.store, Now: clock.Real, Sleep: clock.Sleep, Project: w.c.frame.project, WakeSecs: secs,
		Lock: dir.Lock, Unlock: dir.Unlock,
		UpgradeState: w.upgradeState, Between: w.between, ConductEpic: w.conductEpic, Pane: w.pane,
		Deliver: func(name, pane, text string) error { return prompt.DeliverOnce(herdr.Runner{}, name, pane, text) },
		Say:     func(line string) { _, _ = fmt.Fprintln(w.c.stderr, line) },
	}
}

// list is herdr's agent list, read within --herdr-wait, or noteWakeListWait with none.
func (w noteWakeWire) list() ([]byte, error) {
	bound := w.wait
	if bound == 0 {
		bound = noteWakeListWait
	}
	return herdr.Runner{Group: true}.Agents(bound)
}

// pane is agent_field <name> pane_id: the pane of this project's that holds name now, "" for none or a
// list that cannot be read.
func (w noteWakeWire) pane(name string) string {
	list, err := w.list()
	if err != nil {
		return ""
	}
	v, _ := agentnames.Field(list, agentnames.OwnPanes(w.c.store, w.state), agentnames.Query{Name: name, Field: agentnames.FieldPane})
	return v
}

// upgradeState is upgrade_state <name> <pane> in process (tell.go's tellState). With --herdr-wait it
// hands State the list the Go read within it, and each read runs bounded at it; a list or read that
// bound cuts gives cut.
func (w noteWakeWire) upgradeState(name, pane string) (string, bool) {
	var list []byte
	if w.wait > 0 {
		var err error
		if list, err = w.list(); err != nil {
			return "", true
		}
	}
	return tellState(w.c, list, w.wait, name, pane)
}

// between is between_turns <name> in process (nextBetween), over a list read for it. A list that cannot
// be read, or a read --herdr-wait cuts, is not between turns.
func (w noteWakeWire) between(name string) bool {
	list, err := w.list()
	if err != nil {
		return false
	}
	own := agentnames.OwnPanes(w.c.store, w.state)
	status, _ := agentnames.Field(list, own, agentnames.Query{Name: name, Field: agentnames.FieldStatus})
	if !nextTurnEnded(status) {
		return false
	}
	pane, _ := agentnames.Field(list, own, agentnames.Query{Name: name, Field: agentnames.FieldPane})
	ctx := w.c.readCtx()
	if w.wait > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, w.wait)
		defer cancel()
	}
	return nextBetween(w.c, herdr.Runner{Ctx: ctx}, list, name, pane, status)
}

// conductEpic is conduct_epic (conductorEpic): the epic the conductor is for, backlog for the backlog's.
func (w noteWakeWire) conductEpic(name string) string { return conductorEpic(w.c, name) }
