package optimise

import (
	"math"
	"strconv"
	"strings"
	"time"
)

// The test cap finding reads ~/.swarm/test-cap, scripts/test.sh's machine-wide cap on make test runs.
// It is no swarm.sh setting, so the finding's fix is a command that writes the file, not a config line.

// capFile is the cap file as the finding's lines and fix name it, and capDir the folder it is in.
const (
	capFile = "~/.swarm/test-cap"
	capDir  = "~/.swarm"
)

// The thresholds of the test cap finding.
const (
	capWindowDays  = 7    // how far back the readings go, cut to when the cap file last changed
	capMinReadings = 5    // the load readings either suggestion needs
	capMinWaits    = 5    // the runs under the cap a higher cap needs
	capLongWait    = 60   // seconds a run waited for a slot before its wait counts as long
	capWaitShare   = 0.25 // the share of runs under the cap that waited long before a higher cap
	capLowLoad     = 2.5  // a median load per core at or under this leaves room for more runs
	capHighLoad    = 3.5  // a median load per core at or over this asks for fewer runs
	capDefaultJobs = 4    // JOBS when no line gives one, as scripts/test.sh's default
)

// The columns of a test-runs.tsv line the load readings read, beside trStart and trFields.
const trJobs, trLoad, trCPUs = 3, 6, 7

// The columns of a test-waits.tsv line, and how many a line has: when the run took its slot, the
// seconds it waited, the cap then, the branch and the run's PID.
const (
	twAt, twSeconds, twCap = 0, 1, 2
	twFields               = 5
)

// TestCap is the cap file as it stands, read by cmd/swarm.
type TestCap struct {
	Value   string    // the file's contents, trimmed; empty when there is no file
	Changed time.Time // when the file last changed; zero when there is no file
	Unread  bool      // the file is there but could not be read, so no finding is made
}

// loadReading is one test-runs.tsv line's 1-minute load, CPUs and JOBS.
type loadReading struct {
	perCore float64
	cpus    int
	jobs    int
}

// capLines is data's lines less its last piece, which has no newline (torn, or the empty tail).
func capLines(data []byte) []string {
	l := strings.Split(string(data), "\n")
	return l[:len(l)-1]
}

// loadReadings reads every test-runs.tsv line, start and end, whose run started at or after since and
// whose load and CPUs are numbers: a killed run's end line has - for both.
func loadReadings(data []byte, since time.Time) []loadReading {
	var out []loadReading
	for _, line := range capLines(data) {
		f := strings.Split(line, "\t")
		if len(f) != trFields {
			continue
		}
		at, err := time.Parse(time.RFC3339, f[trStart])
		load, lerr := strconv.ParseFloat(f[trLoad], 64)
		cpus, cerr := strconv.Atoi(f[trCPUs])
		if err != nil || lerr != nil || cerr != nil || cpus < 1 || load < 0 || at.Before(since) {
			continue
		}
		jobs, err := strconv.Atoi(f[trJobs])
		if err != nil || jobs < 1 {
			jobs = capDefaultJobs
		}
		out = append(out, loadReading{perCore: load / float64(cpus), cpus: cpus, jobs: jobs})
	}
	return out
}

// slotWaits is the seconds each run in test-waits.tsv waited for a slot, for runs that took one at or
// after since under a cap of capNow.
func slotWaits(data []byte, since time.Time, capNow int) []float64 {
	var out []float64
	for _, line := range capLines(data) {
		f := strings.Split(line, "\t")
		if len(f) != twFields || f[twCap] != strconv.Itoa(capNow) || !digits(f[twSeconds]) {
			continue
		}
		at, err := time.Parse(time.RFC3339, f[twAt])
		if err != nil || at.Before(since) {
			continue
		}
		s, _ := strconv.Atoi(f[twSeconds])
		out = append(out, float64(s))
	}
	return out
}

// capValue is the cap a cap file's contents set, 0 for none (empty or 0), and whether scripts/test.sh
// would take them: a file it refuses stops every run, so no finding rests on it.
func capValue(v string) (int, bool) {
	if v == "" {
		return 0, true
	}
	n, err := strconv.Atoi(v)
	return n, err == nil && n >= 0 && strconv.Itoa(n) == v
}

