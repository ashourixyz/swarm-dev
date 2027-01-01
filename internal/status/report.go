// Package status is swarm.sh status in Go, rule for rule from bin/lib/merge.sh's status_report and
// status_time, which it replaced. The status entry (cmd/swarm/status_cmd.go) runs it. Every read the
// report makes comes in as a func in Deps, so the reads themselves (herdr's lists, the Agents rows, the
// stacked lines, what waits on the user, next's lines) and the report window's start and end stay the
// wiring's.
package status

import (
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/reportwindow"
)

// ErrStart is Report's error when the report window cannot start, the text status_report dies with.
var ErrStart = errors.New("status: cannot start the report deadline")

// The All value that lists the blocked rows, as `status --all` passes it.
const reportAllFlag = "--all"

// The No agent section's lines, and the two rewrites of each no-agent line: the no-agent: prefix
// dropped, and `step-up failed: X,` written `X (step-up failed),`.
const (
	reportNoAgentHead    = "No agent"
	reportNoAgentOutside = "No agent: not checked; it needs herdr's agent list, so run status inside a herdr pane"
	reportNoAgentFailed  = "No agent: not checked; herdr's agent list could not be read or ps failed"
	reportNoAgentNoList  = "No agent: not checked; herdr gave no agent list"
	reportNoAgentPrefix  = "no-agent: "
	reportStepUpPrefix   = "step-up failed: "
	reportStepUpComma    = ","
	reportStepUpLabel    = " (step-up failed),"
)

// The Agents section's lines when its rows cannot be drawn.
const (
	reportAgentsNoList  = "Agents: herdr gave no agent list, so their states are not available"
	reportAgentsOutside = "Agents: not inside herdr, so their states are not available"
	reportAgentsNoPanes = "Agents: herdr gave no pane list, so their states are not available"
)

// The sections that run only while the deadline is ahead, each name as report_due records it in the
// skip file, and the heading of one that did not run, around REPORT_SECONDS.
const (
	reportStacked = "Stacked"
	reportWaiting = "Waiting on you"
	reportNext    = "Next"
	reportCutLead = ": skipped (over "
	reportCutEnd  = " s)"
)

// The Waiting on you section's rows: a blocked row, which only --all lists, the count line in their
// place around their number, and the line when nothing waits.
const (
	reportBlockedRow   = "  blocked:"
	reportBlockedCount = " blocked stories wait on others (swarm.sh status --all lists them)"
	reportNothing      = "  nothing"
)

// reportIndent starts each line of a section's body.
const reportIndent = "  "

// The time line's start, and the sections status_time marks, in order.
const (
	reportTimeLead    = "time: "
	reportTimeNoAgent = "no-agent"
	reportTimeAgents  = "agents"
	reportTimeStacked = "stacked"
	reportTimeWaiting = "waiting"
	reportTimeNext    = "next"
	reportTimeIdle    = "idle"
	reportTimeTotal   = "total"
	reportMsPerSecond = 1000
	reportTimeFormat  = "%s%s %d.%03d\n"
)

// Deps is what Report reads. Every func must be set. A func that prints gives what its bash printed,
// as it printed it; Report cuts the empty lines at the end where status_report took the text with $( ).
type Deps struct {
	HerdrEnv bool   // HERDR_ENV=1: status runs inside herdr
	All      string // status's argument: --all lists the blocked rows, anything else counts them
	Times    bool   // the time lines are on (the wiring reads the switch): write them to Err

	// Start is report_start: the report's window. Its error stops the report with ErrStart.
	Start func() (reportwindow.Window, error)
	// End is report_cleanup, run once the report is done: the skip file and the snapshot mark go.
	End func()
	// Store holds the skip file a section past the deadline is named in.
	Store iface.Store
	// Now is the time, from internal/clock: the time lines and report_due read it.
	Now func() time.Time

	// AgentList is `herdr agent list`, read only inside herdr; an error is a list herdr did not give.
	AgentList func() (string, error)
	// NoAgent is no_agent_from over the agent list: the no-agent lines, or an error when the list
	// could not be read or ps failed.
	NoAgent func(agents string) (string, error)
	// PaneList is `herdr pane list`; an error is a list herdr did not give.
	PaneList func() (string, error)
	// Rows is the Agents rows (internal/statusagents), given the two lists. The
	// reads between (claude agents, the pane checks, the workspace and tab lists) are the wiring's.
	Rows func(agents, panes string) string
	// Upgrade is upgrade_status: the Upgrade block, given the agent list.
	Upgrade func(agents string) string
	// Stacked is stacked_lines: one line per stacked build that needs action.
	Stacked func() string
	// Waiting is what waits on the user, a row a line, given the agent list.
	Waiting func(agents string) string
	// WaitingEnd is the line under those rows when there are any, "" for none.
	WaitingEnd string
	// Next is next_lines, given the no-agent lines status read (NO_AGENT_NOW), so next's step reads
	// neither herdr's list nor ps again; "" when status read none.
	Next func(noAgent string) string
	// Idle is idle_warned's idle: lines, given the step (Next's first line). An error prints none.
	Idle func(step string) (string, error)
	// Bottleneck is lead_bottleneck's line, given next's lines, the idle lines and the agent list.
	Bottleneck func(step, idle, agents string) string

	Out io.Writer // status's stdout
	Err io.Writer // status's stderr, where the time lines go
}

