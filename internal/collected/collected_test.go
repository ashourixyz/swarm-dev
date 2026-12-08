package collected

import (
	"slices"
	"testing"
	"time"
)

// recordedCase is one case: a conductor, its report's time and events.tsv's rows, with what
// report_collected (bin/lib/merge.sh) answered on them, plain and with tried.
type recordedCase struct {
	name      string
	conductor string
	at        string // the report file's modification time, RFC 3339
	rows      [][]string
	collected bool // report_collected <conductor> <report> exited 0
	tried     bool // report_collected <conductor> <report> tried exited 0
}

// recordedCases were recorded once from the bash: a script took EVENT_SEP and EVENT_OUTCOME_AWK from
// bin/lib/agents.sh and report_collected from bin/lib/merge.sh, wrote each case's rows to an
// events.tsv, set a report file's mtime to at with touch -d, and ran report_collected on them, plain
// and with tried. Its output is this table, as gofmt laid it out.
//
// If Collected or CollectedTried drifts from report_collected, a case stops matching and this goes
// red. Among them, it goes red when:
//   - a close before the report (a previous run's) counts, or one in the report's own second does not;
//   - the report's time is rounded up to the next second, not cut to it, as date +%S cuts it;
//   - a refused close counts without tried, or does not count with it;
//   - an outcome that only starts ok counts as ok, or a tail (" ~~ version=...") stops an ok counting;
//   - a close-when-idle closed line does not count, or a left-open one does;
//   - a command that only starts with close (closed, close-all) counts as a close, or close:<cause> does not;
//   - another conductor's close counts, or the backlog's report is matched by its file's stem.
var recordedCases = []recordedCase{
	{
		name:      "a report and no close",
		conductor: "conduct-kc-co-google",
		at:        "2026-12-07T09:00:30Z",
		rows: [][]string{
			{"2026-12-07T09:01:00Z", "merge", "conduct-kc-co-google", "w:lead", "ok"},
			{"2026-12-07T09:02:00Z", "tell", "conduct-kc-co-google", "w:lead", "ok"},
		},
		collected: false,
		tried:     false,
	},
	{
		name:      "an ok close after the report",
		conductor: "conduct-kc-co-google",
		at:        "2026-12-07T09:00:30Z",
		rows: [][]string{
			{"2026-12-07T09:05:00Z", "close", "conduct-kc-co-google", "w:lead", "ok ~~ version=0.40.0"},
		},
		collected: true,
		tried:     true,
	},
	{
		name:      "an ok close in the report's second",
		conductor: "conduct-kc-co-google",
		at:        "2026-12-07T09:00:30Z",
		rows: [][]string{
			{"2026-12-07T09:00:30Z", "close", "conduct-kc-co-google", "w:lead", "ok"},
		},
		collected: true,
		tried:     true,
	},
	{
		name:      "an ok close a second before the report: a previous run's",
		conductor: "conduct-kc-co-google",
		at:        "2026-12-07T09:00:30Z",
		rows: [][]string{
			{"2026-12-07T09:00:29Z", "close", "conduct-kc-co-google", "w:lead", "ok"},
		},
		collected: false,
		tried:     false,
	},
	{
		name:      "an ok close in the report's second, the report written part way through it",
		conductor: "conduct-kc-co-google",
		at:        "2026-12-07T09:00:30.7Z",
		rows: [][]string{
			{"2026-12-07T09:00:30Z", "close", "conduct-kc-co-google", "w:lead", "ok"},
		},
		collected: true,
		tried:     true,
	},
	{
		name:      "an ok close of the cause form close:<cause>",
		conductor: "conduct-kc-co-google",
		at:        "2026-12-07T09:00:30Z",
		rows: [][]string{
			{"2026-12-07T09:05:00Z", "close:done", "conduct-kc-co-google", "w:lead", "ok"},
		},
		collected: true,
		tried:     true,
	},
	{
		name:      "a refused close after the report",
		conductor: "conduct-kc-co-google",
		at:        "2026-12-07T09:00:30Z",
		rows: [][]string{
			{"2026-12-07T09:05:00Z", "close", "conduct-kc-co-google", "w:lead", "die: close: conduct-kc-co-google is still working, so nothing was closed ~~ version=0.40.0"},
		},
		collected: false,
		tried:     true,
	},
	{
		name:      "a refused close before the report",
		conductor: "conduct-kc-co-google",
		at:        "2026-12-07T09:00:30Z",
		rows: [][]string{
			{"2026-12-07T09:00:00Z", "close", "conduct-kc-co-google", "w:lead", "die: close: busy"},
		},
		collected: false,
		tried:     false,
	},
	{
		name:      "a close whose outcome only starts ok",
		conductor: "conduct-kc-co-google",
		at:        "2026-12-07T09:00:30Z",
		rows: [][]string{
			{"2026-12-07T09:05:00Z", "close", "conduct-kc-co-google", "w:lead", "ok (kept)"},
		},
		collected: false,
		tried:     true,
	},
	{
		name:      "a close row with no outcome column",
		conductor: "conduct-kc-co-google",
		at:        "2026-12-07T09:00:30Z",
		rows: [][]string{
			{"2026-12-07T09:05:00Z", "close", "conduct-kc-co-google"},
		},
		collected: false,
		tried:     true,
	},
	{
		name:      "a close-when-idle closed line after the report",
		conductor: "conduct-kc-co-google",
		at:        "2026-12-07T09:00:30Z",
		rows: [][]string{
			{"2026-12-07T09:05:00Z", "close-when-idle", "conduct-kc-co-google", "w:lead", "closed (pane p-7)"},
		},
		collected: true,
		tried:     true,
	},
	{
		name:      "a close-when-idle closed line before the report",
		conductor: "conduct-kc-co-google",
		at:        "2026-12-07T09:00:30Z",
		rows: [][]string{
			{"2026-12-07T08:59:00Z", "close-when-idle", "conduct-kc-co-google", "w:lead", "closed (pane p-7)"},
		},
		collected: false,
		tried:     false,
	},
	{
		name:      "a close-when-idle line that left the conductor open",
		conductor: "conduct-kc-co-google",
		at:        "2026-12-07T09:00:30Z",
		rows: [][]string{
			{"2026-12-07T09:05:00Z", "close-when-idle", "conduct-kc-co-google", "w:lead", "left open: its pane p-7 could not be closed; close it with swarm.sh close conduct-kc-co-google"},
		},
		collected: false,
		tried:     false,
	},
	{
		name:      "a close-when-idle line whose outcome is ok",
		conductor: "conduct-kc-co-google",
		at:        "2026-12-07T09:00:30Z",
		rows: [][]string{
			{"2026-12-07T09:05:00Z", "close-when-idle", "conduct-kc-co-google", "w:lead", "ok"},
		},
		collected: false,
		tried:     false,
	},
	{
		name:      "commands that only start with close",
		conductor: "conduct-kc-co-google",
		at:        "2026-12-07T09:00:30Z",
		rows: [][]string{
			{"2026-12-07T09:05:00Z", "closed", "conduct-kc-co-google", "w:lead", "ok"},
			{"2026-12-07T09:05:00Z", "close-all", "conduct-kc-co-google", "w:lead", "ok"},
			{"2026-12-07T09:05:00Z", "xclose", "conduct-kc-co-google", "w:lead", "ok"},
		},
		collected: false,
		tried:     false,
	},
	{
		name:      "an ok close of another conductor",
		conductor: "conduct-kc-co-google",
		at:        "2026-12-07T09:00:30Z",
		rows: [][]string{
			{"2026-12-07T09:05:00Z", "close", "conduct-other", "w:lead", "ok"},
			{"2026-12-07T09:05:00Z", "close-when-idle", "conduct-other", "w:lead", "closed (pane p-8)"},
		},
		collected: false,
		tried:     false,
	},
	{
		name:      "the backlog conductor's report, closed under the report file's stem",
		conductor: "conduct-backlog-swarm-dev-ab12cd",
		at:        "2026-12-07T09:00:30Z",
		rows: [][]string{
			{"2026-12-07T09:05:00Z", "close", "conduct-backlog", "w:lead", "ok"},
		},
		collected: false,
		tried:     false,
	},
	{
		name:      "the backlog conductor's report, closed under its agent name",
		conductor: "conduct-backlog-swarm-dev-ab12cd",
		at:        "2026-12-07T09:00:30Z",
		rows: [][]string{
			{"2026-12-07T09:05:00Z", "close", "conduct-backlog-swarm-dev-ab12cd", "w:lead", "ok"},
		},
		collected: true,
		tried:     true,
	},
	{
		name:      "a refused close, then an ok one",
		conductor: "conduct-kc-co-google",
		at:        "2026-12-07T09:00:30Z",
		rows: [][]string{
			{"2026-12-07T09:04:00Z", "close", "conduct-kc-co-google", "w:lead", "die: close: busy"},
			{"2026-12-07T09:05:00Z", "close", "conduct-kc-co-google", "w:lead", "ok"},
		},
		collected: true,
		tried:     true,
	},
}

