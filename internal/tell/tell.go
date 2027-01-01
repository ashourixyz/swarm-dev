// Package tell is tell_agent (bin/lib/agents.sh): what a tell to an agent decides before it sends, and
// the send. The rules other packages own come in as funcs in Deps, which the wiring fills: the state
// reads and the queue's files (internal/tells), the queue (tell_queue, tell_unqueue, tell_claim), the
// findings gates and goal, the delivery, the note to a conductor, and review_pane.
package tell

import (
	"regexp"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/agentnames"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/panes"
	"github.com/redscaresu/swarm-dev/internal/report"
	"github.com/redscaresu/swarm-dev/internal/tells"
)

// ListWait is TELL_LIST_WAIT, HERDR_LIST_WAIT's value: how long tell's read of herdr's agent list may
// take when the caller gives no bound of its own.
const ListWait = 30 * time.Second

// The kinds of tell. Note goes only to a conductor.
const (
	KindFindings = "findings"
	KindNudge    = "nudge"
	KindResume   = "resume"
	KindNote     = "note"
)

// Why no agent, or no live one, can take a tell. A note refused for one goes to the lead with it.
const (
	whyNoAgent = "no agent this project started holds the name"
	whyEnded   = "its Claude session has ended (gone)"
	whyRetired = "it has retired"
)

// Unqueue's and Claim's codes, as tell_unqueue's and tell_claim's: 0 goes on, 1 is a lock not taken
// (or, for Claim, a newer tell first), 2 is this tell the older, 3 is a tell of the kind on its way.
const (
	CodeGo       = 0
	CodeLock     = 1
	CodeOlder    = 2
	CodeOnItsWay = 3
)

// The two senders tell_from names.
const (
	FromConductor = "conductor"
	FromReview    = "review"
)

// tellConductRetired is a retired conductor's name: conduct-<epic>-done, or -done<N>.
var tellConductRetired = regexp.MustCompile(`-done[0-9]*$`)

// Result is how a tell ends. Line goes to stdout; with Outcome it is tell_outcome's line, which
// the call also keeps, so the log says it in place of ok. Die is the refusal the tell fails with, and
// Fields are the key=value pairs the events.tsv line takes.
type Result struct {
	Line    string
	Outcome bool
	Die     string
	Fields  []string
}

// Request is one tell: swarm.sh tell <slug> <kind> <file>, and SWARM_TELL_QUEUED (`<pane> <from>
// <token>`) for a delivery from the queue, read once by the caller and kept from every start the tell
// makes.
type Request struct {
	Slug, Kind, File string
	Queued           string
}

// Queued is what tell_queue is given: the tell, the pane and sender (`<pane> <from>`), when it read the
// state (Born, nanoseconds), and QPane, set for a delivery from the queue, which writes nothing. Why is
// what holds the tell back, its zero value a busy agent.
type Queued struct {
	Slug, Name, Kind, File string
	PaneFrom               string
	Born                   int64
	QPane                  string
	Why                    QueuedWhy
}

// QueuedWhy is why a tell to an agent that is not busy is queued: State, the words its line has in place of
// busy, and Until, what was read, what to do about it and when the tell is delivered.
type QueuedWhy struct{ State, Until string }

// Delivery is what tell_deliver is given: the message (the header, a blank line and the file), Line
// (DELIVER_LINE, the file's first non-empty line) and QPane (TELL_PANE).
type Delivery struct {
	Name, Kind, Pane string
	Msg              []byte
	Line             string
	QPane            string
}

