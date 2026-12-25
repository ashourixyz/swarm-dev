package sections

import (
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/eventsoutcome"
)

// This file decides wake_action_floor's hold: how long a conductor's watch keeps a line it found, or
// a conductor's wait its busy end, before it wakes the conductor. The watch entry (cmd/swarm/watch.go)
// asks for it through wakeDelayFor (cmd/swarm/wake_delay.go), holds the line that long and polls on
// meanwhile; the wait entry (cmd/swarm/wait.go) asks through wakeDelay and reads on meanwhile.

// WaitBusy is the reason of a wake on a wait that ran to its deadline with the agent still at work.
const WaitBusy = cmdWait + ":busy"

// holdable are the reasons Delay may hold: a watch's no-checks line, a head that has had no check run
// yet, and a wait's busy end. Every other reason needs action and is never held: an opened PR, a queued
// head and a finished check, each of which the conductor's review rule answers with a review agent at
// once (and watch prints a finished check alike for a red head and a green one), a red head's step-up,
// a conflict, an epic with no work left, an agent waiting on a dialog, a line no kind matches (it may be
// a kind added later that needs action), every other wait line and every wait-pr line (a builder's or
// review agent's end, a stall, an expired login, an API error, a held or escalated story), a note from
// the lead and any other prompt.
var holdable = map[string]bool{cmdWatch + ":no-checks": true, WaitBusy: true}

// NeedsAction reports whether a wake for reason is never held.
func NeedsAction(reason string) bool { return !holdable[reason] }

// MinWakeSample is how many wakes a reason needs in the window before Delay trusts its share.
const MinWakeSample = 10

// WakeWindowDays is the window the hold counts wakes and pace over: the days up to today.
const WakeWindowDays = 7

// ReasonCount is how often one reason woke a conductor, and how often that wake acted.
type ReasonCount struct{ Wakes, Acted int }

// Counts is each reason's ReasonCount over wakes.
func Counts(wakes []Wake) map[string]ReasonCount {
	out := map[string]ReasonCount{}
	for _, w := range wakes {
		c := out[w.Reason]
		c.Wakes++
		if w.Acted {
			c.Acted++
		}
		out[w.Reason] = c
	}
	return out
}

// noChecksAgeRE is the age in a watch's no-checks line, `<repo> #<n> <branch> has had no checks for
// <seconds>s`: the seconds since the PR last changed, its last push as a rule.
var noChecksAgeRE = regexp.MustCompile(` has had no checks for ([0-9]+)s$`)

// LineAge is the seconds a watch's no-checks line says its PR has gone since it last changed, and
// false for output with no such line.
func LineAge(output string) (float64, bool) {
	for _, l := range strings.Split(output, "\n") {
		if m := noChecksAgeRE.FindStringSubmatch(l); m != nil {
			v, err := strconv.ParseFloat(m[1], 64)
			return v, err == nil
		}
	}
	return 0, false
}

// Delay is how many seconds a conductor's watch holds a line of reason, or its wait a busy end, before
// it wakes the conductor, given wake_action_floor (a percent; 0 is off), each reason's counts over the
// window, the repo's pace in seconds (its median CI time) and the age: a no-checks line's (LineAge), or
// the seconds a wait has run. It is 0, so the wake is as it was, unless the floor is on, the reason is
// holdable, it woke conductors at least MinWakeSample times and acted in under floor percent of them,
// and the pace is known. Then it is what is left of the pace since the age began: no check on CI
// before the repo's median CI time since the push, nor a busy agent's end before it since the wait began.
func Delay(reason string, floor int, counts map[string]ReasonCount, pace, age float64) float64 {
	c := counts[reason]
	if floor <= 0 || NeedsAction(reason) || pace <= 0 || c.Wakes < MinWakeSample || c.Acted*percent >= floor*c.Wakes {
		return 0
	}
	return math.Max(0, pace-age)
}

// CIPace is the median CI seconds Delay spaces to, 0 when none is known.
func (p Pace) CIPace() float64 {
	v, _ := Rank(p.CI, median)
	return v
}

// heldEvent is the event a conductor's watch logs when it held a line, and its wait when a busy hold
// ran out: target the conductor, with reason= and seconds= in its tail.
const heldEvent = "wake-held"

// watchPrefix starts the reason of a wake on a watch's end, which a watch's wake-held line is for.
const watchPrefix = cmdWatch + ":"

// heldMatch is how soon after its wake-held line a wake must start to be the one the line held: the
// watch prints its line right after the event, and the task's end wakes the session at once.
const heldMatch = 2 * time.Minute

// addHeld gives each wake-held line, in turn, to the first wake of its agent the line can be for
// (heldFor) that starts within heldMatch after it and that no line has taken, and adds the line's seconds
// to that wake's Held when the wake's reason is the line's. A watch wake for another reason, such as a
// conflict that ended the hold, takes the line and waited for none of it, so a later wake never inherits
// it. A wake the line is not for (a note, another command's end) takes nothing: the held end may come
// after it.
func addHeld(wakes []Wake, rows [][]string) {
	type held struct {
		at            time.Time
		agent, reason string
		secs          float64
	}
	var holds []held
	for _, r := range rows {
		at, ok := eventTime(r)
		if !ok || r[1] != heldEvent {
			continue
		}
		f := eventsoutcome.Fields(r)
		if secs, err := strconv.ParseFloat(f["seconds"], 64); err == nil {
			holds = append(holds, held{at, r[2], f["reason"], secs})
		}
	}
	taken := map[int]bool{}
	for _, h := range holds {
		first := -1
		for i, w := range wakes {
			if taken[i] || w.Agent != h.agent || !heldFor(h.reason, w.Reason) || w.At.Before(h.at) || w.At.Sub(h.at) > heldMatch {
				continue
			}
			if first < 0 || w.At.Before(wakes[first].At) {
				first = i
			}
		}
		if first < 0 {
			continue
		}
		taken[first] = true
		if wakes[first].Reason == h.reason {
			wakes[first].Held = h.secs
		}
	}
}

// heldFor reports whether a wake of reason wake can take a wake-held line of reason line: a wait's
// busy hold only a wait:busy wake, since a conductor's other waits end beside it; any other line a
// watch wake.
func heldFor(line, wake string) bool {
	if line == WaitBusy {
		return wake == WaitBusy
	}
	return strings.HasPrefix(wake, watchPrefix)
}
