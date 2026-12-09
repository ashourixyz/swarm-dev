package sections

import (
	"fmt"
	"io"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/cihealth"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/pyfmt"
	"github.com/redscaresu/swarm-dev/internal/pyjson"
	"github.com/redscaresu/swarm-dev/internal/report"
)

// flowCIHealthName is the flow section's name, and its marker bin/sections/flow/ci_health.
const flowCIHealthName = "ci_health"

func init() {
	Register(FlowRunner, flowCIHealthName, Section{Run: flowCIHealth})
}

// The context values the section reads, and what it prints of its own.
const (
	flowCIHealthNoSince     = "0000-00-00" // since when flow has no --since
	flowCIHealthNoUntil     = "9999-12-30" // until when flow has no --until
	flowCIHealthDays        = 30           // with no --since, the window is this many days up to its end
	flowCIHealthFlakyHeader = "test_file\tflaky_runs\tlast_seen\texample_run"
	flowCIHealthDateRange   = "date value out of range" // Python's OverflowError for a day before 0001-01-01
	flowCIHealthBadDate     = "Invalid isoformat string: "
)

// flowCIHealth is flow's ci_health section, which flow_ci_health.py was. It runs internal/cihealth
// in the order flow_ci_health.py's main did, printing each part as it goes:
//   - The window: since to until, or to today (clock.Today) with no --until. With no --since it
//     starts flowCIHealthDays before its end, and a line says so.
//   - The health row over the window's github.com PRs (Outcomes.Windowed, with --epic its own), and
//     a line for each PR gh could not read.
//   - The window before, as many days up to the day before since, less the PRs of this window
//     (Outcomes.Before), and the CI time table over both.
//   - The flaky tests last, so their reads never starve the table, over the runs gh's created filter
//     gives for the window: >=<since> with no --until, else <since>..<until>, read as UTC days.
//
// Every gh call goes through one report.GH over in.Host, which takes the hourly limit another
// section spent from flow's gh state file (envGHState) and writes it there once this one spends it. One
// cihealth.State holds it, so health, the table and the flaky tests share the limit and one cap.
// Where flow_ci_health.py raises, the section fails through in.Fail with the message str(e) gives,
// after the lines Python printed before it.
func flowCIHealth(in Input) int {
	f, err := ReadFlow(in.Args, in.Getenv)
	if err != nil {
		_, _ = fmt.Fprintln(in.Stderr, flowCIHealthName+": "+err.Error())
		return 2
	}
	arg := map[string]string{}
	for _, a := range f.Args {
		arg[a.Key] = a.Value
	}
	since, until := arg["since"], arg["until"]
	end, err := flowCIHealthEnd(until)
	if err != nil {
		return in.Fail(err.Error())
	}
	if since == flowCIHealthNoSince {
		start := end.AddDate(0, 0, -flowCIHealthDays)
		if start.Year() < 1 {
			return in.Fail(flowCIHealthDateRange)
		}
		since = start.Format(time.DateOnly)
		if !flowCIHealthPrint(in.Stdout, "PRs from the last "+strconv.Itoa(flowCIHealthDays)+" days, "+since+" on; --since sets the start") {
			return 1
		}
	}
	o := cihealth.Outcomes{Rows: flowCIHealthRows(f.Rows), Epic: arg["epic"]}
	now, err := o.Windowed(since, end.Format(time.DateOnly)) // to today, so a pinned day counts no later build
	if err != nil {
		return in.Fail(err.Error())
	}
	gh := &report.GH{Host: in.Host, Store: in.Store, State: in.Getenv(envGHState)}
	st := cihealth.NewState(gh, in.Store)
	lines, err := st.HealthLines(now)
	if err != nil {
		return in.Fail(err.Error())
	}
	if !flowCIHealthPrint(in.Stdout, lines...) {
		return 1
	}
	start, err := flowCIHealthDate(since)
	if err != nil {
		return in.Fail(err.Error())
	}
	before, err := o.Before(now, start, end)
	if err != nil {
		return in.Fail(err.Error())
	}
	if lines, err = st.TrendLines(now, before); err != nil {
		return in.Fail(err.Error())
	}
	if !flowCIHealthPrint(in.Stdout, lines...) {
		return 1
	}
	return flowCIHealthFlaky(in, st, now, since, until, arg)
}