// Deps is what a tell reads and runs. Store reads the file told, agents.tsv (AgentsLog), the board's
// stories (Board) and the tab records (State), and removes the .direct mark. Queue is the tell queue,
// Pid this process's, PaneID HERDR_PANE_ID. Bound is the caller's bound on herdr's list, ListWait when
// zero. GoalOn is goal's setting not off.
type Deps struct {
	Store                   iface.Store
	Queue                   tells.Dir
	State, AgentsLog, Board string
	Pid                     int
	PaneID                  string
	Bound                   time.Duration
	GoalOn                  bool

	Agents        func(bound time.Duration) ([]byte, error)
	Now           func() int64
	ReadState     func(name, pane string, list []byte) string
	OutageStopped func(pane string) bool
	PaneClear     func(pane string) (int, string)
	ReviewPane    func(list []byte) string

	Enqueue  func(q Queued) Result
	Replaced func(name, kind string) Result
	Unqueue  func(name, kind string, born int64) int
	Claim    func(name, kind, token string) int

	NoteGone func(name, pane string) bool
	Note     func(name, file, pane string) Result
	// HandNote writes the note in file, which the conductor name will not read for why, to a new file the
	// lead is shown, and gives that file's path (internal/notes' ToLead).
	HandNote func(name, file, why string) (string, error)

	Gates       func(slug, name, file string) (round string, stop *Result)
	RoundFields func(round string) []string
	Deliver     func(d Delivery) Result
	Since       func() string
	Goal        func(slug, since string, d Delivery, from, round string) Result
}

// bound is the caller's bound on herdr's list, else ListWait.
func (d Deps) bound() time.Duration {
	if d.Bound > 0 {
		return d.Bound
	}
	return ListWait
}

// teller is one tell under way: what it has read so far.
type teller struct {
	d                  Deps
	r                  Request
	name               string
	qpane, qfrom, qtok string
	list               []byte
	pane               string
	born               int64
}

// Tell is tell_agent: it checks the kind and the file, reads herdr's list once, finds the agent's pane
// in this project, and either notes a conductor or reads the agent's state and sends, queues or
// refuses by it. Every text is bash's word for word, but for a tell queued for an agent waiting on a prompt
// or with no state, which bash refused, and for a note whose conductor has retired, is gone or has reported:
// it is refused, and its text goes to the lead (ToLead).
func Tell(d Deps, r Request) Result {
	t := &teller{d: d, r: r, name: report.AgentName(r.Slug)}
	t.qpane, t.qfrom, t.qtok = tellQueuedFields(r.Queued)
	if res, stop := t.check(); stop {
		return res
	}
	if res, stop := t.find(); stop {
		return res
	}
	if r.Kind == KindNote {
		if d.NoteGone(t.name, t.pane) {
			return ToLead(d, Gone(d, t.name, whyEnded, t.pane), t.name, r.File, whyEnded)
		}
		return d.Note(t.name, r.File, t.pane)
	}
	if t.qpane != "" && t.pane != t.qpane {
		return die(t.name + ": its queued " + r.Kind + " tell was for pane " + t.qpane + ", and " + t.name +
			" is in " + t.pane + " now; it is not sent to another pane")
	}
	t.born = d.Now()
	if res, stop := t.byState(d.ReadState(t.name, t.pane, t.list)); stop {
		return res
	}
	return t.send()
}

// tellQueuedFields reads SWARM_TELL_QUEUED as `read -r qpane qfrom qtok` does: the third takes the rest.
func tellQueuedFields(s string) (string, string, string) {
	f := strings.Fields(s)
	for len(f) < 3 {
		f = append(f, "")
	}
	return f[0], f[1], strings.Join(f[2:], " ")
}

// check refuses a kind that is not one of tell's, a missing file, and a note to an agent that is no
// conductor or to a retired one, whose note goes to the lead.
func (t *teller) check() (Result, bool) {
	switch t.r.Kind {
	case KindFindings, KindNudge, KindResume, KindNote:
	default:
		return die("tell: the kind must be findings, nudge or resume, not '" + t.r.Kind +
			"' (or note, to a conductor) (swarm.sh tell <slug> <kind> <file>)"), true
	}
	if !t.d.Store.IsFile(t.r.File) {
		return die("no such file '" + t.r.File + "'"), true
	}
	if t.r.Kind != KindNote {
		return Result{}, false
	}
	if !strings.HasPrefix(t.name, "conduct-") {
		return die(t.name + ": a note goes only to a conductor (conduct-<epic>); tell a builder findings, nudge or resume"), true
	}
	if tellConductRetired.MatchString(t.name) {
		return ToLead(t.d, die(t.name+": "+whyRetired+", so it reads no more notes"), t.name, t.r.File, whyRetired), true
	}
	return Result{}, false
}

