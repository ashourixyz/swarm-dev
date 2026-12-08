// Package drive holds the rules of the drive: the long-running loop that does a lead's mechanical
// steps on a timer and prints what it did and what it needs. It decides when a tick is due, whether
// to take the drive's lock, which actions a tick runs and which need lines are new. The caller reads
// the board, the lock's pid file and the clock, and runs the actions; this package reads nothing.
package drive

import "time"

// TickMinutes is how long the drive waits between two ticks.
const TickMinutes = 10

// Due reports whether a tick is due at now, after the last one ran at last: once TickMinutes have
// passed. A zero last (no tick yet) is long past, so the first tick is due at once.
func Due(last, now time.Time) bool {
	return !now.Before(last.Add(TickMinutes * time.Minute))
}

// Lock is what a drive starting up does with the drive's lock.
type Lock string

const (
	LockTake     Lock = "take"      // no drive holds it: take it
	LockHeld     Lock = "held"      // a live drive holds it: leave it and stop
	LockTakeOver Lock = "take over" // the drive that held it has died: take it over
)

// Take decides the lock from the pid file's content and whether the process it names is alive.
// Content "" means there is no pid file, or one that names nobody, so the lock is free to take.
func Take(content string, alive bool) Lock {
	switch {
	case content == "":
		return LockTake
	case alive:
		return LockHeld
	default:
		return LockTakeOver
	}
}

// Times are when tidy, a collect and a release last ran. A zero time means never.
type Times struct {
	Tidy, Collect, Release time.Time
}

// TidyDue reports whether a tidy is due at now: tidyMinutes have passed since the last tidy, or a
// collect or a release ran after it, since each leaves panes and worktrees for tidy to clear.
func TidyDue(t Times, now time.Time, tidyMinutes int) bool {
	if t.Collect.After(t.Tidy) || t.Release.After(t.Tidy) {
		return true
	}
	return !now.Before(t.Tidy.Add(time.Duration(tidyMinutes) * time.Minute))
}

// NewNeeds gives the lines of needs that are not in seen, in their order and each once, and the
// seen set for the next tick: this tick's needs. A need that stands is printed once; one that
// changes is a new line, and one that goes away and comes back is printed again.
func NewNeeds(needs []string, seen map[string]bool) ([]string, map[string]bool) {
	next := map[string]bool{}
	var fresh []string
	for _, n := range needs {
		if !seen[n] && !next[n] {
			fresh = append(fresh, n)
		}
		next[n] = true
	}
	return fresh, next
}
