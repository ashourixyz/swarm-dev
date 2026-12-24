package upgrade

// This file is the run's rounds: upgrade_round, upgrade_round_end, upgrade_round_ms,
// upgrade_unanswered and upgrade_work, and what a stop leaves (upgrade_stopped's first two loops and
// upgrade_unwind's list loop). end.go is the end of the wait (upgrade_end). The handovers, the holds,
// each agent's state and its restart come in through RoundDeps' funcs, which cmd/swarm/upgrade.go fills.

import (
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/upgraderound"
)

// The states RoundDeps.State gives, as upgrade_state prints them.
const (
	RoundIdle    = "idle"
	RoundGone    = "gone"
	RoundUnknown = "unknown"
)

// The holds RoundDeps.Hold gives, as upgrade_hold prints them: left, wait, `review <reviewer>`, or "".
const (
	RoundHoldLeft   = "left"
	RoundHoldWait   = "wait"
	roundHoldReview = "review "
)

// roundSeconds is a round (upgrade_round_ms), before clock.Scaled; roundNapSeconds is the nap between
// two rounds (upgrade_work's nap 5).
const (
	roundSeconds    = 60
	roundNapSeconds = 5
)

// The lines the rounds print and leave agents with.
const (
	roundNotMoved = "not moved: %s (%s)"
	roundAlready  = "%s: already on %s"
	roundStopWhy  = "the upgrade "
)

// RoundList is the run's list as the rounds read it: List's rereads, its open lines and its kept
// epics and reviewers. *List is the one there is.
type RoundList interface {
	Reread(want, version string) (bool, error)
	Open(lines []ListLine) []ListLine
	Epic(name, role string) string
	Reviewer(name, role string) string
	// roundLast is the run's list file: its lines, and whether a read saved one.
	roundLast() ([]ListLine, bool)
	// roundForget drops the round's copy of herdr's list (UPGRADE_HERDR=""), so each read from
	// then on asks herdr afresh.
	roundForget()
	// roundFresh is upgrade_list over a read of herdr's list made now.
	roundFresh(want, version string) []ListLine
}

// RoundHandovers is what the rounds read of each conductor's handover (upg-ask-go's Handovers, bash's
// hand- and ready- files).
type RoundHandovers interface {
	// Asked says whether the run asked name for its handover (hand-).
	Asked(name string) bool
	// Ready says whether name was idle with its handover in this round (ready-); Unready drops that.
	Ready(name string) bool
	Unready(name string)
	// Written says whether name's handover file holds any text.
	Written(name string) bool
}

// RoundDeps is what the rounds read and call. Want is the run's agents (Want) and Record.New its
// version. RoundMs is a round in milliseconds (RoundMs), GraceMs UPGRADE_GRACE_MS. Now is the time in
// milliseconds since the epoch and Nap clock.Nap.
type RoundDeps struct {
	Record  *Record
	List    RoundList
	Hand    RoundHandovers
	Out     io.Writer
	Err     io.Writer
	Want    string
	RoundMs int64
	GraceMs int64
	Now     func() int64
	Nap     func(seconds float64) error
	// Reopened says whether the last reread reopened a conductor (UPGRADE_REOPENED).
	Reopened func() bool
	// Ask is upgrade_ask: where the conductor is with its handover; false while it waits.
	Ask func(name, pane, epic, version string) bool
	// Hold is upgrade_hold <epic> <list> [reviewer]; HeldWhy is upgrade_held_why <epic> <hold>.
	Hold    func(epic string, list []ListLine, reviewer string) string
	HeldWhy func(epic, hold string) string
	// State is upgrade_state: idle, gone, unknown or busy.
	State func(name, pane string) string
	// Merging is upgrade_merging, PaneMerging upgrade_pane_merging and MergeWhy upgrade_merge_why.
	Merging     func(name, pane string) string
	PaneMerging func(pane string) string
	MergeWhy    func(hold string) string
	// Restart is upgrade_restart and Conductor upgrade_conductor, each true when the agent was still
	// busy by endMs (their exit 2).
	Restart   func(a ListLine, version string, endMs int64) (busy bool)
	Conductor func(a ListLine, version string, endMs int64) (busy bool)
	// Closed is upgrade_closed and ConductorGone upgrade_conductor_gone.
	Closed        func(name, pane string)
	ConductorGone func(name, pane string)
	// Say is upgrade_say, false when the text could not be sent.
	Say func(name, pane, text string) bool
	// Unpause removes the conductor's pause marker (upgrade_paused's file).
	Unpause func(name string)
	// Idle is upgrade_idle: wait for the agent to go idle by endMs.
	Idle func(name, pane string, endMs int64)
}

