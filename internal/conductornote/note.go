package conductornote

import (
	"fmt"
	"time"

	"github.com/redscaresu/swarm-dev/internal/agentnames"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/pyjson"
)

const (
	noteNoEpic = "-"          // board_ready's epic column for the stories with no epic, the backlog's
	noteTemp   = "swarm-note" // the finish: copy is <Deps.Tmp>/swarm-note.<random>
)

// Deps is what Note reads and does.
type Deps struct {
	Store iface.StampStore
	// Agents is herdr's agent list, cut at bound.
	Agents func(bound time.Duration) ([]byte, error)
	// Bound cuts off each herdr call: the list here and those the tell makes.
	Bound time.Duration
	// Own is own_panes: this project's panes.
	Own func() []string
	// Conductor is group_conductor: the name of a group's conductor.
	Conductor func(group string) string
	// Report is conductor_report: where the named conductor writes its report.
	Report func(name string) string
	// WorkLeft is agent_work_left: whether a story of the group is still an agent's.
	WorkLeft func(group string) bool
	// Tell sends file to the named conductor as a note, each herdr call cut at bound, and gives the
	// tell's exit code.
	Tell func(name, file string, bound time.Duration) int
	// Say prints one line on stdout.
	Say func(line string)
	// Tmp is ${TMPDIR:-/tmp}.
	Tmp string
}

// Request is one note.
type Request struct {
	Group  string // board_ready's epic column: an epic, or - for the backlog's
	File   string // the note
	Ready  string // the stories it says are ready, "" for none
	Finish bool   // NOTE_FINISH: end the note with the finish: line once the group has no agent work left
	What   string // NOTE_WHAT: what a warning says the conductor was not told, with no Ready; "" is "of the merge"
}

// Note sends r.File to the group's running conductor. With none running in a pane of this project's, or
// one that has written its report (nobody reads its inbox), it says so for r.Ready, or nothing without
// them. A herdr that cannot list its agents, or a tell that fails, is a warning: the PR has merged, or
// the story is in review, by now. The conductor's pane is read from one list, so a list that does not
// parse is a warning, never a conductor taken for gone.
func Note(d Deps, r Request) {
	name := d.Conductor(r.Group)
	what, later := "that "+r.Ready+" are ready", "it finds them on its next pass"
	if r.Ready == "" {
		what, later = r.What, "it reads the board on its next pass"
		if what == "" {
			what = "of the merge"
		}
	}
	list, err := d.Agents(d.Bound)
	if err != nil || !noteListed(list) {
		d.Say("warning: herdr cannot list its agents, so " + name + " was not told " + what)
		return
	}
	// A list Field raises on gives no pane, as agent_field printed nothing for it.
	pane, _ := agentnames.Field(list, d.Own(), agentnames.Query{Name: name, Field: agentnames.FieldPane})
	if pane == "" || d.Store.IsFile(d.Report(name)) {
		if r.Ready != "" {
			d.Say("ready now: " + r.Ready + " (" + noteGroupOf(r.Group) + "); no conductor runs for it yet")
		}
		return
	}
	file := r.File
	if r.Finish && !d.WorkLeft(r.Group) {
		file = noteFinish(d, r, name)
	}
	if code := d.Tell(name, file, d.Bound); code != 0 {
		d.Say(fmt.Sprintf("warning: could not note %s %s (exit %d); %s", name, what, code, later))
	}
	if file != r.File {
		_ = d.Store.Remove(file) // as rm -f: a copy left in the temp folder fails no note
	}
}

// noteListed is note_agents' check of herdr's answer: JSON whose result.agents is a list.
func noteListed(list []byte) bool {
	v, err := pyjson.Decode(list)
	if err != nil {
		return false
	}
	top, _ := v.(pyjson.Object)
	r, _ := top.Get("result")
	result, _ := r.(pyjson.Object)
	agents, _ := result.Get("agents")
	_, ok := agents.([]any)
	return ok
}

// noteFinish is a copy of r.File that ends with the finish: line, the conductor's cue to close its review
// agents left and write its report. It is a copy as a caller may send r.File to several conductors. When
// it cannot be made, that is a warning, and the note goes without the line.
func noteFinish(d Deps, r Request, name string) string {
	scope := "epic " + r.Group
	if r.Group == noteNoEpic {
		scope = "the backlog"
	}
	text, err := d.Store.ReadFile(r.File)
	if err == nil {
		var file string
		if file, err = d.Store.CreateTemp(d.Tmp+"/"+noteTemp, append(text, "finish: "+scope+" has no agent work left\n"...)); err == nil {
			return file
		}
	}
	d.Say("warning: could not add the finish: line, so " + name + " was not told " + scope + " has no agent work left")
	return r.File
}

// noteGroupOf is group_of: how a line names the group.
func noteGroupOf(group string) string {
	if group == noteNoEpic {
		return "with no epic"
	}
	return "of epic " + group
}