// testCapFindings suggests a value for ~/.swarm/test-cap from the readings since the cap file last
// changed, at most capWindowDays back: a higher cap when at least capWaitShare of the runs under the
// cap waited capLongWait seconds or more for a slot while the median load per core stayed at or under
// capLowLoad, and a lower one when the median load per core reached capHighLoad while the cap is unset
// or above what fits the cores (fitCap). A cap file it cannot read, or one test.sh refuses, gives none.
func testCapFindings(tc TestCap, waits, runs []byte, now time.Time) []Finding {
	capNow, ok := capValue(tc.Value)
	if tc.Unread || !ok {
		return nil
	}
	since := now.Add(-capWindowDays * 24 * time.Hour)
	if tc.Changed.After(since) {
		since = tc.Changed
	}
	readings := loadReadings(runs, since)
	if len(readings) < capMinReadings {
		return nil
	}
	perCore, jobs := make([]float64, len(readings)), make([]float64, len(readings))
	for i, r := range readings {
		perCore[i], jobs[i] = r.perCore, float64(r.jobs)
	}
	load := median(perCore)
	cores := readings[len(readings)-1].cpus
	from := " since " + since.UTC().Format("2006-01-02 15:04") + " UTC"
	loadText := "the median load per core was " + strconv.FormatFloat(load, 'f', 1, 64) + " over " +
		count(len(readings), "make test reading", "make test readings") + from + " on " + strconv.Itoa(cores) + " cores"
	if capNow > 0 && load <= capLowLoad {
		return higherCap(capNow, slotWaits(waits, since, capNow), loadText)
	}
	want := fitCap(cores, median(jobs))
	if load >= capHighLoad && (capNow == 0 || capNow > want) {
		return []Finding{{Kind: KindTestCap,
			What: capFile + " " + capText(capNow) + ", but " + loadText + ", at or over " + strconv.FormatFloat(capHighLoad, 'f', 1, 64) +
				"; " + strconv.Itoa(want) + " runs at JOBS " + round(median(jobs)) + " fit the " + strconv.Itoa(cores) + " cores",
			Fix:   capFix(capNow, want),
			Title: "Lower " + capFile + " to " + strconv.Itoa(want) + " so make test runs stop overloading the machine"}}
	}
	return nil
}

// higherCap is the finding that suggests a higher cap than capNow, when at least capWaitShare of the
// capMinWaits or more waits are capLongWait seconds or more: capNow and half as many again, at least
// one more. Its cost is the minutes the long waits took.
func higherCap(capNow int, waits []float64, loadText string) []Finding {
	long, longest, total := 0, 0.0, 0.0
	for _, w := range waits {
		if w >= capLongWait {
			long, total = long+1, total+w
		}
		longest = max(longest, w)
	}
	if len(waits) < capMinWaits || float64(long) < capWaitShare*float64(len(waits)) {
		return nil
	}
	want := capNow + max(1, capNow/2)
	return []Finding{{Kind: KindTestCap, Cost: total / 60,
		What: capFile + " " + capText(capNow) + ", but " + strconv.Itoa(long) + " of " + count(len(waits), "make test run", "make test runs") +
			" under it waited " + strconv.Itoa(capLongWait) + " s or more for a slot (the longest " + round(longest) + " s), while " +
			loadText + ", at or under " + strconv.FormatFloat(capLowLoad, 'f', 1, 64),
		Fix:   capFix(capNow, want),
		Title: "Raise " + capFile + " to " + strconv.Itoa(want) + " so make test runs wait less for a slot"}}
}

// fitCap is how many runs of jobs test jobs each fit cores cores, at least 1.
func fitCap(cores int, jobs float64) int {
	return max(1, int(math.Round(float64(cores)/jobs)))
}

// capFix is the command that sets the cap to want: with no cap now, ~/.swarm may not be there, as
// scripts/test.sh makes nothing under it without a cap, so the command makes it first.
func capFix(capNow, want int) string {
	fix := "echo " + strconv.Itoa(want) + " > " + capFile
	if capNow == 0 {
		fix = "mkdir -p " + capDir + " && " + fix
	}
	return fix
}

// capText is what the cap file sets, as a finding says it: "is <n>", or "sets no cap" for none.
func capText(n int) string {
	if n == 0 {
		return "sets no cap"
	}
	return "is " + strconv.Itoa(n)
}
