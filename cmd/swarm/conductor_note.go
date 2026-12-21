package main

// The _conductor-note entry: what bash's conductor_note was, one note to a group's conductor once a PR
// has merged or a story is in review, through internal/conductornote's Note. The merges' notes run Note
// in their own processes (_story-note, _ready-tell); newConductorNote is their Deps too.

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/herdr"
	"github.com/redscaresu/swarm-dev/internal/agentnames"
	"github.com/redscaresu/swarm-dev/internal/boardstate"
	"github.com/redscaresu/swarm-dev/internal/conductornote"
	"github.com/redscaresu/swarm-dev/internal/drive"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/next"
)

const (
	// conductorNoteWaitEnv bounds each herdr call of a note, conductorNoteWaitDefault
	// (HERDR_LIST_WAIT, bin/lib/merge.sh) without it.
	conductorNoteWaitEnv     = "SWARM_NOTE_HERDR_WAIT"
	conductorNoteWaitDefault = 30 * time.Second
	// conductorNoteFinishEnv and conductorNoteWhatEnv are conductor_note's NOTE_FINISH and NOTE_WHAT.
	conductorNoteFinishEnv = "NOTE_FINISH"
	conductorNoteWhatEnv   = "NOTE_WHAT"
	conductorNoteKind      = "note"
)

func init() {
	register("_conductor-note", entry{needsFrame: true, run: conductorNoteCmd})
}

// conductorNoteCmd is `_conductor-note <group> <note-file> [slugs]`, with NOTE_FINISH and NOTE_WHAT from
// the environment: conductornote.Note over herdr from PATH and the Go tell in this process. A herdr that
// cannot list its agents, or a tell that fails, is a warning on stdout, so it exits 0; exitUsage for
// other arguments.
func conductorNoteCmd(c *call) int {
	signalsKeepBackground()
	if len(c.args) < 2 || len(c.args) > 3 || c.args[0] == "" || c.args[1] == "" {
		return c.die(exitUsage, "_conductor-note takes <group> <note-file> [slugs], and was given "+strconv.Itoa(len(c.args))+" argument(s)")
	}
	d, err := newConductorNote(c)
	if err != nil {
		return c.die(exitUsage, "_conductor-note: "+err.Error())
	}
	conductornote.Note(d, conductornote.Request{
		Group: c.args[0], File: c.args[1], Ready: tellArg(c.args, 2),
		Finish: os.Getenv(conductorNoteFinishEnv) != "", What: os.Getenv(conductorNoteWhatEnv),
	})
	return 0
}

// newConductorNote is Note's Deps for the run c: herdr from PATH, the board, and the Go tell.
func newConductorNote(c *call) (conductornote.Deps, error) {
	state, err := c.frame.stateDir()
	if err != nil {
		return conductornote.Deps{}, err
	}
	st, ok := c.store.(iface.StampStore)
	if !ok {
		return conductornote.Deps{}, errors.New("the store cannot make a temp file (iface.StampStore)")
	}
	return conductornote.Deps{
		Store: st, Agents: herdr.Runner{Group: true}.Agents, Bound: boundEnv(conductorNoteWaitEnv, conductorNoteWaitDefault),
		Own:       func() []string { return agentnames.OwnPanes(c.store, state) },
		Conductor: func(group string) string { return conductorNoteName(c, group) },
		Report: func(name string) string {
			return boardstate.ConductorReport(c.frame.project, func(n string) string { return closeIdleConductEpic(c, n) }, name)
		},
		WorkLeft: func(group string) bool { return conductorNoteWorkLeft(c, group) },
		Tell:     func(name, file string, bound time.Duration) int { return conductorNoteTell(c, name, file, bound) },
		Say:      func(line string) { _, _ = fmt.Fprintln(c.stdout, line) },
		Tmp:      nextTmpDir(),
	}, nil
}

// conductorNoteName is group_conductor <group>: - is the backlog's conductor.
func conductorNoteName(c *call, group string) string {
	if group == "-" {
		return drive.BacklogConductor(c.frame.project)
	}
	return next.FrontConductor(group)
}

// conductorNoteWorkLeft is agent_work_left <group>, as `_next-form agent-work-left` answers it.
func conductorNoteWorkLeft(c *call, group string) bool {
	w, err := newNextWire(c, nextMode{})
	if err != nil {
		return true // not known, so the note does not say the group is finished
	}
	defer w.close(false)
	code := nextFormWorkLeftRun(w, []string{group})
	w.flush()
	return code == 0
}

// conductorNoteTell is `_tell --herdr-wait <bound> <name> note <file>` in this process, as bash ran it in
// a background job: stdin on /dev/null, and its die and its event fields its own, never the command's.
func conductorNoteTell(c *call, name, file string, bound time.Duration) int {
	t := *c
	t.stdin, t.frame.dieFile, t.frame.fieldsFile = nil, "", ""
	return (&tellWire{c: &t, wait: bound}).run([]string{name, conductorNoteKind, file})
}
