// Package loadhold decides whether story --strict holds a new build for the machine's load
// (max_load). The 1-minute load average rises only a while after a build starts, so a wave of starts
// a few seconds apart all pass a check of the average alone. So the decision also counts the builds
// this project started in the last Window, each as StartLoad more load. Each function takes what the
// caller read; none reads a file, starts a program or reads the clock.
package loadhold

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/eventsoutcome"
)

// Window is how far back a build's start counts.
const Window = 60 * time.Second

// StartLoad is the load one build adds, in load-average units (one is a core kept busy), counted for
// each build started in the last Window. It comes from this repo's own logs for 2026-12-12: the
// 1-minute load was about 10 at 21:54 (.swarm/test-runs.tsv), conductors then started 18 builds from
// 22:30 to 22:34 (events.tsv's story lines), and the load was 78 to 114 on 14 cores from 22:37 to
// 22:52. That is about (100 - 10) / 18 = 5 a build, 0.36 of a core on those 14 cores. It is added to
// the load before the divide by the cores, so on a machine with fewer cores a start counts for more
// of each core, as its build's load does.
const StartLoad = 5.0

// The events.tsv line a build's start leaves: bin/swarm.sh logs each command's line as it ends, and a
// story that started its builder ends ok.
const (
	startCommand = "story"
	startOutcome = "ok"
)

// The columns of an events.tsv row that Starts reads, and the layout of its time, as append_event
// writes it with date -u.
const (
	timeCol    = 0
	commandCol = 1
	timeLayout = "2006-01-02T15:04:05Z"
)

// Off is max_load's value that checks nothing.
const Off = "off"

// loadPattern is uptime's 1-minute load, as load_hold's sed read it: the first number after "load
// average:" (Linux) or "load averages:" (macOS).
var loadPattern = regexp.MustCompile(`load averages?: *([0-9.]+)`)

// The shapes a load and a core count must have before they are used, as load_hold checked them.
var (
	loadShape  = regexp.MustCompile(`^[0-9]+(\.[0-9]+)?$`)
	coresShape = regexp.MustCompile(`^[1-9][0-9]*$`)
)

// Starts counts the build starts in events, the bytes of events.tsv or of its tail, logged in the
// Window up to now: rows whose command is story, whose outcome is ok and whose time is at or after
// now minus Window. A row logged after now, by a process whose clock runs ahead, counts too. A row
// whose time does not parse is skipped. With whole false, events is a tail: its first line may be cut,
// so it is skipped, and sure is false unless some row in it is older than the Window, as rows the tail
// cut off may then count too and the caller must read the whole file. With whole true, sure is true.
func Starts(events []byte, whole bool, now time.Time) (n int, sure bool) {
	from := now.Add(-Window)
	lines := strings.Split(string(events), "\n")
	if !whole && len(lines) > 0 {
		lines = lines[1:]
	}
	sure = whole
	for _, line := range lines {
		row := strings.Split(line, "\t")
		if len(row) <= commandCol {
			continue
		}
		at, err := time.Parse(timeLayout, row[timeCol])
		if err != nil {
			continue
		}
		if at.Before(from) {
			sure = true
			continue
		}
		if row[commandCol] == startCommand && eventsoutcome.Outcome(row) == startOutcome {
			n++
		}
	}
	return n, sure
}

// Reading is what the caller read of the machine and the project.
type Reading struct {
	Uptime string // what uptime printed, "" when it failed
	Cores  string // what getconf _NPROCESSORS_ONLN printed, "" when it failed
	Starts int    // the builds this project started in the last Window (Starts)
}

// Hold decides on a new build of slug under maxLoad, a load average per core or Off. line is the
// refusal, "" when the build may start: it names the load, the cores, the recent starts and the load
// per core they come to. warning, "" for none, says why nothing is held when the load or the core count
// could not be read, or maxLoad is no number. With maxLoad Off both are "".
func Hold(slug, maxLoad string, r Reading) (line, warning string) {
	if maxLoad == Off {
		return "", ""
	}
	limit, err := strconv.ParseFloat(maxLoad, 64)
	if err != nil {
		return "", "swarm: warning: " + slug + ": max_load is '" + maxLoad + "', which is no number, so the start is not held"
	}
	load := ""
	if m := loadPattern.FindAllStringSubmatch(r.Uptime, -1); len(m) > 0 {
		load = m[len(m)-1][1]
	}
	cores := strings.TrimRight(r.Cores, "\n")
	l, errL := strconv.ParseFloat(load, 64)
	c, errC := strconv.ParseFloat(cores, 64)
	if !loadShape.MatchString(load) || !coresShape.MatchString(cores) || errL != nil || errC != nil {
		return "", "swarm: warning: " + slug + ": max_load is " + maxLoad + ", but the machine's load could not be read (load '" +
			load + "', cores '" + cores + "'), so the start is not held"
	}
	per := (l + float64(r.Starts)*StartLoad) / c
	if per <= limit {
		return "", ""
	}
	return fmt.Sprintf("%s: the machine's 1-minute load is %s on %s cores, %s: %.2f a core, over max_load %s: "+
		"hold it and start it once the load drops; builds already running go on", slug, load, cores, recent(r.Starts), per, maxLoad), ""
}

// recent is the refusal's part for n recent starts, which says what a zero means.
func recent(n int) string {
	secs := strconv.Itoa(int(Window.Seconds()))
	switch n {
	case 0:
		return "and no build of this project started in the last " + secs + " seconds"
	case 1:
		return "plus " + strconv.FormatFloat(StartLoad, 'f', -1, 64) + " for the 1 build of this project started in the last " + secs + " seconds"
	}
	return "plus " + strconv.FormatFloat(float64(n)*StartLoad, 'f', -1, 64) + " for the " + strconv.Itoa(n) +
		" builds of this project started in the last " + secs + " seconds"
}
