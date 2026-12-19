// Package panecheck holds wait's reads of an agent's pane, rule for rule with bin/lib/agents.sh:
//   - Check is pane_check: one read of the pane, its record in PANE_DIR and the incident for a new stop.
//   - TurnEnded is turn_ended, and StopKind is stop_kind.
//   - QuietDeps.Quiet is pane_quiet: the line for a pane that has shown nothing new for stall_minutes.
//
// cmd/swarm/pane_check.go runs Check and StopKind for bash, over internal/screen and the adapters.
// Nothing runs Quiet yet: pane_quiet is still bash.
package panecheck

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/agentnames"
	"github.com/redscaresu/swarm-dev/internal/dirlock"
	"github.com/redscaresu/swarm-dev/internal/events"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/screen"
)

// lockSuffix ends the lock folder Check takes under PaneDir, after the agent's name.
const lockSuffix = ".lock"

// lockStale is the age past which Check clears a lock a killed reader left, as find -mmin +1.
const lockStale = time.Minute

// incident is the events.tsv command of a stop's line.
const incident = "incident"

// noTurn is a stop id's turn when no submitted prompt is left above the stop.
const noTurn = "-"

// Deps is what Check, TurnEnded and StopKind read and write.
type Deps struct {
	Store  iface.Store
	Runner iface.AgentRunner // ReadPane, and Agents for TurnEnded
	Now    func() time.Time
	// Bound is how long each herdr call may run (WAIT_HERDR_SECONDS).
	Bound time.Duration
	// PaneDir is PANE_DIR, which holds the records and their locks; StateDir is STATE_DIR, whose tab
	// records say which panes are this project's.
	PaneDir, StateDir string
	// Fields gives an incident its slug= and role=, and Events writes it.
	Fields agentnames.FieldsDeps
	Events *events.Appender
	// Stop, StopID and Sum are pane_stop, stop_id and pane_sum, as internal/screen has them.
	Stop   func(text string) (screen.PaneStop, bool)
	StopID func(text string, s screen.PaneStop) string
	Sum    func(text string) string
}

// Read is one pane_check: agent Name's pane Target, and what its caller knows of it. Times are epoch
// seconds, 0 for none.
type Read struct {
	Name, Target string
	// ResumedSum is the pane's Sum when wait last resumed it, "" for none.
	ResumedSum string
	// Started is when the wait began, as the caller read it: At for a pane with no record yet.
	Started int64
	// Seen is when the wait's poll loop last saw the pane change, and SeenSum the Sum it read then
	// (pane_seen and pane_sum).
	Seen    int64
	SeenSum string
}

// Pane is what pane_check set for its caller: the stop the turn ended on, Kind and its Line, both ""
// for none; and At, when the pane last changed (epoch seconds), 0 for an empty read.
type Pane struct {
	Kind, Line string
	At         int64
}

// record is PANE_DIR/<name>'s line, "<sum>\t<at>\t<stop id>": the pane's Sum, when it was first seen so,
// and the id of the logged stop its turn ended on, "" for none.
type record struct {
	sum  string
	at   int64
	stop string
}

