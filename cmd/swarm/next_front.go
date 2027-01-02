package main

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/collected"
	"github.com/redscaresu/swarm-dev/internal/drive"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/next"
	"github.com/redscaresu/swarm-dev/internal/unblockscan"
)

// nextFrontFailed is _next-front's exit code when the board or the tab records cannot be read:
// next_report then warns on stderr and goes on without the front lines. It is not 1, binary_run's own
// die when no binary can be found, which next_report passes over without a word.
const nextFrontFailed = 3

// Under the project: the tab records' folder (bash's STATE_DIR), the events log (EVENTS_LOG), and an
// epic's conductor report, the epic between the prefix and the suffix (conductor_report).
const (
	nextFrontStateDir     = "/.swarm/state"
	nextFrontEvents       = "/.swarm/events.tsv"
	nextFrontSwarmDir     = "/.swarm"
	nextFrontReportFile   = "conduct-"
	nextFrontReportPrefix = nextFrontSwarmDir + "/" + nextFrontReportFile
	nextFrontReportSuffix = ".report.md"
)

// nextFrontReportTime is how report_collected writes the report's time: date -u -r's
// %Y-%m-%dT%H:%M:%SZ.
const nextFrontReportTime = "2006-01-02T15:04:05Z"

func init() {
	// bash's next_report (bin/lib/board.sh) runs it before any read of herdr or gh.
	register("_next-front", entry{needsFrame: true, run: nextFront})
}

// nextFrontHeldOnly is the flag next_report passes while a red main's fix-main is due (main_red): the
// conduct lines are left out, since that fix comes ahead of every other build.
const nextFrontHeldOnly = "--held-only"

// nextFront is the _next-front entry, which next_report runs as `binary_run _next-front
// [--held-only]`. It prints next.Front's lines (conduct, held, idle and lead lines), one a line, and
// exits 0: none when no epic or story needs one. An epic's
// after-only check that needs the board's history reads it in process (epicPlanned), as _unblock-scan's
// does. A board or tab record it cannot read exits nextFrontFailed with one line. With any other
// argument, or more than one, it exits exitUsage with one line.
func nextFront(c *call) int {
	heldOnly := len(c.args) == 1 && c.args[0] == nextFrontHeldOnly
	if len(c.args) != 0 && !heldOnly {
		return c.die(exitUsage, "_next-front takes no argument but "+nextFrontHeldOnly+", and was given "+strconv.Itoa(len(c.args))+": "+strconv.Quote(strings.Join(c.args, " ")))
	}
	o, err := unblockscan.NewOpener(unblockscan.Board{
		Reader:  frontmatter.Reader{Store: c.store, Board: c.frame.board, ProjectDir: c.frame.project},
		Planned: c.epicPlanned,
	})
	if err != nil {
		return c.die(nextFrontFailed, "cannot read the board for next's front lines: "+err.Error())
	}
	records, err := next.FrontReadRecords(c.store, c.frame.project+nextFrontStateDir)
	if err != nil {
		return c.die(nextFrontFailed, "cannot read the tab records for next's front lines: "+err.Error())
	}
	reports, err := c.nextFrontReports()
	if err != nil {
		return c.die(nextFrontFailed, "cannot read the conductors' reports for next's front lines: "+err.Error())
	}
	lines, err := next.Front(next.FrontBoard{
		Opener: o, Records: records, Reported: c.nextFrontReported, HeldOnly: heldOnly,
		Reports: reports, Events: c.nextFrontEvents(), Held: c.nextFrontHeld(),
	})
	if err != nil {
		return c.die(nextFrontFailed, "cannot read the board for next's front lines: "+err.Error())
	}
	for _, l := range lines {
		if _, err := fmt.Fprintln(c.stdout, l); err != nil {
			return c.die(nextFrontFailed, "cannot write next's front lines: "+err.Error())
		}
	}
	return 0
}

// nextFrontReported is true when the epic's conductor report is there and the lead has not collected
// it (next.FrontReportOutstanding over events.tsv) under either of its conductor's names: the cut
// agent_name gives, or the full conduct-<epic> the drive closes it by, as two long epics can share a
// cut. An events log that cannot be read collects nothing, as report_collected's awk then fails.
func (c *call) nextFrontReported(epic string) bool {
	info, err := c.store.Stat(c.frame.project + nextFrontReportPrefix + epic + nextFrontReportSuffix)
	if err != nil {
		return false
	}
	events, err := c.store.ReadFile(c.frame.project + nextFrontEvents)
	if err != nil {
		return true
	}
	at := info.ModTime().UTC().Format(nextFrontReportTime)
	return next.FrontReportOutstanding(events, next.FrontConductor(epic), at) &&
		next.FrontReportOutstanding(events, nextFrontReportFile+epic, at)
}

// nextFrontBacklog is the backlog's group, whose report is conduct-backlog.report.md and whose
// conductor is conductor_name backlog (drive.BacklogConductor).
const nextFrontBacklog = "backlog"

// nextFrontReports is the conductors' reports on disk, with their times (each file's modification
// time, read through the store): every .swarm/conduct-<group>.report.md, in the store's order. An
// epic's file may have left the board before its conductor reports (the last story's PR deletes it),
// so the reports are listed from .swarm, not from the board. A folder that is not there holds none,
// and one that cannot be listed is an error. A report that cannot be stated (removed since the list)
// is not there, as report_collected's date -r then fails.
func (c *call) nextFrontReports() ([]collected.Report, error) {
	dir := c.frame.project + nextFrontSwarmDir
	entries, err := c.store.ReadDir(dir)
	if err != nil {
		if _, serr := c.store.Stat(dir); serr != nil {
			return nil, nil
		}
		return nil, err
	}
	var out []collected.Report
	for _, en := range entries {
		name := en.Name()
		group := strings.TrimSuffix(strings.TrimPrefix(name, nextFrontReportFile), nextFrontReportSuffix)
		if group == "" || nextFrontReportFile+group+nextFrontReportSuffix != name {
			continue
		}
		info, err := c.store.Stat(dir + "/" + name)
		if err != nil {
			continue
		}
		conductor := next.FrontConductor(group)
		if group == nextFrontBacklog {
			conductor = drive.BacklogConductor(c.frame.project)
		}
		out = append(out, collected.Report{Conductor: conductor, File: dir + "/" + name, Time: info.ModTime()})
	}
	return out, nil
}

// nextFrontEvents is events.tsv's rows. A log that cannot be read has none, so every report counts
// as not collected, as report_collected's awk then fails.
func (c *call) nextFrontEvents() [][]string {
	events, err := c.store.ReadFile(c.frame.project + nextFrontEvents)
	if err != nil {
		return nil
	}
	return next.FrontEventRows(events)
}

// nextFrontHeld is the stories and epics under the lead's hold in events.tsv (next.FrontLeadHolds). A log that
// cannot be read holds none, as leadHolds reads it, so a read that failed hides no conduct line,
// no step and no stall.
func (c *call) nextFrontHeld() map[string]bool {
	events, err := c.store.ReadFile(c.frame.project + nextFrontEvents)
	if err != nil {
		return nil
	}
	return next.FrontLeadHolds(events)
}
