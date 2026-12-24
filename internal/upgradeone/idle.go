package upgradeone

import (
	"time"

	"github.com/redscaresu/swarm-dev/internal/upgradestate"
)

// IdleResult is what Idle found.
type IdleResult int

// The answers Idle gives, as upgrade_idle's exits: 0, 1 and 2.
const (
	IdleNow IdleResult = iota
	IdleBusy
	IdleGone
)

// idleNap is the seconds, scaled, after herdr's wait before the state is read again: herdr may say idle
// at once while Claude Code still says busy.
const idleNap = 10

// Idle is upgrade_idle: IdleNow once the agent's State is idle, IdleGone at once when it is gone. A busy
// or unknown one is waited on at least once (Wait is only the wake-up, as for settle), and is IdleBusy
// when it is still not idle at end.
func (d Deps) Idle(a Agent, end time.Time) IdleResult {
	for {
		switch d.State(a.Name, a.Pane) {
		case upgradestate.StateIdle:
			return IdleNow
		case upgradestate.StateGone:
			return IdleGone
		}
		d.Wait(a.Pane, max(end.Sub(d.Now()).Milliseconds(), 1))
		_ = d.Nap(idleNap) // the frame checked the scale at startup, and bash's nap went on past a failed sleep
		if d.State(a.Name, a.Pane) == upgradestate.StateIdle {
			return IdleNow
		}
		if !d.Now().Before(end) {
			return IdleBusy
		}
	}
}
