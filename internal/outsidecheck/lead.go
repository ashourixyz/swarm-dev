// Package outsidecheck holds the rules of the check that runs outside any Claude session. lead.go is the
// project's lead: whether its session is alive, gone or quiet, and the item that tells the user of it. It
// starts nothing and posts nothing: ps, herdr's agent list, the user's list and the clock come from the
// caller. Its one write is the row of .swarm/notified.tsv that says a lead was found gone.
package outsidecheck

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/agentnames"
	"github.com/redscaresu/swarm-dev/internal/events"
	"github.com/redscaresu/swarm-dev/internal/leadfile"
	"github.com/redscaresu/swarm-dev/internal/next"
	"github.com/redscaresu/swarm-dev/internal/notify"
)

// wait --lead's files under the project.
const (
	leadSeenFile = "/.swarm/lead/seen"
	leadPidFile  = "/.swarm/lead/pid"
)

// leadQuietAfter is how long the lead must be quiet: no-wait:'s rule.
const leadQuietAfter = next.NoWaitMinutes * time.Minute

// leadCommand is the events.tsv command of swarm.sh lead's line, whose target is the session.
const leadCommand = "lead"

// The columns of events.tsv a lead line is read by, and the pane of a line written outside herdr.
const (
	leadCommandCol = 1
	leadTargetCol  = 2
	leadPaneCol    = 3
	leadMinCols    = 4
	leadNoPane     = "-"
)

// ErrNoHerdr is what LeadDeps.Agents' error wraps when no herdr server runs, or the machine has no herdr.
// herdr 0.9 then exits 1 with the code server_not_running on stderr.
var ErrNoHerdr = errors.New("no herdr server")

// LeadState is what a run found of the lead.
type LeadState int

// The states.
const (
	LeadUnknown LeadState = iota // the lead file names no lead, or no pid for it
	LeadAlive                    // its process runs, or nothing proves that it does not
	LeadQuiet                    // alive, with no wait --lead, no poll and no event for leadQuietAfter
	LeadGone                     // its process does not run
)

// LeadDeps is what Lead reads. Agents and Waits are called at most once, and only when the answer needs them:
// with a lead that polls, neither is.
type LeadDeps struct {
	// File is the project's record of what was sent, with its store and clock.
	notify.File
	// State is the folder of the tab records, which name the panes the project opened.
	State string
	// Ps is ps -A -o leadfile.PsColumns.
	Ps func() (string, error)
	// Command is next.NoWaitDeps' Command.
	Command func(pid int) (string, error)
	// Agents is herdr agent list. Its error wraps ErrNoHerdr when there is no server to ask.
	Agents func() ([]byte, error)
	// Waits is all that waits on the user, what was sent before too. An error is a board not read.
	Waits func() ([]notify.Item, error)
}

// LeadReport is what one run says of the lead.
type LeadReport struct {
	State LeadState
	// Hold says this is the first run that found this lead gone: the caller sends nothing in it, so the
	// stop and what waits go out as one notification in the next.
	Hold bool
	// Items holds the item to send of it, none or one.
	Items []notify.Item
	// Kinds is the lead kinds for notify.Read. One is missing when it could not be read, and when the stop
	// goes on but is not worth a notification now: its record stays, so it notifies once.
	Kinds []next.WaitKind
}

// Lead says how the project's lead is. A read that failed never makes a lead gone or quiet. The error is for
// the caller's log: the report beside it holds.
func Lead(d LeadDeps) (LeadReport, error) {
	rows, err := leadfile.File{Store: d.Store, Path: leadfile.Path(d.Project)}.Read()
	if err != nil {
		return LeadReport{}, err
	}
	r := &leadRun{d: d, row: leadfile.Replay(rows).LeadRow}
	if r.row.Pid == 0 {
		return LeadReport{}, nil
	}
	gone, sure, err := r.gone()
	if gone {
		return r.goneReport()
	}
	rep := LeadReport{State: LeadAlive}
	if err != nil && !d.Store.Alive(r.row.Pid) {
		return rep, err // it may be gone, so do not call it quiet
	}
	if sure {
		rep.Kinds = append(rep.Kinds, notify.LeadGone)
		err = d.MoveRow(notify.RowLeadGone, "")
	}
	since, known, quietErr := r.quiet()
	err = errors.Join(err, quietErr)
	if !known {
		return rep, err
	}
	if since.IsZero() {
		rep.Kinds = append(rep.Kinds, notify.LeadQuiet)
		return rep, err
	}
	rep.State = LeadQuiet
	return r.tell(rep, notify.LeadQuiet, since), err
}

// leadRun is one run over the lead's row.
type leadRun struct {
	d      LeadDeps
	row    leadfile.Row
	asked  bool // herdr was asked, and agents and listed hold what it said
	agents []leadAgent
	listed error
}

// gone reports whether the row's process does not run: ps does not list its pid, or gives it another start.
// sure is false when ps failed or the starts cannot be compared, which counts as alive.
func (r *leadRun) gone() (gone, sure bool, err error) {
	ps, err := r.d.Ps()
	if err != nil {
		return false, false, fmt.Errorf("the lead's process was not read: %w", err)
	}
	if strings.TrimSpace(ps) == "" {
		return false, false, errors.New("the lead's process was not read: ps printed nothing")
	}
	text, listed := leadfile.StartOf(ps, r.row.Pid)
	if !listed {
		dead := !r.d.Store.Alive(r.row.Pid) // a pid that runs and has no start in ps is not proven gone
		return dead, dead, nil
	}
	was, ok := leadfile.StartTime(r.row.Start)
	is, ok2 := leadfile.StartTime(text)
	if !ok || !ok2 {
		return false, false, nil
	}
	return !was.Equal(is), true, nil
}