// Check is pane_check: it reads the pane once, keeps its record and gives what it shows. The read, the
// write and the incident are under PaneDir/<name>.lock, tried once, and once more after a lock over a
// minute old is cleared; without the lock it still reads, and writes and logs nothing. So of readers at
// once, one logs.
//
// At is r.Started, or now, with no record yet. A screen with r.SeenSum takes r.Seen, unless the record's
// time is as new: another reader may have moved it. Any other change takes now. A stop counts once its
// turn ended, and not while the pane is still r.ResumedSum, as the resume has not shown yet. A stop the
// record does not hold already is logged as an incident. The record keeps the stop's id until a read
// finds no stop. An empty read writes nothing and gives the zero Pane, and so does an empty name.
func (d Deps) Check(r Read) Pane {
	if r.Name == "" {
		return Pane{}
	}
	file := d.PaneDir + "/" + r.Name
	_ = d.Store.MkdirAll(d.PaneDir)
	lock := dirlock.Deps{Store: d.Store, Now: d.Now, Sleep: func(time.Duration) {}}
	locked := dirlock.Take(lock, dirlock.Lock{Path: file + lockSuffix, StaleAfter: lockStale}) == nil
	if locked {
		defer func() { _ = dirlock.Release(d.Store, file+lockSuffix) }()
	}
	text := d.text(r.Target)
	if text == "" {
		return Pane{}
	}
	old, sum := d.record(file), d.Sum(text)
	pane := Pane{At: d.changed(r, old, sum)}
	stop, hit := d.Stop(text)
	id, fresh := "", false
	if hit {
		id = old.stop
		if d.TurnEnded(r.Name) && (r.ResumedSum == "" || sum != r.ResumedSum) {
			// bash's read of pane_stop's line, split at tabs, cut the tabs that end it.
			stop.Text = strings.TrimRight(stop.Text, "\t")
			pane.Kind, pane.Line = stop.Kind, stop.Text
			id = d.StopID(text, stop)
			fresh = !sameStop(old.stop, id)
		}
	}
	if locked {
		_ = d.Store.WriteAtomic(file, fmt.Appendf(nil, "%s\t%d\t%s\n", sum, pane.At, id))
		if fresh {
			// A log that cannot be written never fails the read, as record_event.
			_ = d.Events.Append(d.Now(), incident, r.Name, pane.Kind+": "+pane.Line,
				strings.Fields(d.Fields.Fields(r.Name, "", false))...)
		}
	}
	return pane
}

// changed is when the pane, now at sum, last changed, as Check says.
func (d Deps) changed(r Read, old record, sum string) int64 {
	switch {
	case old.sum == "" && r.Started != 0:
		return r.Started
	case old.sum == "":
		return d.Now().Unix()
	case r.Seen != 0 && sum == r.SeenSum:
		return max(old.at, r.Seen)
	case sum != old.sum || old.at == 0:
		return d.Now().Unix()
	}
	return old.at
}

// record is the record in file, the zero one when there is none or it cannot be read. A time that is no
// number, which no reader writes, is 0: none.
func (d Deps) record(file string) record {
	data, err := d.Store.ReadFile(file)
	if err != nil {
		return record{}
	}
	line, _, _ := strings.Cut(string(data), "\n")
	sum, rest, _ := strings.Cut(line, "\t")
	at, stop, _ := strings.Cut(rest, "\t")
	n, _ := strconv.ParseInt(at, 10, 64)
	return record{sum: sum, at: n, stop: stop}
}

// sameStop reports whether id names the stop logged holds: the same turn or, with no prompt left above
// the stop, as the window scrolled, the same line.
func sameStop(logged, id string) bool {
	if logged == "" {
		return false
	}
	turn, line, _ := strings.Cut(id, "/")
	loggedTurn, loggedLine, _ := strings.Cut(logged, "/")
	if turn == noTurn {
		return line == loggedLine
	}
	return turn == loggedTurn
}

// TurnEnded is turn_ended: herdr says this project's agent name is done or idle. Its session can still
// read busy after a stop, as background shells it left open keep it so.
func (d Deps) TurnEnded(name string) bool {
	list, _ := d.Runner.Agents(d.Bound) // a failed read's list names no agent
	status, _ := agentnames.Field(list, agentnames.OwnPanes(d.Store, d.StateDir),
		agentnames.Query{Name: name, Field: agentnames.FieldStatus})
	return status == "done" || status == "idle"
}

// StopKind is stop_kind: screen.KindAPIError or screen.KindModelError when name's turn ended on that
// `API Error` line in pane target, else "". It only reads: Check logs the stop.
func (d Deps) StopKind(name, target string) string {
	stop, _ := d.Stop(d.text(target))
	if (stop.Kind == screen.KindAPIError || stop.Kind == screen.KindModelError) && d.TurnEnded(name) {
		return stop.Kind
	}
	return ""
}

// text is pane_text as $(...) gave it: pane target's recent text with its trailing newlines cut, "" when
// herdr cannot read it within Bound.
func (d Deps) text(target string) string {
	text, _, _ := d.Runner.ReadPane(target, d.Bound)
	return strings.TrimRight(text, "\n")
}
