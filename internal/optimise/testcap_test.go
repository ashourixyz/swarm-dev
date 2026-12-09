package optimise

import (
	"strconv"
	"strings"
	"testing"
	"time"
)

// capRuns is n test-runs.tsv start lines, minutes ago, at load on cpus cores and JOBS 4, then the
// killed-run end line a later run writes, whose load and CPUs are -.
func capRuns(n, minutesAgo int, load string, cpus int) string {
	var b strings.Builder
	for i := 0; i < n; i++ {
		b.WriteString(at(minutesAgo) + "\t\t\t4\t3 files\tstory/x\t" + load + "\t" + strconv.Itoa(cpus) + "\t2\t\t" + strconv.Itoa(100+i) + "\n")
	}
	b.WriteString(at(minutesAgo) + "\t-\t-\t4\t3 files\tstory/x\t-\t-\t-\t137\t99\n")
	return b.String()
}

// capWaits is a test-waits.tsv line, minutesAgo, for each wait in seconds, under a cap of capThen.
func capWaits(minutesAgo, capThen int, secs ...int) string {
	var b strings.Builder
	for i, s := range secs {
		b.WriteString(at(minutesAgo) + "\t" + strconv.Itoa(s) + "\t" + strconv.Itoa(capThen) + "\tstory/x\t" + strconv.Itoa(200+i) + "\n")
	}
	return b.String()
}

// If optimise stops suggesting a higher cap when runs often wait long for a slot at low load, a lower
// one when the load per core is high while the cap is unset or above what fits the cores, or starts
// giving a line on a balanced machine, this goes red.
func TestTestCapFindings(t *testing.T) {
	set := func(v string) TestCap { return TestCap{Value: v, Changed: testNow.Add(-48 * time.Hour)} }
	low, high, middle := capRuns(6, 60, "20.0", 14), capRuns(6, 60, "58.0", 14), capRuns(6, 60, "42.0", 14)
	waited := capWaits(60, 4, 540, 300, 90, 120, 5, 0, 10, 2)
	short := capWaits(60, 4, 5, 0, 10, 2, 30, 59)
	cases := []struct {
		name        string
		tc          TestCap
		waits, runs string
		want        string
	}{
		{"long waits at low load suggest a higher cap", set("4"), waited, low,
			"1. test cap: ~/.swarm/test-cap is 4, but 4 of 8 make test runs under it waited 60 s or more for a slot (the longest 540 s), " +
				"while the median load per core was 1.4 over 6 make test readings since 2026-12-04 12:00 UTC on 14 cores, at or under 2.5. " +
				"Fix: echo 6 > ~/.swarm/test-cap."},
		{"high load with no cap suggests a lower cap", TestCap{}, "", high,
			"1. test cap: ~/.swarm/test-cap sets no cap, but the median load per core was 4.1 over 6 make test readings since 2026-11-29 12:00 UTC " +
				"on 14 cores, at or over 3.5; 4 runs at JOBS 4 fit the 14 cores. Fix: mkdir -p ~/.swarm && echo 4 > ~/.swarm/test-cap."},
		{"high load with a cap of 0 suggests a lower cap", set("0"), "", high, "Fix: mkdir -p ~/.swarm && echo 4 > ~/.swarm/test-cap."},
		{"high load with a high cap suggests a lower cap", set("8"), waited, high, "1. test cap: ~/.swarm/test-cap is 8, but the median load per core was 4.1"},
		{"a lower cap from a set one writes the file alone", set("8"), waited, high, " cores. Fix: echo 4 > ~/.swarm/test-cap."},
		{"high load with a cap that fits the cores gives none", set("4"), waited, high, ""},
		{"short waits at low load give none", set("4"), short, low, ""},
		{"long waits at middling load give none", set("4"), waited, middle, ""},
		{"no cap at low load gives none", TestCap{}, "", low, ""},
		{"waits under another cap count for nothing", set("4"), capWaits(60, 2, 540, 300, 90, 120, 5, 0), low, ""},
		{"readings from before the cap changed count for nothing", TestCap{Value: "8", Changed: testNow.Add(-30 * time.Minute)}, "", high, ""},
		{"too few readings give none", TestCap{}, "", capRuns(capMinReadings-1, 60, "58.0", 14), ""},
		{"a cap file it cannot read gives none", TestCap{Unread: true}, "", high, ""},
		{"a cap file test.sh refuses gives none", set("04"), "", high, ""},
	}
	for _, c := range cases {
		got := lines(testCapFindings(c.tc, []byte(c.waits), []byte(c.runs), testNow))
		if c.want == "" && got != "" || c.want != "" && !strings.Contains(got, c.want) || strings.Count(got, "\n") > 0 {
			t.Errorf("%s:\n%s\nwant one line holding %q", c.name, got, c.want)
		}
	}
}