// goneReport is the report of a gone lead: a hold, and the row written, in the first run that finds it so,
// and its item in the next ones. The row's time is when the stop began.
func (r *leadRun) goneReport() (LeadReport, error) {
	rep := LeadReport{State: LeadGone, Hold: true}
	name := notify.RowLeadGone + r.row.Session + ":" + strconv.Itoa(r.row.Pid)
	since, err := r.d.Row(name)
	if err != nil {
		return rep, err
	}
	if since.IsZero() {
		return rep, r.d.MoveRow(notify.RowLeadGone, name)
	}
	rep.Hold = false
	rep.Kinds = append(rep.Kinds, notify.LeadQuiet) // a lead that is gone is not quiet
	return r.tell(rep, notify.LeadGone, since), nil
}

// tell is rep with the item of a stop of this kind, and the kind as read. With no agent at work and nothing
// that waits on the user it is rep as it was.
func (r *leadRun) tell(rep LeadReport, kind next.WaitKind, since time.Time) LeadReport {
	if !r.waits() && !r.agentRuns() {
		return rep
	}
	rep.Kinds = append(rep.Kinds, kind)
	rep.Items = []notify.Item{{Kind: kind, Slug: r.row.Session, Link: strconv.Itoa(r.row.Pid), Since: since}}
	return rep
}

// waits reports whether the list holds something the user can act on, or could not be read.
func (r *leadRun) waits() bool {
	items, err := r.d.Waits()
	return err != nil || slices.ContainsFunc(items, notify.Item.ForUser)
}

// agentRuns reports whether herdr lists an agent in a pane the project opened, other than the lead. A list
// that failed is not known, which counts as one, but with no herdr server there is none.
func (r *leadRun) agentRuns() bool {
	agents, err := r.herdr()
	if err != nil {
		return !errors.Is(err, ErrNoHerdr)
	}
	own := agentnames.OwnPanes(r.d.Store, r.d.State)
	return slices.ContainsFunc(agents, func(a leadAgent) bool {
		return a.Session.Value != r.row.Session && slices.Contains(own, a.Pane)
	})
}

// quiet gives since when the lead has been quiet for leadQuietAfter or more, the zero time when it is not,
// or has never run wait --lead. known is false when that cannot be told: a read failed, or nothing
// names the lead's pane, whose events would show it at work.
func (r *leadRun) quiet() (since time.Time, known bool, err error) {
	now := r.d.Now()
	nd := next.NoWaitDeps{Store: r.d.Store, SeenFile: r.d.Project + leadSeenFile, PidFile: r.d.Project + leadPidFile,
		EventsFile: r.eventsFile(), Now: now, Command: r.d.Command}
	seen, _, err := next.NoWaitSince(nd, time.Time{}) // with no pane yet it reads no events
	if err != nil {
		return time.Time{}, false, err
	}
	if seen.IsZero() || now.Sub(seen) < leadQuietAfter {
		return time.Time{}, true, nil
	}
	running, err := next.NoWaitRunning(nd)
	if err != nil || running {
		return time.Time{}, err == nil, err
	}
	if nd.Pane, err = r.pane(); err != nil || nd.Pane == "" {
		return time.Time{}, false, err
	}
	// Back to the last poll, so since is the same in each run of one stop, and with it the item's key.
	_, since, err = next.NoWaitSince(nd, time.Time{})
	if err != nil {
		return time.Time{}, false, err
	}
	if now.Sub(since) < leadQuietAfter {
		return time.Time{}, true, nil
	}
	return since, true, nil
}

// pane is the lead's pane: the one herdr lists with its session, else the one of the session's newest lead
// line in events.tsv, "" with neither.
func (r *leadRun) pane() (string, error) {
	agents, _ := r.herdr() // a list that failed names no pane, and the log may
	for _, a := range agents {
		if a.Session.Value == r.row.Session && a.Pane != "" {
			return a.Pane, nil
		}
	}
	b, err := r.d.Store.ReadFile(r.eventsFile())
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("the lead's pane was not read: %w", err)
	}
	lines := strings.Split(string(b), "\n")
	for _, line := range slices.Backward(lines) {
		cols := strings.Split(line, "\t")
		if len(cols) < leadMinCols || cols[leadCommandCol] != leadCommand || cols[leadTargetCol] != r.row.Session {
			continue
		}
		if cols[leadPaneCol] == leadNoPane {
			return "", nil
		}
		return cols[leadPaneCol], nil
	}
	return "", nil
}

// eventsFile is the project's events.tsv.
func (r *leadRun) eventsFile() string { return r.d.Project + "/" + events.LogFile }

// leadAgent is an agent of herdr's list.
type leadAgent struct {
	Pane    string `json:"pane_id"`
	Session struct {
		Value string `json:"value"`
	} `json:"agent_session"`
}

// herdr is herdr's agents, asked once a run. A list of no known form is an error, never an empty one.
func (r *leadRun) herdr() ([]leadAgent, error) {
	if !r.asked {
		r.asked = true
		r.agents, r.listed = leadAgents(r.d.Agents())
	}
	return r.agents, r.listed
}

// leadAgents reads herdr agent list's answer.
func leadAgents(list []byte, err error) ([]leadAgent, error) {
	if err != nil {
		return nil, err
	}
	var d struct {
		Result struct {
			Agents *[]leadAgent `json:"agents"`
		} `json:"result"`
	}
	if err := json.Unmarshal(list, &d); err != nil {
		return nil, fmt.Errorf("herdr's agent list: %w", err)
	}
	if d.Result.Agents == nil {
		return nil, errors.New("herdr's agent list has no result.agents")
	}
	return *d.Result.Agents, nil
}
