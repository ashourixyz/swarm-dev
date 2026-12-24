package upgrade

// This file is the end of the wait: upgrade_end, once the rounds reach their time limit.

import (
	"fmt"

	"github.com/redscaresu/swarm-dev/internal/upgraderound"
)

// The lines the end puts in the summary, leaves agents with and tells conductors.
const (
	endListLast   = "herdr's agent list could not be read at the end; the last round's names the agents"
	endListNever  = "herdr's agent list could not be read during the run, so no agent was moved"
	endBusy       = "still busy at the end of the wait"
	endNotReached = "not reached before the end of the wait, never asked for a handover"
	endMergeSay   = "swarm.sh upgrade did not move you, as a swarm.sh merge you started still runs: ignore its request, and carry on as before, on the version you run."
	endNotTold    = "%s: could not be told to carry on; tell it by hand"
	endGaveUpSay  = "swarm.sh upgrade gave up waiting for your handover: ignore its request, and carry on as before, on the version you run."
	endBusyHanded = "still busy after its handover at the end of the wait, told to carry on as before"
	endNoHandover = "no handover by the end of the wait, told to carry on as before"
)

// End is upgrade_end <want> <version>: at the end of the wait, each conductor asked for its handover
// is read again (one gone is done with, one no longer idle not ready); each builder still waiting is
// left, with why; then each conductor: one never asked is left, one ready in whose pane a swarm.sh
// merge runs is told to carry on and left for that merge, one ready is moved, and any other is given
// UPGRADE_GRACE_MS to go idle, told to carry on as before, and left. When herdr's list cannot be read
// then, the last round's stands in. The error is the reread's, which upgrade dies with.
func (r *Round) End() error {
	list, err := r.endList()
	if err != nil {
		return err
	}
	r.List.roundForget() // each state read from here on asks herdr afresh: the end may wait minutes
	for _, a := range list {
		if a.Name == "" || a.Role != upgraderound.ConductRole || !r.Hand.Asked(a.Name) {
			continue
		}
		switch r.State(a.Name, a.Pane) {
		case RoundIdle:
		case RoundGone:
			r.ConductorGone(a.Name, a.Pane)
		default:
			r.Hand.Unready(a.Name)
		}
	}
	list = r.List.Open(list) // less a conductor that went: it holds no builder, and is told nothing
	r.endBuilders(list)
	for _, a := range list {
		if a.Name != "" && a.Role == upgraderound.ConductRole {
			r.endConductor(a)
		}
	}
	return nil
}

// endList is the open lines of the end's reread, else of the last round's list, which the summary
// names, else none.
func (r *Round) endList() ([]ListLine, error) {
	ok, err := r.List.Reread(r.Want, r.Record.New)
	if err != nil {
		return nil, err
	}
	lines, read := r.List.roundLast()
	switch {
	case ok:
	case read:
		r.Record.Summary(endListLast)
	default:
		r.Record.Summary(endListNever)
		return nil, nil
	}
	return r.List.Open(lines), nil
}

// endBuilders leaves each old agent of list but the conductors: for its hold now, else the review
// agent that held it in the last round, else the merge that did, else as still busy.
func (r *Round) endBuilders(list []ListLine) {
	for _, a := range list {
		if a.Name == "" || a.Role == upgraderound.ConductRole || !a.Old {
			continue
		}
		e := r.List.Epic(a.Name, a.Role)
		h := r.Hold(e, list, r.List.Reviewer(a.Name, a.Role))
		if h == "" {
			h, _ = r.Record.Kept(RecordMarkRHeld, a.Name)
		}
		m, _ := r.Record.Kept(RecordMarkMHeld, a.Name)
		switch {
		case h == "" && m != "":
			r.Record.Left(a.Name, r.MergeWhy(m))
		case h == "":
			r.Record.Left(a.Name, endBusy)
		default:
			r.Record.Left(a.Name, r.HeldWhy(e, h))
		}
	}
}

// endConductor is the end for one conductor of the list.
func (r *Round) endConductor(a ListLine) {
	if !r.Hand.Asked(a.Name) { // never asked: first seen now, or no round read herdr
		if a.Old {
			r.Record.Left(a.Name, endNotReached)
		}
		return
	}
	ready := r.Hand.Ready(a.Name)
	if ready {
		if h := r.PaneMerging(a.Pane); h != "" { // a restart would end the merge running in its pane
			r.endTell(a, endMergeSay)
			r.Unpause(a.Name)
			r.Record.Left(a.Name, r.MergeWhy(h))
			return
		}
	}
	if ready && !r.Conductor(a, r.Record.New, 0) {
		return
	}
	r.Idle(a.Name, a.Pane, r.Now()+r.GraceMs)
	r.Say(a.Name, a.Pane, endGaveUpSay) // the end leaves it either way
	r.Unpause(a.Name)
	if r.Hand.Written(a.Name) {
		r.Record.Left(a.Name, endBusyHanded)
		return
	}
	r.Record.Left(a.Name, endNoHandover)
}

// endTell tells a conductor text, and names it in the summary when that cannot be sent.
func (r *Round) endTell(a ListLine, text string) {
	if !r.Say(a.Name, a.Pane, text) {
		r.Record.Summary(fmt.Sprintf(endNotTold, a.Name))
	}
}