// reportRun is one report: its Deps, its window and its time marks.
type reportRun struct {
	d     Deps
	w     reportwindow.Window
	start time.Time // the first time mark, which total counts from
	at    time.Time // the last time mark, which each section counts from
}

// Report is status_report. It prints, in order:
//   - No agent: outside herdr, or when herdr gives no list or the no-agent read fails, one line that
//     says it was not checked; else its lines under a heading and a blank line, or nothing when there
//     are none;
//   - Agents: a line that says why the states are not available when there is no agent list (inside
//     herdr or outside it) or no pane list; else the rows and the Upgrade block, as given;
//   - Stacked, only when it has lines; Waiting on you, the blocked rows only with --all and counted in
//     one line without it, with WaitingEnd under them, and `  nothing` when empty; then Next's lines
//     indented, with the idle: lines and the bottleneck line given the step. Each of the three runs
//     only while the deadline is ahead (report_due), else its heading reads `<section>: skipped (over
//     N s)` and the section is named in the skip file;
//   - the skipped line, last, naming every read cut and every section skipped.
//
// With Times, a time line for each section goes to Err. Write errors are dropped, as status_report
// had no check on its own writes either.
func Report(d Deps) error {
	r := &reportRun{d: d}
	r.mark("")
	w, err := d.Start()
	if err != nil {
		return ErrStart
	}
	defer d.End()
	r.w = w
	agents, noAgent := r.noAgentSection()
	r.mark(reportTimeNoAgent)
	r.agentsSection(agents)
	r.mark(reportTimeAgents)
	cut := reportCutLead + strconv.Itoa(w.Seconds) + reportCutEnd
	if !r.due(reportStacked) {
		r.print("\n" + reportStacked + cut + "\n")
	} else if stacked := reportTrim(d.Stacked()); stacked != "" {
		r.print("\n" + reportStacked + "\n" + reportIndentLines(stacked))
	}
	r.mark(reportTimeStacked)
	r.print("\n")
	if !r.due(reportWaiting) {
		r.print(reportWaiting + cut + "\n")
	} else {
		r.print(reportWaiting + "\n")
		rows := WaitingRows(r.d.Waiting(agents), r.d.All)
		if rows != reportNothing {
			rows = reportJoin(rows, r.d.WaitingEnd)
		}
		r.print(rows + "\n")
	}
	r.mark(reportTimeWaiting)
	r.print("\n")
	if !r.due(reportNext) {
		r.print(reportNext + cut + "\n")
		r.mark(reportTimeNext)
	} else {
		r.nextSection(agents, noAgent)
	}
	r.mark(reportTimeIdle)
	if skipped, err := w.Skipped(d.Store); err == nil && skipped != "" {
		r.print("\n" + skipped + "\n")
	}
	r.mark(reportTimeTotal)
	return nil
}

// noAgentSection prints the No agent section and gives the agent list ("" when there is none) and
// the no-agent lines next's step is handed ("" when they were not read).
func (r *reportRun) noAgentSection() (string, string) {
	if !r.d.HerdrEnv {
		r.print(reportNoAgentOutside + "\n")
		return "", ""
	}
	raw, err := r.d.AgentList()
	if err != nil {
		r.print(reportNoAgentNoList + "\n")
		return "", ""
	}
	agents := reportTrim(raw)
	lines, err := r.d.NoAgent(agents)
	if err != nil {
		r.print(reportNoAgentFailed + "\n")
		return agents, ""
	}
	lines = reportTrim(lines)
	if shown := reportNoAgentShown(lines); shown != "" {
		r.print(reportNoAgentHead + "\n" + reportIndentLines(shown) + "\n")
	}
	return agents, lines
}

