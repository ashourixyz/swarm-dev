package leadagents

// reported.go is wait --lead's reported: line, from reported_lines in bin/lib/lifecycle.sh: a
// conductor wrote its report, but its group still has work an agent should do, so it should run
// again. The _reported-lines entry runs it (cmd/swarm/lead_agent_lines.go).

import (
	"path/filepath"
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// The names and words the rule reads.
const (
	reportedPrefix  = "conduct-"
	reportedSuffix  = ".report.md"
	reportedEpic    = "epic:"
	reportedBacklog = "backlog"
	// reportedNone is the group of the stories with no epic, the backlog's.
	reportedNone   = "-"
	reportedReadme = "README.md"
)

// ReportedDeps is what ReportedLines reads.
type ReportedDeps struct {
	Store      iface.Store
	ProjectDir string
	Board      string // the board folder; the stories are <Board>/stories/*.md
	// WorkCount is `agent_work_left <group> count`: how many stories of the group are still an
	// agent's. The wiring warns of a read that failed, as _next-form agent-work-left does.
	WorkCount func(group string) int
}

// ReportedLines gives one line for each conductor report on disk whose group still has agent work,
// in the reports' order:
//
//	reported: <epic> (<n> stories still an agent's), exit: swarm.sh conduct <epic>
//
// conduct-backlog.report.md is the backlog's (group -), with exit swarm.sh conduct --backlog.
// conduct's start (internal/conduct's Start) removes an earlier run's report, so the one on disk is the newest run's. Reports
// pile up until a new conduct, so one read of the stories' epic: lines skips a report whose group no
// story names before WorkCount walks the board. A story with no epic: line, other than the README,
// names the backlog, and so does an epic: line with no value. Any fix-main story turns the skip off,
// as it counts for the group whose conductor started it. When the first report the glob gives is not
// a file, there is no line, as the bash's first test returns.
func ReportedLines(d ReportedDeps) []string {
	reports, _ := d.Store.Glob(d.ProjectDir+"/.swarm", reportedPrefix+"*"+reportedSuffix) // the only error is a bad pattern
	if len(reports) == 0 || !d.Store.IsFile(reports[0]) {
		return nil
	}
	named := reportedNamed(d)
	fixMain, _ := d.Store.Glob(d.Board+"/stories", "fix-main-*.md")
	var lines []string
	for _, f := range reports {
		if !d.Store.IsFile(f) {
			continue
		}
		epic := strings.TrimSuffix(strings.TrimPrefix(filepath.Base(f), reportedPrefix), reportedSuffix)
		group, run := epic, epic
		if epic == reportedBacklog {
			group, run = reportedNone, "--backlog"
		}
		if len(fixMain) == 0 && !strings.Contains(named, " "+group+" ") {
			continue
		}
		n := d.WorkCount(group)
		if n <= 0 {
			continue
		}
		lines = append(lines, "reported: "+epic+" ("+strconv.Itoa(n)+" stories still an agent's), exit: swarm.sh conduct "+run)
	}
	return lines
}

// reportedNamed is the groups the stories name, each between spaces, as the bash's grep, sed and tr
// leave them: every line of a story file that starts with epic:, its value with the spaces after the
// colon dropped, - for an empty one; then - again when a story other than the README has no such
// line. A story that cannot be read names nothing, as grep's error drops it.
func reportedNamed(d ReportedDeps) string {
	stories, _ := d.Store.Glob(d.Board+"/stories", "*.md")
	named := " "
	bare := false
	for _, s := range stories {
		data, err := d.Store.ReadFile(s)
		if err != nil {
			continue
		}
		found := false
		for _, l := range strings.Split(string(data), "\n") {
			v, ok := strings.CutPrefix(l, reportedEpic)
			if !ok {
				continue
			}
			found = true
			if v = strings.TrimLeft(v, " "); v == "" {
				v = reportedNone
			}
			named += v + " "
		}
		if !found && filepath.Base(s) != reportedReadme {
			bare = true
		}
	}
	named += " "
	if bare {
		named += reportedNone + " "
	}
	return named
}