// Round is the run's rounds over its deps.
type Round struct{ RoundDeps }

// RoundMs is upgrade_round_ms: a round, 60 seconds scaled as clock.Nap scales them, in milliseconds.
func RoundMs() (int64, error) {
	d, err := clock.Scaled(roundSeconds)
	return d.Milliseconds(), err
}

// RoundEnd is upgrade_round_end <end-ms>: how long one restart may wait for its agent to go idle, a
// round from now, never past endMs.
func (r *Round) RoundEnd(endMs int64) int64 {
	return min(r.Now()+r.RoundMs, endMs)
}

// Round is upgrade_round <want> <version> <end-ms>: one round. The reread; the handovers first, so no
// conductor acts on a builder mid-restart; a second reread when a conductor is ready; then each old
// builder's holds, state and restart; the conductors last. done is false while any agent waits, and
// when herdr's list cannot be read. The error is the reread's, which upgrade dies with.
func (r *Round) Round(endMs int64) (done bool, err error) {
	list, ok, err := r.roundReread()
	if !ok {
		return false, err
	}
	waits, fresh := r.roundAsk(list)
	if fresh {
		if list, ok, err = r.roundReread(); !ok {
			return false, err
		}
		// A conductor this reread reopened missed the handovers above: the next round asks it.
		waits = r.Reopened() || waits
	}
	held := r.roundBuilders(list, endMs)
	waits = r.roundConductors(list, held, endMs) || waits
	r.List.roundForget()
	return !waits && held == " ", nil
}

// roundReread rereads the run's list and gives its open lines; ok is false when it cannot be read.
func (r *Round) roundReread() ([]ListLine, bool, error) {
	ok, err := r.List.Reread(r.Want, r.Record.New)
	if !ok || err != nil {
		return nil, false, err
	}
	lines, _ := r.List.roundLast()
	return r.List.Open(lines), true, nil
}

// roundAsk asks each conductor of list where it is with its handover: one on its old version, one
// with an old builder, or one already asked. waits is true while one waits, fresh when one is ready.
func (r *Round) roundAsk(list []ListLine) (waits, fresh bool) {
	olds := " "
	for _, a := range list {
		if a.Name != "" && a.Role != upgraderound.ConductRole && a.Old {
			olds += r.List.Epic(a.Name, a.Role) + " "
		}
	}
	for _, a := range list {
		if a.Name == "" || a.Role != upgraderound.ConductRole {
			continue
		}
		e := r.List.Epic(a.Name, upgraderound.ConductRole)
		if !a.Old && !strings.Contains(olds, " "+e+" ") && !r.Hand.Asked(a.Name) {
			continue
		}
		if !r.Ask(a.Name, a.Pane, e, r.Record.New) {
			waits = true
		}
		fresh = r.Hand.Ready(a.Name) || fresh
	}
	return waits, fresh
}

// roundBuilders moves each old agent of list but the conductors, and gives the epics of those still
// held, each after a space, as bash's held does.
func (r *Round) roundBuilders(list []ListLine, endMs int64) string {
	held := " "
	for _, a := range list {
		if a.Name == "" || a.Role == upgraderound.ConductRole || !a.Old {
			continue
		}
		e := r.List.Epic(a.Name, a.Role)
		if r.roundBuilder(a, e, list, endMs) {
			held += e + " "
		}
	}
	return held
}