// reportNoAgentShown is the no-agent lines as status shows them: each no-agent: prefix dropped, then
// a line that starts `step-up failed: X,` written `X (step-up failed),`, as status_report's sed does.
func reportNoAgentShown(lines string) string {
	if lines == "" {
		return ""
	}
	out := strings.Split(lines, "\n")
	for i, l := range out {
		l = strings.TrimPrefix(l, reportNoAgentPrefix)
		if rest, ok := strings.CutPrefix(l, reportStepUpPrefix); ok {
			if who, after, ok := strings.Cut(rest, reportStepUpComma); ok {
				l = who + reportStepUpLabel + after
			}
		}
		out[i] = l
	}
	return reportTrim(strings.Join(out, "\n"))
}

// agentsSection prints the Agents section.
func (r *reportRun) agentsSection(agents string) {
	switch {
	case agents == "" && r.d.HerdrEnv:
		r.print(reportAgentsNoList + "\n")
		return
	case agents == "":
		r.print(reportAgentsOutside + "\n")
		return
	}
	raw, err := r.d.PaneList()
	if err != nil {
		r.print(reportAgentsNoPanes + "\n")
		return
	}
	r.print(r.d.Rows(agents, reportTrim(raw)))
	r.print(r.d.Upgrade(agents))
}

// WaitingRows is the Waiting on you section's body for rows, as swarm.sh waits prints it too: without
// --all in all the blocked rows go, counted in one line after the rest, and with no row it says nothing waits.
func WaitingRows(rows, all string) string {
	waiting := reportTrim(rows)
	if all != reportAllFlag {
		blocked := 0
		var kept []string
		for _, l := range strings.Split(waiting, "\n") {
			if strings.HasPrefix(l, reportBlockedRow) {
				blocked++
				continue
			}
			kept = append(kept, l)
		}
		waiting = reportTrim(strings.Join(kept, "\n"))
		if blocked > 0 {
			waiting = reportJoin(waiting, reportIndent+strconv.Itoa(blocked)+reportBlockedCount)
		}
	}
	if waiting == "" {
		return reportNothing
	}
	return waiting
}

// nextSection prints the Next section: next's lines, then the idle: lines given the step, next's first
// line, and the bottleneck line given next's lines, so it reads the step's also: lines too.
func (r *reportRun) nextSection(agents, noAgent string) {
	nx := reportTrim(r.d.Next(noAgent))
	r.print(reportNext + "\n")
	if nx != "" {
		r.print(reportIndentLines(nx))
	}
	r.mark(reportTimeNext)
	step, _, _ := strings.Cut(nx, "\n")
	idle, err := r.d.Idle(step)
	if err != nil {
		idle = ""
	}
	idle = reportTrim(idle)
	if idle != "" {
		r.print(reportIndentLines(idle))
	}
	r.print(reportIndentLines(r.d.Bottleneck(nx, idle, agents)))
}

// due is report_due: true while the deadline is ahead. A section due at or past it is named in the
// skip file, so the skipped line names it.
func (r *reportRun) due(section string) bool {
	if left, _ := r.w.Left(r.d.Now()); left > 0 {
		return true
	}
	_ = r.w.Cut(r.d.Store, section) // report_due's echo into the skip file had no check either
	return false
}

// mark is status_time: with Times, the time line for section, the seconds since the last mark (since
// the first for total), to the millisecond. An empty section only sets the first mark.
func (r *reportRun) mark(section string) {
	if !r.d.Times {
		return
	}
	now := r.d.Now()
	if section == "" {
		r.start, r.at = now, now
		return
	}
	since := r.at
	if section == reportTimeTotal {
		since = r.start
	}
	r.at = now
	ms := now.UnixMilli() - since.UnixMilli()
	_, _ = fmt.Fprintf(r.d.Err, reportTimeFormat, reportTimeLead, section, ms/reportMsPerSecond, ms%reportMsPerSecond)
}

// print writes s to Out, its error dropped (see Report).
func (r *reportRun) print(s string) {
	_, _ = io.WriteString(r.d.Out, s)
}

// reportTrim is s as $( ) takes it: the newlines at its end cut off.
func reportTrim(s string) string {
	return strings.TrimRight(s, "\n")
}

// reportJoin is a and b on two lines, or the one that is not empty.
func reportJoin(a, b string) string {
	if a == "" || b == "" {
		return a + b
	}
	return a + "\n" + b
}

// reportIndentLines is each line of s indented and ended, as `sed 's/^/  /'` prints it; "" for "".
func reportIndentLines(s string) string {
	if s == "" {
		return ""
	}
	lines := strings.Split(strings.TrimSuffix(s, "\n"), "\n")
	return reportIndent + strings.Join(lines, "\n"+reportIndent) + "\n"
}