// find reads herdr's list once, at the bound, and the agent's pane in this project. A list herdr could
// not give, or gave with no agents in it, is no proof the agent is gone, so the tell is to be sent again.
// A note to a name no agent holds goes to the lead.
func (t *teller) find() (Result, bool) {
	list, err := t.d.Agents(t.d.bound())
	if err != nil {
		list = nil // bash's `|| list=""`: a failed or cut read is no list, whatever it printed
	}
	t.list = list
	if agents, err := panes.Agents(t.list); err != nil || len(agents) == 0 {
		return die("tell: " + t.name + " was not told: herdr could not list its agents; tell it again"), true
	}
	own := agentnames.OwnPanes(t.d.Store, t.d.State)
	t.pane, _ = agentnames.Field(t.list, own, agentnames.Query{Name: t.name, Field: agentnames.FieldPane})
	if t.pane != "" {
		return Result{}, false
	}
	if s, _ := agentnames.Field(t.list, own, agentnames.Query{Name: t.name, Field: agentnames.FieldStatus, Any: true}); s != "" {
		return die(t.name + ": the agent holding this name is not one this project started; it is never told from here"), true
	}
	res := Gone(t.d, t.name, whyNoAgent, "")
	if t.r.Kind == KindNote {
		res = ToLead(t.d, res, t.name, t.r.File, whyNoAgent)
	}
	return res, true
}

// byState goes on for an idle agent, and queues the tell for a busy one (but a resume to one stopped on a
// network error while the network answers), one waiting on a prompt and one with no state. It refuses the
// rest, each refusal with its state= field.
func (t *teller) byState(state string) (Result, bool) {
	name := t.name
	switch {
	case state == "idle" || state == "herdr:idle" || state == "herdr:done":
		return Result{}, false
	case state == "busy" || state == "herdr:working":
		if t.r.Kind == KindResume && t.d.OutageStopped(t.pane) {
			return Result{}, false
		}
		return t.enqueue(t.qfrom, QueuedWhy{}), true
	case strings.HasPrefix(state, "waiting") || state == "herdr:blocked":
		return t.waiting(state)
	case state == "gone":
		return Gone(t.d, name, whyEnded, t.pane), true
	case state == "unknown":
		return t.noState("Claude Code gives no state for its session (unknown)"), true
	case state == "herdr:unknown":
		return t.noState("herdr gives no state for it (unknown)"), true
	}
	return refuse(state, "could not reach "+name+" (status '"+strings.TrimPrefix(state, "herdr:")+"'): is its pane still open?"), true
}

// waiting queues the tell for an agent waiting on a prompt, or herdr's blocked, unless one read shows its
// pane clear: then it goes on.
func (t *teller) waiting(state string) (Result, bool) {
	rc, found := t.d.PaneClear(t.pane)
	if rc == 0 {
		return Result{}, false
	}
	return t.enqueue(t.qfrom, QueuedWhy{State: "waiting on " + agentnames.WaitingFor(state),
		Until: found + "; answer it (herdr agent read " + t.name + "), and the tell is delivered when its turn ends"}), true
}

// noState queues the tell for an agent whose state could not be read, read saying who gave none.
func (t *teller) noState(read string) Result {
	return t.enqueue(t.qfrom, QueuedWhy{State: "no state",
		Until: read + "; look at it (herdr agent read " + t.name + "); delivered once it reads idle"})
}

// enqueue is tell_queue for this tell, held back by why, from from or, when it is empty, tell_from.
func (t *teller) enqueue(from string, why QueuedWhy) Result {
	if from == "" {
		from = From(t.d, t.r.Slug)
	}
	return t.d.Enqueue(Queued{Slug: t.r.Slug, Name: t.name, Kind: t.r.Kind, File: t.r.File,
		PaneFrom: t.pane + " " + from, Born: t.born, QPane: t.qpane, Why: why})
}

// send takes the tell off the queue (or claims a queued one), runs the findings gates, and delivers.
func (t *teller) send() Result {
	if t.qpane == "" {
		res, stop, mark := t.unqueue()
		if mark != "" {
			defer func() { _ = t.d.Store.Remove(mark) }()
		}
		if stop {
			return res
		}
	} else if res, stop := t.claim(); stop {
		return res
	}
	round := ""
	if t.r.Kind == KindFindings {
		var stop *Result
		if round, stop = t.d.Gates(t.r.Slug, t.name, t.r.File); stop != nil {
			return *stop
		}
	}
	return t.deliver(round)
}

