package main

// The _note-wake entry: note_wake_later's background check (bin/lib/agents.sh, until tell-switch), which
// wakes a conductor once the minute after a note is up, through internal/notes' Run. tell's Go starts it
// detached (cmd/swarm/tell.go's noteDeps).

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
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
	// noteWakeUpgradeHerdr hands `_upgrade-state` the list the Go read, as lifecycle.sh's upgrade_herdr reads it.
	noteWakeUpgradeHerdr = "UPGRADE_HERDR"
	noteWakeTmp          = "swarm-wake-*"
	noteWakeAgentsFile   = "agents"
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

// deps are Run's reads and writes: the real clock, tells' note_lock, herdr, and tell-arms' bash arms.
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

// arm runs the bash arm name with args on c, its stdout to stdout, and gives its exit code: bounded at
// --herdr-wait when there is one, so a cut gives bridgeCutExit.
func (w noteWakeWire) arm(c *call, stdout io.Writer, name string, args ...string) int {
	if w.wait == 0 {
		return c.swarm(stdout, name, args...)
	}
	return c.bridgeFor(w.wait, stdout, name, args...)
}

// read is arm's stdout less its trailing newlines, as $( ) takes it, and whether the bound cut it.
func (w noteWakeWire) read(c *call, name string, args ...string) (string, bool) {
	var b bytes.Buffer
	cut := w.arm(c, &b, name, args...) == bridgeCutExit && w.wait > 0
	return strings.TrimRight(b.String(), "\n"), cut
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

// upgradeState is the `_upgrade-state` arm. With --herdr-wait the arm gets the list the Go read within
// it as UPGRADE_HERDR and runs bounded at it; a list or arm that bound cuts gives cut.
func (w noteWakeWire) upgradeState(name, pane string) (string, bool) {
	if w.wait == 0 {
		return w.read(w.c, "_upgrade-state", name, pane)
	}
	list, err := w.list()
	if err != nil {
		return "", true
	}
	c := w.c.bridgeWith(bridgeVars{set: []string{noteWakeUpgradeHerdr + "=" + strings.TrimRight(string(list), "\n")}})
	return w.read(c, "_upgrade-state", name, pane)
}

// between is between_turns <name>, through `_next-reads between` over a list the Go read, as next asks
// it. A list that cannot be read or handed over, a failed or cut run, is not between turns.
func (w noteWakeWire) between(name string) bool {
	list, err := w.list()
	if err != nil {
		return false
	}
	dir, err := w.c.store.MkdirTemp("", noteWakeTmp)
	if err != nil {
		return false
	}
	defer func() { _ = w.c.store.RemoveAll(dir) }()
	f := filepath.Join(dir, noteWakeAgentsFile)
	if w.c.store.WriteFile(f, list) != nil {
		return false
	}
	c := w.c.bridgeWith(bridgeVars{set: []string{nextArmsAgentsEnv + "=" + f, envReportEnd + "=", envReportSkip + "="}})
	yes, err := nextArmsBetweenRead(func(stdout io.Writer, args ...string) int {
		return w.arm(c, stdout, "_"+nextReadsForm, args...)
	}, name)
	return err == nil && yes
}

// conductEpic is the `_conduct-epic` arm: the epic the conductor is for, backlog for the backlog's.
func (w noteWakeWire) conductEpic(name string) string {
	out, _ := w.read(w.c, "_conduct-epic", name)
	return out
}
