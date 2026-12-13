package loadhold

import (
	"strings"
	"testing"
	"time"
)

// now is the instant every case reads at.
var now = time.Date(2026, 12, 12, 22, 31, 0, 0, time.UTC)

// row is one events.tsv line logged at now plus off.
func row(off time.Duration, command, target, outcome string) string {
	return now.Add(off).Format(timeLayout) + "\t" + command + "\t" + target + "\tw1:p1\t" + outcome
}

// If Starts stops counting a story start from the last minute (the count broken), stops reading an
// outcome's ~~ tail off, counts a refused start or another command's line, or counts a start older
// than the window, the count changes and this goes red.
func TestStartsCountsTheLastMinutesBuilds(t *testing.T) {
	log := strings.Join([]string{
		row(-61*time.Second, "story", "old", "ok ~~ version=0.45.0"),
		row(-Window, "story", "edge", "ok ~~ version=0.45.0"),
		row(-59*time.Second, "story", "a", "ok"),
		row(-10*time.Second, "story", "b", "ok ~~ version=0.45.0"),
		row(-5*time.Second, "story", "refused", "refused: the machine's 1-minute load is 62.09 ~~ version=0.45.0"),
		row(-5*time.Second, "close", "c", "ok ~~ version=0.45.0"),
		"not-a-time\tstory\tbad\tw1:p1\tok",
		row(30*time.Second, "story", "ahead", "ok"),
		"",
	}, "\n")
	n, sure := Starts([]byte(log), true, now)
	if n != 4 || !sure {
		t.Errorf("Starts = %d, %v; want 4 (edge, a, b and ahead), true", n, sure)
	}
}

// If Starts counts a tail's first line, which the cut may have broken, or calls a tail sure while
// every row in it is inside the window (so older rows it cut off may count too), the caller misses
// starts and this goes red.
func TestStartsOnATail(t *testing.T) {
	inside := row(-20*time.Second, "story", "cut", "ok") + "\n" + row(-10*time.Second, "story", "a", "ok") + "\n"
	if n, sure := Starts([]byte(inside), false, now); n != 1 || sure {
		t.Errorf("a tail all inside the window: Starts = %d, %v; want 1 (its first line skipped), false", n, sure)
	}
	older := row(-90*time.Second, "story", "cut", "ok") + "\n" + row(-80*time.Second, "watch", "w", "ok") + "\n" + row(-10*time.Second, "story", "a", "ok") + "\n"
	if n, sure := Starts([]byte(older), false, now); n != 1 || !sure {
		t.Errorf("a tail that reaches past the window: Starts = %d, %v; want 1, true", n, sure)
	}
	if n, sure := Starts(nil, true, now); n != 0 || !sure {
		t.Errorf("no log: Starts = %d, %v; want 0, true", n, sure)
	}
}

// The refusal's tail, the same in every held case.
const holdTail = ": hold it and start it once the load drops; builds already running go on"

// If Hold stops adding StartLoad for each recent start, divides before it adds, holds at a load per
// core equal to max_load, stops reading Linux's or macOS's uptime, or drops a part of its line, a
// row goes red.
func TestHold(t *testing.T) {
	macOS := "10:00  up 1 day, 2 users, load averages: %s 0.00 0.00\n"
	up := func(load string) string { return strings.Replace(macOS, "%s", load, 1) }
	for _, c := range []struct {
		name, maxLoad, uptime, cores string
		starts                       int
		line, warning                string
	}{
		{"off checks nothing", Off, "", "", 9, "", ""},
		{"under max_load with no recent start: it starts", "1.5", up("4.00"), "4\n", 0, "", ""},
		{"under max_load, one recent start takes it over", "1.5", up("4.00"), "4\n", 1,
			"la: the machine's 1-minute load is 4.00 on 4 cores, plus 5 for the 1 build of this project started in the last 60 seconds: 2.25 a core, over max_load 1.5" + holdTail, ""},
		{"three recent starts", "1.5", up("4.00"), "4", 3,
			"la: the machine's 1-minute load is 4.00 on 4 cores, plus 15 for the 3 builds of this project started in the last 60 seconds: 4.75 a core, over max_load 1.5" + holdTail, ""},
		{"over on the load alone", "1.5", up("100.00"), "4", 0,
			"la: the machine's 1-minute load is 100.00 on 4 cores, and no build of this project started in the last 60 seconds: 25.00 a core, over max_load 1.5" + holdTail, ""},
		{"at max_load exactly: it starts", "2", up("3"), "4", 1, "", ""},
		{"Linux's uptime", "1", "10:00:00 up 1 day,  2 users,  load average: 8.50, 0.40, 0.30\n", "4", 0,
			"la: the machine's 1-minute load is 8.50 on 4 cores, and no build of this project started in the last 60 seconds: 2.12 a core, over max_load 1" + holdTail, ""},
		{"no load read", "1.5", "", "4", 9, "",
			"swarm: warning: la: max_load is 1.5, but the machine's load could not be read (load '', cores '4'), so the start is not held"},
		{"no cores read", "1.5", up("100.00"), "0\n", 9, "",
			"swarm: warning: la: max_load is 1.5, but the machine's load could not be read (load '100.00', cores '0'), so the start is not held"},
		{"a max_load that is no number", "lots", up("100.00"), "4", 9, "",
			"swarm: warning: la: max_load is 'lots', which is no number, so the start is not held"},
	} {
		line, warning := Hold("la", c.maxLoad, Reading{Uptime: c.uptime, Cores: c.cores, Starts: c.starts})
		if line != c.line || warning != c.warning {
			t.Errorf("%s:\n got  %q, %q\n want %q, %q", c.name, line, warning, c.line, c.warning)
		}
	}
}
