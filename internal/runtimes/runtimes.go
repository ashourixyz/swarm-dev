// Package runtimes logs how long a status or next run took, one row a run in .swarm/run-times.tsv, as
// bin/swarm.sh's timed did around each. flow's run_times section reads the rows (internal/sections).
// cmd/swarm's run times the entries whose register call says timed.
package runtimes

import (
	"fmt"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// Under the project: the folder a row needs, and the log in it.
const (
	dir     = "/.swarm"
	logFile = dir + "/run-times.tsv"
)

// startForm is a row's start, in UTC, as date -u +%Y-%m-%dT%H:%M:%SZ prints it.
const startForm = "2006-01-02T15:04:05Z"

// noLoad is a row's load when none could be read.
const noLoad = "-"

// Deps is what a timed run asks and writes through.
type Deps struct {
	Nested bool // the run is under a timed one, which logs the one row for both
	Store  iface.LoadStore
	Now    func() time.Time // the real clock, whatever pin a test sets
}

// Run runs entry, the command named command, and gives its exit code. When that is 0 it appends the
// run's row to project's log. It logs none for a nested run, a run that failed, or a project with no
// .swarm/ when the run ends. A load it cannot read is noLoad in the row, and a row it cannot write is
// lost: neither changes the run's exit code or prints anything.
func Run(command, project string, d Deps, entry func() int) int {
	if d.Nested {
		return entry()
	}
	load := noLoad
	if avg, err := d.Store.LoadAverage(); err == nil {
		load = loadText(avg)
	}
	start := d.Now()
	code := entry()
	if code != 0 {
		return code
	}
	took := d.Now().Sub(start)
	if info, err := d.Store.Stat(project + dir); err != nil || !info.IsDir() {
		return code
	}
	_ = d.Store.AppendLine(project+logFile, row(start, command, took, load)) // a lost row fails no run
	return code
}

// row is one line of the log: the start in UTC, the command, the seconds it took, cut to the
// millisecond, and the load at its start, tab-separated, with no newline.
func row(start time.Time, command string, took time.Duration, load string) string {
	ms := took.Milliseconds()
	return fmt.Sprintf("%s\t%s\t%d.%03d\t%s", start.UTC().Format(startForm), command, ms/1000, ms%1000, load)
}

// loadText is a load average as uptime prints it under LC_ALL=C: two decimals, with a point.
func loadText(avg float64) string {
	return fmt.Sprintf("%.2f", avg)
}
