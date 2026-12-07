package sections

import (
	"testing"
	"time"
)

// noChecks is a watch's no-checks reason, the one Delay may hold.
const noChecks = cmdWatch + ":no-checks"

// If Delay held a line with the floor off, held a reason that needs action, held on too small a
// sample or on a share at the floor, or spaced from anything but the line's age, a case goes red.
func TestDelay(t *testing.T) {
	low := map[string]ReasonCount{noChecks: {Wakes: 10, Acted: 2}} // 20% acted
	all := map[string]ReasonCount{}
	for _, r := range []string{noChecks, "watch:checks-finished", "watch:opened", "watch:queued", "watch:conflict",
		"watch:stepped-up", "watch:step-up-failed", "watch:epic-done", "watch:agents-waiting", "watch:other",
		"wait-pr:red", "wait:idle", "wait:auth", "wait:usage-limit", "wait:stalled", "note", "prompt", "task", "start"} {
		all[r] = ReasonCount{Wakes: 50} // none acted: each would be held if it could be
	}
	cases := []struct {
		name   string
		reason string
		floor  int
		counts map[string]ReasonCount
		pace   float64
		age    float64
		want   float64
	}{
		{"floor off", noChecks, 0, low, 1200, 600, 0},
		{"a share under the floor is held to the pace since the push", noChecks, 25, low, 1200, 600, 600},
		{"a share at the floor is not held", noChecks, 20, low, 1200, 600, 0},
		{"too few wakes to trust", noChecks, 25, map[string]ReasonCount{noChecks: {Wakes: 9}}, 1200, 600, 0},
		{"no pace known", noChecks, 25, low, 0, 600, 0},
		{"a line older than the pace is not held", noChecks, 25, low, 1200, 1500, 0},
	}
	for _, c := range cases {
		if got := Delay(c.reason, c.floor, c.counts, c.pace, c.age); got != c.want {
			t.Errorf("%s: Delay = %v, want %v", c.name, got, c.want)
		}
	}
	for r := range all {
		want := 0.0
		if r == noChecks {
			want = 600
		}
		if got := Delay(r, 100, all, 1200, 600); got != want {
			t.Errorf("a reason that never acted, %s: Delay = %v, want %v (only no-checks is ever held)", r, got, want)
		}
	}
}

// If LineAge read anything but a no-checks line's seconds, a hold would space from the wrong time.
func TestLineAge(t *testing.T) {
	if got, ok := LineAge("o/svc #1 story/a has had no checks for 640s"); !ok || got != 640 {
		t.Errorf("a no-checks line: got %v %v, want 640 true", got, ok)
	}
	if got, ok := LineAge("o/svc #1 story/a checks finished on abc1234\n"); ok {
		t.Errorf("a line with no age: got %v %v, want false", got, ok)
	}
}

// If addHeld matched a wake-held line to the wrong wake (another agent's, another reason's, one long
// after, one before, twice, a note or wait that came first, or a later wake once a watch wake for another
// reason took it), event-to-action time would count a hold that wake never waited for.
func TestAddHeldAddsTheHoldToEventToAction(t *testing.T) {
	ev := func(secs int, agent, reason, held string) []string {
		return []string{at(secs), heldEvent, agent, "-", "ok ~~ reason=" + reason + " seconds=" + held}
	}
	wake := func(secs int, agent, reason string) Wake {
		w := t0.Add(time.Duration(secs) * time.Second)
		return Wake{Agent: agent, Reason: reason, At: w, Acted: true, ActAt: w.Add(5 * time.Second)}
	}
	cases := []struct {
		name  string
		wakes []Wake
		want  []float64
	}{
		{"the held wake adds the hold, once", []Wake{
			wake(10, "conduct-e", noChecks),  // before the line
			wake(100, "conduct-f", noChecks), // another conductor's
			wake(100, "conduct-e", noChecks), // the held wake: 300 s held, 5 s to act
			wake(101, "conduct-e", noChecks), // the same line is counted once
		}, []float64{5, 5, 305, 5}},
		{"a wake for another reason takes the line, and a later wake does not inherit it", []Wake{
			wake(100, "conduct-e", "watch:conflict"), // a conflict that ended the hold waited for none of it
			wake(110, "conduct-e", noChecks),
		}, []float64{5, 5}},
		{"a note or a wait's end before the held watch's end takes nothing", []Wake{
			wake(100, "conduct-e", wakeNote),
			wake(101, "conduct-e", "wait:idle"),
			wake(102, "conduct-e", noChecks),
		}, []float64{5, 5, 305}},
		{"too long after the line", []Wake{wake(99+3*60, "conduct-e", noChecks)}, []float64{5}},
	}
	for _, c := range cases {
		addHeld(c.wakes, [][]string{ev(99, "conduct-e", noChecks, "300"), ev(99, "conduct-e", noChecks, "bad")})
		for i, w := range c.wakes {
			if got, _ := w.ToAction(); got != c.want[i] {
				t.Errorf("%s: wake %d (%s %s at +%v): ToAction = %v, want %v", c.name, i, w.Agent, w.Reason, w.At.Sub(t0), got, c.want[i])
			}
		}
	}
}
