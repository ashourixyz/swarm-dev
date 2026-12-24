package upgradehand

// This file moves a conductor whose handover is in (upgrade_conductor), and tells each asked
// conductor to carry on when a run stops before it moved them (upgrade_unwind's and upgrade_stopped's
// conductor loops).

import (
	"fmt"

	"github.com/redscaresu/swarm-dev/internal/upgrade"
	"github.com/redscaresu/swarm-dev/internal/upgraderound"
)

// The texts the conductor moves send, log and leave, as bash's are.
const (
	conductorDone       = "swarm.sh upgrade is done with your builders. "
	conductorCarryOn    = "Carry on where you stopped."
	conductorHandover   = "Your handover is "
	conductorNoRestart  = "swarm.sh upgrade could not restart you, so you stay on the version you run. "
	conductorTold       = ": already on %s, told to carry on"
	conductorNotTold    = "could not be told to carry on; tell it by hand"
	conductorByHand     = ": " + conductorNotTold
	conductorStopped    = "swarm.sh upgrade %s before it moved you. %s Ignore its request, and carry on as before, on the version you run."
	conductorStoppedWhy = "the upgrade %s, told to carry on as before"
	conductorLateWhy    = "the upgrade %s, and it could not be told to carry on in time: tell it by hand"
)

// The codes Restart gives: moved (or skipped as closed), left, and busy by the end.
const (
	conductorMoved = 0
	conductorLeft  = 1
	conductorBusy  = 2
)

// Conductor is upgrade_conductor <conductor> <pane> <old|new> <version> <end-ms> for the run's list
// line a, in the form internal/upgrade's RoundDeps takes: move a conductor whose handover is in,
// telling it its handover and its builders (Record.About). One already on version is only told to
// carry on, and moved; else it is restarted with the then-text. One whose restart failed while claude
// still runs in its pane is told to carry on where it is. Its pause marker goes after each. busy is
// true, and it stays paused, when it was busy by endMs (upgrade_conductor's exit 2).
func (d Deps) Conductor(a upgrade.ListLine, version string, endMs int64) (busy bool) {
	name, pane := a.Name, a.Pane
	hand := d.Hand.Kept(name)
	about := d.Record.About(d.List.Epic(name, upgraderound.ConductRole), version)
	rc := conductorMoved
	if !a.Old {
		if d.Say(name, pane, conductorDone+about+" "+conductorHandover+hand+". "+conductorCarryOn) == nil {
			d.Record.Moved(name, name+fmt.Sprintf(conductorTold, version))
		} else {
			d.Record.Left(name, conductorNotTold)
		}
	} else {
		rc = d.Restart(name, pane, upgraderound.ConductRole, version, endMs, conductorHandover+hand+". "+about+" "+conductorCarryOn)
		if rc == conductorBusy {
			return true
		}
	}
	if rc == conductorLeft && d.Flags(pane) {
		if d.Say(name, pane, conductorNoRestart+about+" "+conductorHandover+hand+". "+conductorCarryOn) != nil {
			d.Record.Summary(name + conductorByHand)
		}
	}
	d.Unpause(name)
	return false
}

// CarryOn is upgrade_unwind's conductor loop, for a run that stops (phrase is how, such as `was
// stopped`): each conductor the run asked for a handover and has neither moved, left, kept nor skipped
// is told it was not moved and to carry on, its pause marker removed, and it is left for that.
func (d Deps) CarryOn(phrase string) {
	for _, n := range d.Hand.Asked() {
		if !d.Record.Pending(n) {
			continue
		}
		about := d.Record.About(d.List.Epic(n, upgraderound.ConductRole), d.New)
		if d.Say(n, d.Pane(n), fmt.Sprintf(conductorStopped, phrase, about)) != nil {
			d.Record.Summary(n + conductorByHand)
		}
		d.Unpause(n)
		d.Record.Left(n, fmt.Sprintf(conductorStoppedWhy, phrase)+d.Record.Hint(n))
	}
}

// CarryOnLate is upgrade_stopped's last loop, once CarryOn's time is up: each asked conductor still
// pending was not told in time. Its pause marker goes, and it is left to be told by hand.
func (d Deps) CarryOnLate(phrase string) {
	for _, n := range d.Hand.Asked() {
		if !d.Record.Pending(n) {
			continue
		}
		d.Unpause(n)
		d.Record.Left(n, fmt.Sprintf(conductorLateWhy, phrase)+d.Record.Hint(n))
	}
}
