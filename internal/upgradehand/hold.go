// Package upgradehand holds swarm.sh upgrade's handovers (bin/lib/lifecycle.sh), moved to Go file by
// file. Nothing runs them yet: the upg-wire story wires them into the upgrade entry.
//
// This file is the holds on a builder: upgrade_hold, upgrade_held_why and upgrade_review_busy.
// conductor.go moves a conductor whose handover is in, and tells the asked ones to carry on when a
// run stops; merging.go holds an agent while a swarm.sh merge it would end still runs. The run's
// record and list are internal/upgrade's, the handovers upg-ask-go's (through Handovers), and every
// other read or prompt a func in Deps, which upg-wire fills.
package upgradehand

import (
	"fmt"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/conductor"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/upgrade"
	"github.com/redscaresu/swarm-dev/internal/upgradestate"
)

// Handovers is the run's handovers as upg-ask-go keeps them (bash's hand- and ready- files): Asked is
// the conductors asked for one, in name order; Ready says whether one is idle with its handover in this
// round; Kept is the file one was asked to write, "" for one not asked.
type Handovers interface {
	Asked() []string
	Ready(name string) bool
	Kept(name string) string
}

// Deps is what the holds and moves read and call. Project is PROJECT_DIR, Board BOARD, and New the
// run's version (UPGRADE_NEW). Record and List are the run's record and its last read of herdr's list.
type Deps struct {
	Store   iface.Store
	Project string
	Board   string
	New     string
	Record  *upgrade.Record
	List    *upgrade.List
	Hand    Handovers
	// State is upgrade_state <name> <pane>: one of internal/upgradestate's State words.
	State func(name, pane string) string
	// Say is upgrade_say <name> <pane> <text>: a prompt when the agent is idle, else a note.
	Say func(name, pane, text string) error
	// Restart is upgrade_restart <name> <pane> <role> <version> <end-ms> <then>: 0 moved or skipped as
	// closed, 1 left, 2 busy by endMs.
	Restart func(name, pane, role, version string, endMs int64, then string) int
	// Flags is upgrade_flags <pane>: whether claude still runs in the pane.
	Flags func(pane string) bool
	// Pane is agent_field <name> pane_id.
	Pane func(name string) string
	// Unpause removes a conductor's pause marker (upgrade_paused's file).
	Unpause func(name string)
	// PaneInfo is herdr pane process-info --pane <pane>, cut at UPGRADE_READ_MS; Procs is
	// ps -A -o pid=,ppid=. Each fails when its read does.
	PaneInfo func(pane string) ([]byte, error)
	Procs    func() (string, error)
}

// The answers Hold gives, and the texts HeldWhy gives.
const (
	HoldLeft          = "left"
	HoldWait          = "wait"
	HoldReview        = "review "
	holdNoEpic        = "-"
	holdWhyReview     = "its review agent %s stayed busy"
	holdWhyNoAnswer   = "its conductor's state read gave no answer"
	holdWhyHandedBusy = "its conductor wrote its handover but stayed busy"
	holdWhyNoHandover = "its conductor wrote no handover"
)

// Hold is upgrade_hold <epic> <list> [reviewer]: whether a builder of epic waits. HoldLeft when its
// conductor was left or kept, HoldWait while the conductor is in list (the open list, not yet moved);
// neither while the conductor is ready this round or left herdr's list (gone-). Else HoldReview and the
// reviewer's name while that review agent is busy (ReviewBusy); else "".
func (d Deps) Hold(epic string, list []upgrade.ListLine, reviewer string) string {
	if epic != holdNoEpic {
		c := conductor.Name(d.Project, epic)
		if !d.Hand.Ready(c) && !d.Record.Marked(upgrade.ListMarkGone, c) {
			if d.Record.Marked(upgrade.ListMarkLeft, c) || d.Record.Marked(upgrade.ListMarkKept, c) {
				return HoldLeft
			}
			for _, l := range list {
				if l.Name == c {
					return HoldWait
				}
			}
		}
	}
	if d.ReviewBusy(reviewer) {
		return HoldReview + reviewer
	}
	return ""
}

// HeldWhy is upgrade_held_why <epic> <hold>: why a builder of epic was held, from its Hold. A review
// hold names the review agent; else its conductor's state read gave no answer (noanswer-), it wrote
// its handover (a file with text) but stayed busy, or it wrote none.
func (d Deps) HeldWhy(epic, hold string) string {
	if r, ok := strings.CutPrefix(hold, HoldReview); ok {
		return fmt.Sprintf(holdWhyReview, r)
	}
	c := conductor.Name(d.Project, epic)
	if d.Record.Marked(upgrade.RecordMarkNoAnswer, c) {
		return holdWhyNoAnswer
	}
	if f := d.Hand.Kept(c); f != "" {
		if info, err := d.Store.Stat(f); err == nil && info.Size() > 0 {
			return holdWhyHandedBusy
		}
	}
	return holdWhyNoHandover
}

// ReviewBusy is upgrade_review_busy <reviewer>: whether reviewer is in the run's last list on its old
// version, not moved, kept, skipped (closed or its story gone) or left for no answer, and its state is
// neither idle nor gone. A known state clears its unanswered- count, as its own read in the round does.
func (d Deps) ReviewBusy(reviewer string) bool {
	if reviewer == "" || !d.List.Read {
		return false
	}
	for _, m := range []string{upgrade.ListMarkDone, upgrade.ListMarkKept, upgrade.ListMarkClosed, upgrade.ListMarkStoryGone, upgrade.RecordMarkNoAnswer} {
		if d.Record.Marked(m, reviewer) {
			return false
		}
	}
	for _, l := range d.List.Lines {
		if l.Name != reviewer || !l.Old {
			continue
		}
		st := d.State(l.Name, l.Pane)
		if st != upgradestate.StateUnknown {
			d.Record.Unmark(upgrade.RecordKeepUnanswered, reviewer)
		}
		return st != upgradestate.StateIdle && st != upgradestate.StateGone
	}
	return false
}