// at parses a case's report time.
func at(t *testing.T, s string) time.Time {
	t.Helper()
	v, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		t.Fatalf("report time %q: %v", s, err)
	}
	return v
}

func TestCollectedMatchesReportCollected(t *testing.T) {
	for _, c := range recordedCases {
		t.Run(c.name, func(t *testing.T) {
			when := at(t, c.at)
			if got := Collected(c.conductor, when, c.rows); got != c.collected {
				t.Errorf("Collected = %v, report_collected answered %v", got, c.collected)
			}
			if got := CollectedTried(c.conductor, when, c.rows); got != c.tried {
				t.Errorf("CollectedTried = %v, report_collected tried answered %v", got, c.tried)
			}
		})
	}
}

// The report's time is compared in UTC: a time in another zone that is the same instant as a close
// still counts. If the zone is dropped before the format, this goes red.
func TestCollectedReadsTheReportTimeInUTC(t *testing.T) {
	rows := [][]string{{"2026-12-07T09:00:30Z", "close", "conduct-a", "w:lead", "ok"}}
	when := at(t, "2026-12-07T10:00:30+01:00")
	if !Collected("conduct-a", when, rows) {
		t.Error("an ok close at the report's instant, given in +01:00, did not count")
	}
}

// Uncollected keeps each report Collected says no to, in the order given, with its File as given,
// and drops the rest. It reads the plain rule: a refused close leaves a report uncollected. If it
// drops an uncollected report, keeps a collected one, reorders them, reads the tried rule or loses
// a File, this goes red.
func TestUncollected(t *testing.T) {
	when := at(t, "2026-12-07T09:00:30Z")
	backlog := "conduct-backlog-swarm-dev-ab12cd"
	reports := []Report{
		{Conductor: "conduct-b", File: ".swarm/conduct-b.report.md", Time: when},
		{Conductor: "conduct-a", File: ".swarm/conduct-a.report.md", Time: when},
		{Conductor: backlog, File: ".swarm/conduct-backlog.report.md", Time: when},
		{Conductor: "conduct-c", File: ".swarm/conduct-c.report.md", Time: when},
		{Conductor: "conduct-d", File: ".swarm/conduct-d.report.md", Time: when},
	}
	rows := [][]string{
		{"2026-12-07T09:05:00Z", "close", "conduct-a", "w:lead", "ok"},
		{"2026-12-07T09:05:00Z", "close", "conduct-backlog", "w:lead", "ok"},
		{"2026-12-07T09:05:00Z", "close-when-idle", "conduct-c", "w:lead", "closed (pane p-1)"},
		{"2026-12-07T09:05:00Z", "close", "conduct-d", "w:lead", "die: close: busy"},
		{"2026-12-07T08:00:00Z", "close", "conduct-b", "w:lead", "ok"},
	}
	want := []Report{reports[0], reports[2], reports[4]}
	if got := Uncollected(reports, rows); !slices.Equal(got, want) {
		t.Errorf("Uncollected = %+v, want %+v", got, want)
	}
}

// With no report there is nothing to collect: Uncollected gives none, whatever the rows say.
func TestUncollectedNoReports(t *testing.T) {
	rows := [][]string{{"2026-12-07T09:05:00Z", "close", "conduct-a", "w:lead", "die: close: busy"}}
	if got := Uncollected(nil, rows); len(got) != 0 {
		t.Errorf("Uncollected(nil) = %+v, want none", got)
	}
}
