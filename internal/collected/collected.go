// Package collected decides whether the lead has collected a conductor's report, from events.tsv's
// rows alone. It is the Go copy of report_collected (bin/lib/merge.sh), rule for rule, and has no
// caller yet: next's uncollected line and the drive tick will call it.
//
// The lead collected a report when events.tsv has, at or after the report's time, an ok close of the
// conductor (swarm.sh close, collect's last step), or a close-when-idle line saying the idle waiter
// (internal/idleclose) closed it, which it does only once that close was tried. The tried form counts any close of the
// conductor too, a refused one included: collect ran its close, whatever the close said.
package collected

import (
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/eventsoutcome"
)

// Column indexes of an events.tsv row: its time, its command and its target (the agent's name).
const (
	timeCol    = 0
	commandCol = 1
	targetCol  = 2
)

// timeLayout is events.tsv's time column, and how report_collected writes the report's time
// (date -u +%Y-%m-%dT%H:%M:%SZ): UTC, cut to the second.
const timeLayout = "2006-01-02T15:04:05Z"

// Commands and outcomes the rule reads: swarm.sh close logs close (or close:<form>), ok on success;
// the idle waiter logs close-when-idle, "closed (pane <pane>)" once it closed the conductor.
const (
	closeCommand     = "close"
	closeFormPrefix  = closeCommand + ":"
	closeIdleCommand = "close-when-idle"
	okOutcome        = "ok"
	closedPrefix     = "closed "
)

// Report is one conductor's report, .swarm/conduct-<epic>.report.md, as the caller read it.
type Report struct {
	// Conductor is the conductor's agent name, as events.tsv's target column holds it: for the
	// backlog that is conductor_name backlog's name, not the report file's conduct-backlog.
	Conductor string
	// File is the report's path. Uncollected passes it back untouched and never reads it.
	File string
	// Time is the report file's modification time. A report that does not exist has none: the
	// caller leaves it out, as report_collected answers no when date cannot read the file.
	Time time.Time
}

// Collected reports whether events.tsv's rows show the lead collected name's report written at at:
// an ok close of name, or a close-when-idle line saying it closed name, at or after at.
func Collected(name string, at time.Time, rows [][]string) bool {
	return collected(name, at, rows, false)
}

// CollectedTried is Collected, but any close of name at or after at counts, a refused one too
// (report_collected's tried form, which the idle waiter reads).
func CollectedTried(name string, at time.Time, rows [][]string) bool {
	return collected(name, at, rows, true)
}

// Uncollected returns the reports Collected says no to, in the order given.
func Uncollected(reports []Report, rows [][]string) []Report {
	var out []Report
	for _, r := range reports {
		if !Collected(r.Conductor, r.Time, rows) {
			out = append(out, r)
		}
	}
	return out
}

// collected is report_collected's awk: a row of name, at or after at as strings compare, that is a
// close (ok, or any with tried) or a close-when-idle whose outcome starts "closed ".
func collected(name string, at time.Time, rows [][]string, tried bool) bool {
	since := at.UTC().Format(timeLayout)
	for _, row := range rows {
		if col(row, targetCol) != name || col(row, timeCol) < since {
			continue
		}
		command, outcome := col(row, commandCol), eventsoutcome.Outcome(row)
		if isClose(command) && (tried || outcome == okOutcome) {
			return true
		}
		if command == closeIdleCommand && strings.HasPrefix(outcome, closedPrefix) {
			return true
		}
	}
	return false
}

// isClose matches awk's /^close(:|$)/: the command close, or close:<form>.
func isClose(command string) bool {
	return command == closeCommand || strings.HasPrefix(command, closeFormPrefix)
}

// col is row[i], or "" past the row's end, as awk reads a missing field.
func col(row []string, i int) string {
	if i < len(row) {
		return row[i]
	}
	return ""
}
