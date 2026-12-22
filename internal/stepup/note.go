// This file holds step_up_note (bin/lib/lifecycle.sh): the note a failed step-up sends the story's
// conductor, so one whose builder a review agent's tell stepped up hears of it. Nothing runs it yet.

package stepup

import (
	"fmt"
	"time"

	"github.com/redscaresu/swarm-dev/internal/agentnames"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// NoteWait is STEP_UP_NOTE_WAIT: how long the list read and the tell may take together. The note runs
// under the story's step-up lock, so a hung herdr must not hold that, or the caller's tell, longer.
const NoteWait = 120 * time.Second

const (
	// noteBacklog is the group whose conductor a story with no epic has.
	noteBacklog = "backlog"
	// noteTemp is the note's file: <NoteDeps.Tmp>/swarm-note.<random>, as mktemp names it.
	noteTemp = "/swarm-note"
	// noteCut is the status within gives a tell it cut at its time.
	noteCut = 142
	// noteFloor is within's least time: a tell with less left still gets it.
	noteFloor = time.Second
)

// NoteDeps is what Note reads and does.
type NoteDeps struct {
	// Store checks for the conductor's report and makes and removes the note's file.
	Store iface.StampStore
	// Epic is the story's epic: its front matter's epic:, "" for none or a story that cannot be read.
	Epic func(slug string) string
	// Conductor is conductor_name: the name of a group's conductor (an epic, or the backlog).
	Conductor func(group string) string
	// Report is conductor_report: where the named conductor writes its report.
	Report func(name string) string
	// Agents is herdr's agent list, cut at bound.
	Agents func(bound time.Duration) ([]byte, error)
	// Own is own_panes: this project's panes.
	Own func() []string
	// Tell is swarm.sh tell <name> note <file>, cut at bound (within), and its exit status: noteCut
	// when it was cut.
	Tell func(name, file string, bound time.Duration) int
	// Now is the clock the time left is read on.
	Now func() time.Time
	// Warn prints one line on stderr.
	Warn func(line string)
	// Tmp is ${TMPDIR:-/tmp}.
	Tmp string
}

// Note is step_up_note <slug> <why>: it tells the story's conductor (its epic's, else the backlog's)
// that slug's step-up failed for why, and how the lead resumes it, as a note. Nothing is sent once the
// conductor has written its report (nobody reads its inbox), or when herdr's list holds no agent of
// that name in one of this project's panes. The list and the tell share NoteWait: the tell gets what
// the list left. A list that cannot be read, a temp file that cannot be made, a tell over the wait and
// one that fails are each warned of; none changes how the step-up ends.
func Note(d NoteDeps, slug, why string) {
	start := d.Now()
	group := d.Epic(slug)
	if group == "" {
		group = noteBacklog
	}
	name := d.Conductor(group)
	if d.Store.IsFile(d.Report(name)) {
		return
	}
	notNoted := name + " was not noted that " + slug + "'s step-up failed"
	listed, err := noteListed(d, name)
	if err != nil {
		d.Warn("warning: " + notNoted + " (herdr's agent list could not be read); wait --lead still tells the lead")
	}
	if !listed {
		return
	}
	left := NoteWait - d.Now().Sub(start)
	file, err := d.Store.CreateTemp(d.Tmp+noteTemp, []byte(noteText(slug, why)))
	if err != nil {
		d.Warn("warning: " + notNoted + " (mktemp failed)")
		return
	}
	rc := d.Tell(name, file, max(left, noteFloor))
	_ = d.Store.Remove(file) // as rm -f: a note left in the temp folder fails nothing
	switch rc {
	case 0:
	case noteCut:
		d.Warn(fmt.Sprintf("warning: %s (it took over %ds); wait --lead still tells the lead", notNoted, int(NoteWait/time.Second)))
	default:
		d.Warn(fmt.Sprintf("warning: %s (exit %d); wait --lead still tells the lead", notNoted, rc))
	}
}

// noteListed is step_up_note's read of herdr's list, cut at NoteWait: whether it holds name in one of
// this project's panes. The error is a list that could not be read or was cut, or one the bash's json
// expression raised on.
func noteListed(d NoteDeps, name string) (bool, error) {
	list, err := d.Agents(NoteWait)
	if err != nil {
		return false, err
	}
	pane, err := agentnames.Field(list, d.Own(), agentnames.Query{Name: name, Field: agentnames.FieldPane})
	return pane != "", err
}

// noteText is the note, word for word.
func noteText(slug, why string) string {
	return "swarm.sh sent this note itself, on a failed step-up; the lead may not know of it yet.\n\n" +
		slug + "'s step-up failed after its builder was closed (" + why + "). wait --lead tells the lead, whose exit is swarm.sh step-up --resume " +
		slug + " once the cause is fixed. Leave " + slug + " alone: do not close, retry, tell or list it.\n"
}