// unqueue is tell_unqueue's four codes. On 0 it gives the .direct.<pid> mark, removed when the tell ends.
func (t *teller) unqueue() (Result, bool, string) {
	switch t.d.Unqueue(t.name, t.r.Kind, t.born) {
	case CodeGo:
		return Result{}, false, t.d.Queue.Direct(t.name, t.r.Kind, t.d.Pid)
	case CodeLock:
		return die("tell: " + t.name + " was not told: its queue's lock (" + t.d.Queue.Path + "/" + t.name +
			".lock) could not be taken, so a " + t.r.Kind + " tell queued earlier could not be replaced; tell it again"), true, ""
	case CodeOlder:
		return t.d.Replaced(t.name, t.r.Kind), true, ""
	}
	return t.enqueue("", QueuedWhy{}), true, ""
}

// claim is tell_claim's codes for a delivery from the queue, with their queued: and replaced: outcomes.
func (t *teller) claim() (Result, bool) {
	switch t.d.Claim(t.name, t.r.Kind, t.qtok) {
	case CodeGo:
		return Result{}, false
	case CodeOnItsWay:
		return outcome("queued: " + t.name + " (a " + t.r.Kind + " tell is already on its way to it); sent at the next look"), true
	}
	if _, err := t.d.Store.Stat(t.d.Queue.Sending(t.name, t.r.Kind, t.qtok)); err == nil {
		return outcome("queued: " + t.name + " (its queue's lock is held); sent at the next look"), true
	}
	return outcome("replaced: " + t.name + "'s queued " + t.r.Kind + " tell, by a newer one; not sent"), true
}

// deliver sends the header, a blank line and the file, then, for findings with goal on, its goal.
func (t *teller) deliver(round string) Result {
	from := t.qfrom
	if from == "" {
		from = From(t.d, t.r.Slug)
	}
	body, err := t.d.Store.ReadFile(t.r.File)
	if err != nil {
		return die("no such file '" + t.r.File + "'")
	}
	who := "the conductor"
	if from == FromReview {
		who = "the review agent"
	}
	dl := Delivery{Name: t.name, Kind: t.r.Kind, Pane: t.pane, QPane: t.qpane,
		Msg: append([]byte("From "+who+":\n\n"), body...), Line: FirstLine(body)}
	since := ""
	goal := t.d.GoalOn && t.r.Kind == KindFindings
	if goal {
		since = t.d.Since()
	}
	if res := t.d.Deliver(dl); res.Die != "" {
		return res
	}
	if goal {
		if res := t.d.Goal(t.r.Slug, since, dl, from, round); res.Die != "" {
			return res
		}
	}
	return Result{Line: "told " + t.name, Fields: t.roundFields(round)}
}

// roundFields is tell_round_fields: round= and verdict=findings when a findings tell counts as a round.
func (t *teller) roundFields(round string) []string {
	if t.d.RoundFields == nil {
		return nil
	}
	return t.d.RoundFields(round)
}

// FirstLine is DELIVER_LINE, awk 'NF { print; exit }': the first line with anything but blanks in it.
func FirstLine(body []byte) string {
	for _, l := range strings.Split(string(body), "\n") {
		if strings.Trim(l, " \t") != "" {
			return l
		}
	}
	return ""
}

// From is tell_from: review when the pane running this (PaneID) is review-<slug>'s by ReviewPane over a
// read of herdr's list, else the conductor, as with no pane id or no list.
func From(d Deps, slug string) string {
	if d.PaneID == "" {
		return FromConductor
	}
	list, err := d.Agents(d.bound())
	if err != nil || len(list) == 0 || d.ReviewPane(list) != slug {
		return FromConductor
	}
	return FromReview
}

// die is a refusal with no state= field.
func die(text string) Result { return Result{Die: text} }

// refuse is a refusal on the state read, which keeps it as state=.
func refuse(state, text string) Result { return Result{Die: text, Fields: []string{"state=" + state}} }

// outcome is tell_outcome: a line that ends a tell that sent nothing.
func outcome(line string) Result { return Result{Line: line, Outcome: true} }