// flowCIHealthFlaky prints the flaky tests over the window's PRs now: a blank line, then the header
// and the rows when there are any, and the lines that say what was read.
func flowCIHealthFlaky(in Input, st *cihealth.State, now []string, since, until string, arg map[string]string) int {
	created := since + ".." + until
	if until == flowCIHealthNoUntil {
		created = ">=" + since
	}
	project, err := flowCIHealthProject(in, arg["agents"])
	if err != nil {
		return in.Fail(err.Error())
	}
	rows, lines, err := st.FlakyTests(cihealth.FlakyInput{URLs: now, Created: created, Epic: arg["epic"] != "",
		Repo: in.Repo, Project: project, Window: flowCIHealthWindow(st)})
	if err != nil {
		return in.Fail(err.Error())
	}
	var out []string
	if len(rows) > 0 {
		out = append(out, flowCIHealthFlakyHeader)
	}
	for _, r := range rows {
		out = append(out, strings.Join(r, "\t"))
	}
	if !flowCIHealthPrint(in.Stdout, "", strings.Join(append(out, lines...), "\n")) {
		return 1
	}
	return 0
}

// flowCIHealthEnd is the window's last day: today with no --until, else until.
func flowCIHealthEnd(until string) (time.Time, error) {
	if until == flowCIHealthNoUntil {
		return clock.Today()
	}
	return flowCIHealthDate(until)
}

// flowCIHealthDate is date.fromisoformat(s) for a YYYY-MM-DD day, at midnight UTC as clock.Today
// gives a day. flow passes only real YYYY-MM-DD days, refusing any other before a section runs. For
// a string that is no such day this fails with Python's text for one it cannot read, though Python
// reads a few other forms (20261209) and words a day out of range (2026-02-30) otherwise.
func flowCIHealthDate(s string) (time.Time, error) {
	d, err := time.Parse(time.DateOnly, s)
	if err != nil {
		return time.Time{}, fmt.Errorf("%s%s", flowCIHealthBadDate, pyfmt.Repr(s))
	}
	return d, nil
}

// flowCIHealthRows is flow's rows as Outcomes reads them: each by its column names.
func flowCIHealthRows(rows [][]Field) []map[string]string {
	out := make([]map[string]string, 0, len(rows))
	for _, row := range rows {
		m := make(map[string]string, len(row))
		for _, c := range row {
			m[c.Key] = c.Value
		}
		out = append(out, m)
	}
	return out
}

// flowCIHealthProject is the project's root, the folder whose .swarm/ holds agents, as
// flow_ci_health.py's origin() takes it: dirname twice over os.path.abspath(agents). A relative
// agents is read from the working folder, as Python's os.getcwd() gives it.
func flowCIHealthProject(in Input, agents string) (string, error) {
	if !filepath.IsAbs(agents) {
		cwd, err := in.Store.RealPath(".")
		if err != nil {
			return "", err
		}
		agents = filepath.Join(cwd, agents)
	}
	return filepath.Dir(filepath.Dir(filepath.Clean(agents))), nil
}

// flowCIHealthWindow is st's WindowRuns as the flaky tests' WindowFunc: the window's runs and whether
// they are all of them, or nil and false when gh cannot list them.
func flowCIHealthWindow(st *cihealth.State) cihealth.WindowFunc {
	return func(repo, created string, lines *[]string) ([]pyjson.Object, bool, error) {
		w, err := st.WindowRuns(repo, created, lines)
		if err != nil || w == nil {
			return nil, false, err
		}
		return w.Runs, w.Whole, nil
	}
}

// flowCIHealthPrint writes each line and a newline to w, and reports whether the write worked.
func flowCIHealthPrint(w io.Writer, lines ...string) bool {
	var b strings.Builder
	for _, l := range lines {
		b.WriteString(l + "\n")
	}
	_, err := io.WriteString(w, b.String())
	return err == nil
}