// roundBuilder moves one old agent of epic e, and says whether it holds its conductor: held by the
// conductor, its review agent or a merge, still busy, or its state not read. One whose conductor was
// left is left; one whose session is gone is skipped as closed.
func (r *Round) roundBuilder(a ListLine, e string, list []ListLine, endMs int64) bool {
	r.Record.Unmark(RecordMarkRHeld, a.Name)
	r.Record.Unmark(RecordMarkMHeld, a.Name)
	switch r.Hold(e, list, "") {
	case RoundHoldLeft:
		r.Record.Left(a.Name, r.HeldWhy(e, RoundHoldLeft))
		return false
	case RoundHoldWait:
		return true
	}
	st := r.State(a.Name, a.Pane)
	if r.Unanswered(a.Name, st) {
		return false
	}
	// Its review agent holds it only once its own session is known to be there: a gone one is skipped now.
	if st != RoundGone {
		if h := r.Hold(e, list, r.List.Reviewer(a.Name, a.Role)); strings.HasPrefix(h, roundHoldReview) {
			r.Record.Keep(RecordMarkRHeld, a.Name, h)
			return true
		}
	}
	if st == RoundIdle {
		if h := r.Merging(a.Name, a.Pane); h != "" {
			r.Record.Keep(RecordMarkMHeld, a.Name, h)
			return true
		}
	}
	switch st {
	case RoundIdle:
		return r.Restart(a, r.Record.New, r.RoundEnd(endMs))
	case RoundGone:
		r.Closed(a.Name, a.Pane)
		return false
	}
	return true // busy, or unknown: a bad read, read again next round (Unanswered bounds it)
}

// roundConductors moves each conductor of list that was ready this round, not left, whose epic held
// no builder and in whose pane no swarm.sh merge runs, and says whether one waits.
func (r *Round) roundConductors(list []ListLine, held string, endMs int64) bool {
	waits := false
	for _, a := range list {
		if a.Name == "" || a.Role != upgraderound.ConductRole || !r.Hand.Ready(a.Name) || r.Record.Marked(ListMarkLeft, a.Name) {
			continue
		}
		if strings.Contains(held, " "+r.List.Epic(a.Name, upgraderound.ConductRole)+" ") {
			waits = true
			continue
		}
		r.Record.Unmark(RecordMarkMHeld, a.Name)
		if h := r.PaneMerging(a.Pane); h != "" {
			r.Record.Keep(RecordMarkMHeld, a.Name, h)
			waits = true
			continue
		}
		waits = r.Conductor(a, r.Record.New, r.RoundEnd(endMs)) || waits
	}
	return waits
}

// Unanswered is upgrade_unanswered <name> <state>: the bound on an agent whose state read gives no
// answer. An unknown state keeps when name first read so and counts the reads (unanswered-); any
// other clears that. Once upgraderound.Unanswered says the bound has passed, name is left at once,
// logged `not moved: <name> (<why>)`, marked noanswer- and named in the summary, and it says true.
func (r *Round) Unanswered(name, state string) bool {
	if state != RoundUnknown {
		r.Record.Unmark(RecordKeepUnanswered, name)
		return false
	}
	now := r.Now()
	v, _ := r.Record.Kept(RecordKeepUnanswered, name)
	first, reads, ok := roundMarkRead(v)
	if !ok {
		first, reads = now, 0 // the first unknown read, or a mark that holds no time: the bound starts now
	}
	reads++
	r.Record.Keep(RecordKeepUnanswered, name, strconv.FormatInt(first, 10)+" "+strconv.Itoa(reads))
	over, why := upgraderound.Unanswered(first, now, r.RoundMs, reads)
	if !over {
		return false
	}
	listPrint(r.Out, fmt.Sprintf(roundNotMoved, name, why))
	r.Record.Mark(RecordMarkNoAnswer, name)
	r.Record.Left(name, why)
	return true
}

