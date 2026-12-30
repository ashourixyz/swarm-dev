package sections

import (
	"bytes"
	"strings"
	"testing"
	"testing/fstest"
)

// A row whose time astimezone() cannot move into years 1..9999 raised OverflowError in the Python,
// which its except ValueError did not catch, so the section failed. If the Go skips that row instead,
// or fails with other text, this goes red. A time that does not parse is a ValueError, and only skips.
// A torn last line (no newline: its writer had not finished it) is skipped too; if it counts, this goes red.
func TestFlowRunTimesSkipsAndFails(t *testing.T) {
	args := make([]string, len(FlowKeys))
	args[0], args[1], args[4] = "0000-00-00", "9999-12-30", "/p/.swarm/events.tsv"
	for _, c := range []struct {
		name, row, want string
		code            int
	}{
		{"out of range", "0001-01-01T00:00:00+01:00\tnext\t1.000\t1.00\n", "error: run_times: date value out of range\n", ExitReported},
		{"no time", "yesterday\tnext\t1.000\t1.00\n", "no run times logged in the window (0000-00-00 to 9999-12-30)\n", 0},
		{"torn", "2026-10-02T09:00:00Z\tnext\t1.000\t1.00", "no run times logged in the window (0000-00-00 to 9999-12-30)\n", 0},
	} {
		store := eventsStore{fsys: fstest.MapFS{"p/.swarm/run-times.tsv": &fstest.MapFile{Data: []byte(c.row)}}}
		var out, errOut bytes.Buffer
		code := flowRunTimes(Input{Name: flowRunTimesName, Args: args, Getenv: func(string) string { return "" },
			Store: store, Stdout: &out, Stderr: &errOut})
		if code != c.code || out.String() != c.want {
			t.Errorf("%s: exit %d, stdout %q; want exit %d, stdout %q", c.name, code, out.String(), c.code, c.want)
		}
	}
}

// flowRunTimesLines is a log row for each of secs, at time at and load.
func flowRunTimesLines(at, command, load string, secs ...string) string {
	var b strings.Builder
	for _, s := range secs {
		b.WriteString(at + "\t" + command + "\t" + s + "\t" + load + "\n")
	}
	return b.String()
}

// Each case is a run-times.tsv and the section's whole text over it. A p90 that is not the nearest rank, a
// share that is not of runs over 60 s, a load in the wrong band or a counted row that is a dash's, before
// the window or with seconds that are no number turns its case red. An empty log here is one that is not
// there.
func TestFlowRunTimes(t *testing.T) {
	const (
		day   = "2026-10-02T09:00:00Z"
		table = "command\truns\tmedian_s\tp90_s\tover_60s"
		loads = "command\tload\truns\tmedian_s"
	)
	log := flowRunTimesLines(day, "next", "1.50", "7.000", "1.000", "10.000", "3.000", "5.000", "2.000", "9.000", "4.000", "8.000", "6.000") +
		flowRunTimesLines(day, "status", "-", "30.000", "61.000", "90.000") +
		flowRunTimesLines("2026-10-01T23:59:59Z", "status", "2.00", "500.000") +
		flowRunTimesLines(day, "dash", "2.00", "3.000") +
		flowRunTimesLines(day, "next", "2.00", "slow", "nan", "inf", "-5.000") +
		day + "\tstatus \t1.000\t2.00\n" + day + "\tnext\t1.000\n"
	for _, c := range []struct {
		name, since, log string
		want             []string
	}{
		{"runs, median, p90 and the share over 60 s", "2026-10-02", log, []string{table, "next\t10\t5.50\t9.00\t0%", "status\t3\t61.00\t90.00\t67%",
			"", loads, "next\t<10\t10\t5.50", "status\t-\t3\t61.00"}},
		{"a day the window holds", "2026-10-01", log, []string{table, "next\t10\t5.50\t9.00\t0%", "status\t4\t75.50\t500.00\t75%",
			"", loads, "next\t<10\t10\t5.50", "status\t<10\t1\t500.00", "status\t-\t3\t61.00"}},
		{"at 60 s a run is not over", "", flowRunTimesLines(day, "next", "-", "60.000"), []string{table, "next\t1\t60.00\t60.00\t0%",
			"", loads, "next\t-\t1\t60.00"}},
		{"no row in the window", "2026-10-03", log, []string{"no run times logged in the window (2026-10-03 to " + flowEventsEnd + ")"}},
		{"no log", "", "", []string{"no run times logged: no /p/.swarm/run-times.tsv yet (status and next write it)"}},
		{"each load band, its edges in the band above", "", flowRunTimesLines(day, "status", "9.99", "1.000") +
			flowRunTimesLines(day, "status", "10.00", "10.000") + flowRunTimesLines(day, "status", "10.01", "20.000") + flowRunTimesLines(day, "status", "19.99", "36.000") +
			flowRunTimesLines(day, "status", "20.00", "40.000") + flowRunTimesLines(day, "status", "20.01", "50.000") + flowRunTimesLines(day, "status", "-", "5.000"),
			[]string{table, "status\t7\t20.00\t50.00\t0%", "", loads, "status\t<10\t1\t1.00", "status\t10-20\t3\t20.00", "status\t20+\t2\t45.00", "status\t-\t1\t5.00"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			files := map[string]string{"run-times.tsv": c.log}
			if c.log == "" {
				files = nil
			}
			flowEventsCheck(t, flowEventsOut(t, flowRunTimes, flowEventsRun{since: c.since, files: files}), c.want...)
		})
	}
}
