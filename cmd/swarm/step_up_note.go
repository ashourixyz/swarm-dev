package main

// newStepUpNote is internal/stepup's NoteDeps for a run: step_up_note's reads and its tell, wired to the
// board, herdr from PATH and bin/swarm.sh. No entry registers here: the step-up's entries pass it to
// their run functions.

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/herdr"
	"github.com/redscaresu/swarm-dev/internal/agentnames"
	"github.com/redscaresu/swarm-dev/internal/boardstate"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/conductor"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/stepup"
)

const (
	// stepUpNoteStories and stepUpNoteExt make a story's file: <board>/stories/<slug>.md.
	stepUpNoteStories = "/stories/"
	stepUpNoteExt     = ".md"
	// stepUpNoteTell and stepUpNoteKind are the tell the note runs: swarm.sh tell <name> note <file>.
	stepUpNoteTell = "tell"
	stepUpNoteKind = "note"
)

// newStepUpNote is stepup.Note's deps for the run c: the story's epic from its front matter, the
// conductor's name and report read in process, herdr's agent list from PATH cut at the bound Note
// gives (its whole group killed, as within kills it), this project's panes, and the tell as `swarm.sh
// tell <name> note <file>` cut at the time Note gives it, its stdout on c's stderr, since a caller reads
// the step-up's stdout. It fails when binary_run set no state dir or the store makes no temp file.
func newStepUpNote(c *call) (stepup.NoteDeps, error) {
	state, err := c.frame.stateDir()
	if err != nil {
		return stepup.NoteDeps{}, err
	}
	st, ok := c.store.(iface.StampStore)
	if !ok {
		return stepup.NoteDeps{}, errors.New("the store cannot make a temp file (iface.StampStore)")
	}
	return stepup.NoteDeps{
		Store:     st,
		Epic:      func(slug string) string { return stepUpNoteEpic(c, slug) },
		Conductor: func(group string) string { return conductor.Name(c.frame.project, group) },
		Report: func(name string) string {
			return boardstate.ConductorReport(c.frame.project, func(n string) string { return conductorEpic(c, n) }, name)
		},
		Agents: herdr.Runner{Group: true, Ctx: c.ctx}.Agents,
		Own:    func() []string { return agentnames.OwnPanes(c.store, state) },
		Tell: func(name, file string, bound time.Duration) int {
			return c.bridgeFor(bound, c.stderr, stepUpNoteTell, name, stepUpNoteKind, file)
		},
		Now:  clock.Real, // a deadline, as bash's SECONDS: real time, whatever a test pins the clock to
		Warn: func(line string) { _, _ = fmt.Fprintln(c.stderr, line) },
		Tmp:  nextTmpDir(),
	}, nil
}

// stepUpNoteEpic is `fm <board>/stories/<slug>.md epic 2>/dev/null || e=""`: the story's epic, "" for
// none or a story that cannot be read.
func stepUpNoteEpic(c *call, slug string) string {
	r := frontmatter.Reader{Store: c.store, Board: c.frame.board, ProjectDir: c.frame.project}
	out, _, err := r.FM(c.frame.board+stepUpNoteStories+slug+stepUpNoteExt, "epic")
	if err != nil {
		return ""
	}
	return strings.TrimRight(string(out), "\n")
}