// roundMarkRead reads an unanswered- value, "<ms> <reads>"; ok is false for anything else.
func roundMarkRead(v string) (first int64, reads int, ok bool) {
	f := strings.Fields(v)
	if len(f) != 2 {
		return 0, 0, false
	}
	first, ferr := strconv.ParseInt(f[0], 10, 64)
	reads, rerr := strconv.Atoi(f[1])
	return first, reads, ferr == nil && rerr == nil && reads > 0
}

// Work is upgrade_work <version> <end-ms>: rounds until none waits or endMs has passed, a nap between
// two; at endMs the limit mark and End. Then one line for each agent of a fresh read already on the
// version that the run did not touch, and last the ended mark.
func (r *Round) Work(endMs int64) error {
	for {
		done, err := r.Round(endMs)
		if err != nil {
			return err
		}
		if done {
			break
		}
		if r.Now() >= endMs {
			r.Record.Mark(RecordMarkLimit, "")
			if err := r.End(); err != nil {
				return err
			}
			break
		}
		if err := r.Nap(roundNapSeconds); err != nil {
			return err
		}
	}
	for _, a := range r.List.roundFresh(r.Want, r.Record.New) {
		if a.Name != "" && !a.Old && r.Record.Pending(a.Name) {
			listPrint(r.Out, fmt.Sprintf(roundAlready, a.Name, r.Record.New))
		}
	}
	r.Record.Mark(RecordMarkEnded, "")
	return nil
}

// Leftovers is upgrade_stopped's first two loops, for a stop that `the upgrade <phrase>` names: each
// open agent of the last list on its old version and not paused for its handover is left, then each
// agent with a hint (its restart under way) still pending and not paused, each with its hint.
func (r *Round) Leftovers(phrase string) {
	if lines, read := r.List.roundLast(); read {
		r.roundLeaveOld(r.List.Open(lines), phrase)
	}
	for _, n := range r.Record.recordNames(RecordKeepHint) {
		if !r.Hand.Asked(n) && r.Record.Pending(n) {
			r.Record.Left(n, roundStopWhy+phrase+r.Record.Hint(n))
		}
	}
}

// LeftoversNow is upgrade_unwind's list loop: Leftovers' first loop over a read of herdr's list made
// now.
func (r *Round) LeftoversNow(phrase string) {
	r.List.roundForget()
	r.roundLeaveOld(r.List.Open(r.List.roundFresh(r.Want, r.Record.New)), phrase)
}

// roundLeaveOld leaves each agent of lines on its old version and not paused, with its hint.
func (r *Round) roundLeaveOld(lines []ListLine, phrase string) {
	for _, a := range lines {
		if a.Name == "" || !a.Old || r.Hand.Asked(a.Name) {
			continue
		}
		r.List.Epic(a.Name, a.Role) // kept for the run, as bash's upgrade_epic keeps it
		r.Record.Left(a.Name, roundStopWhy+phrase+r.Record.Hint(a.Name))
	}
}

// roundLast is the run's list file: Lines, and whether a read saved them.
func (l *List) roundLast() ([]ListLine, bool) { return l.Lines, l.Read }

// roundForget drops the round's copy of herdr's list.
func (l *List) roundForget() { l.Herdr = nil }

// roundFresh is upgrade_list over upgrade_herdr's read made now: none when herdr gives no list, and a
// read the bound cut says so on Err, as upgrade_herdr says it on stderr.
func (l *List) roundFresh(want, version string) []ListLine {
	out, err := l.ReadHerdr()
	if err != nil {
		if errors.Is(err, ErrListCut) {
			listPrint(l.Err, fmt.Sprintf(listCut, listReadSaid(l.ReadMs)))
		}
		return nil
	}
	return l.List(want, version, out)
}
