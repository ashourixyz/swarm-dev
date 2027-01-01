// Package quiethours reads the quiet_hours setting and says whether a time falls inside it. It
// reads no clock: the caller gives the time, and its zone is the zone the hours are in.
package quiethours

import (
	"errors"
	"regexp"
	"strconv"
	"time"
)

// Form is what a value must look like, for the message a refusal gives.
const Form = "empty, or HH:MM-HH:MM in 24 hour local time with different ends, such as 22:00-07:00"

var formRE = regexp.MustCompile(`^([01][0-9]|2[0-3]):([0-5][0-9])-([01][0-9]|2[0-3]):([0-5][0-9])$`)

// Hours is a parsed quiet_hours value. The zero Hours is none.
type Hours struct {
	set        bool
	start, end int // minutes after midnight
	endH, endM int
}

// Parse reads a quiet_hours value: empty for none, else HH:MM-HH:MM with different ends.
func Parse(value string) (Hours, error) {
	if value == "" {
		return Hours{}, nil
	}
	m := formRE.FindStringSubmatch(value)
	if m == nil {
		return Hours{}, errors.New(Form)
	}
	n := func(i int) int { v, _ := strconv.Atoi(m[i]); return v }
	h := Hours{set: true, start: n(1)*60 + n(2), end: n(3)*60 + n(4), endH: n(3), endM: n(4)}
	if h.start == h.end {
		return Hours{}, errors.New(Form)
	}
	return h, nil
}

// At says whether now is inside the hours, and when they last ended: the latest end at or before
// now, in now's zone. With none set it gives false and the zero time. The start is inside and the
// end is not.
func (h Hours) At(now time.Time) (bool, time.Time) {
	if !h.set {
		return false, time.Time{}
	}
	m := now.Hour()*60 + now.Minute()
	inside := h.start <= m && m < h.end
	if h.start > h.end { // crosses midnight
		inside = m >= h.start || m < h.end
	}
	return inside, h.lastEnd(now)
}

// lastEnd is the latest end at or before now. A fall-back hour repeats its wall clock and time.Date
// may pick either occurrence, so each day's end is tried in the neighbouring zone periods too.
func (h Hours) lastEnd(now time.Time) time.Time {
	var last time.Time
	for _, day := range []int{now.Day(), now.Day() - 1} {
		e := time.Date(now.Year(), now.Month(), day, h.endH, h.endM, 0, 0, now.Location())
		// An end in a spring-forward gap does not exist: time.Date moves it to either side of the gap, but At's
		// membership test ends the hours where the wall clock reaches it, the gap's far edge.
		if e.Hour() != h.endH || e.Minute() != h.endM {
			e = nearerBound(e)
		}
		for _, c := range sameWallClock(e) {
			// A shifted candidate counts only on the same wall clock; e itself always does.
			if !c.After(now) && c.After(last) && (c.Equal(e) || c.Hour() == h.endH && c.Minute() == h.endM) {
				last = c
			}
		}
	}
	return last
}

// nearerBound is the edge of e's zone period nearest to e: the transition, when e was moved out of a
// gap, whichever way time.Date moved it. The other edge is months away. With no edge it gives e.
func nearerBound(e time.Time) time.Time {
	start, end := e.ZoneBounds()
	best := e
	for _, b := range []time.Time{start, end} {
		if b.IsZero() {
			continue
		}
		if best.Equal(e) || absDuration(b.Sub(e)) < absDuration(best.Sub(e)) {
			best = b
		}
	}
	return best
}

func absDuration(d time.Duration) time.Duration {
	if d < 0 {
		return -d
	}
	return d
}

// sameWallClock is e and the instants in the zone periods either side of e's with the same wall
// clock: e shifted by the change of offset into each.
func sameWallClock(e time.Time) []time.Time {
	out := []time.Time{e}
	start, end := e.ZoneBounds()
	_, off := e.Zone()
	if !start.IsZero() {
		_, prev := start.Add(-time.Nanosecond).Zone()
		out = append(out, e.Add(time.Duration(off-prev)*time.Second))
	}
	if !end.IsZero() {
		_, next := end.Zone()
		out = append(out, e.Add(time.Duration(off-next)*time.Second))
	}
	return out
}
