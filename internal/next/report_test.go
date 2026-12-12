package next

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/reportwindow"
)

// reportTestExpected is record.sh's rows: the inputs of each case and what the bash gave on them.
// record.sh's header says which fields each kind of row has.
const reportTestExpected = "testdata/report/expected.tsv"

// The row kinds and how many fields each has.
var reportTestFields = map[string]int{"report": 19, "seen": 9, "unlisted": 10, "lines": 6}

// reportTestNone is a file field's value when there is no file.
const reportTestNone = "-"

// The report's deadline record.sh sets: one far ahead, and, for a cut case, one long passed. The
// test's time sits between them.
const (
	reportTestAhead  = "9999999999.000"
	reportTestPassed = "1.000"
	reportTestEpoch  = 2000000000
)

// reportTestSeconds is the report's seconds record.sh sets, which the cut line names.
const reportTestSeconds = 30

// TestReport runs Report on each report row's inputs, with every dep a stand-in that answers from the
// row, and checks stdout, the order of the reads, what idle_lines and lead_bottleneck were given, and
// that it writes once. It then runs it again with a writer that fails, as bash ran next_report with
// stdout closed, and checks it still succeeds. If someone moves the queued lines (they print after
// any step: plan-epic-queued), starts conduct_ready after another step (gate, plan-epic-queued,
// noagent-no-conductor, noagent-outside-herdr) or reorders a line, a case goes red.
func TestReport(t *testing.T) {
	for _, r := range reportTestRows(t, "report") {
		t.Run(r[1], func(t *testing.T) {
			f := r[2:]
			want, wantCalls, wantIdle, wantBottleneck := f[12], f[13], f[14], f[15]
			var calls []string
			idleArg, bottleneckArg := "", ""
			deps := ReportDeps{
				HerdrEnv: f[0] == "1",
				Step: func() (ReportStep, error) {
					calls = append(calls, "step")
					return ReportStep{Lines: reportLines(f[1]), ReleaseHeld: f[2]}, nil
				},
				Queued:  reportTestDep(&calls, "queued", f[3]),
				Running: reportTestDep(&calls, "running", f[4]),
				ConductReady: func() ([]string, int) {
					calls = append(calls, "conduct")
					rc, err := strconv.Atoi(f[6])
					if err != nil {
						t.Fatal(err)
					}
					return reportLines(f[5]), rc
				},
				// bash had no such start, so its rows have no column for it: it starts none here, and
				// TestReportConductReview checks it.
				ConductReview: func() ([]string, int) { return nil, 0 },
				Unlisted:      reportTestDep(&calls, "unlisted", f[7]),
				Skipped: func() string {
					calls = append(calls, "skipped")
					return f[8]
				},
				Holds: reportTestDep(&calls, "holds", f[9]),
				Idle: func(step string) []string {
					calls = append(calls, "idle")
					idleArg = step
					return reportLines(f[10])
				},
				Bottleneck: func(step string, idle []string) []string {
					calls = append(calls, "bottleneck")
					bottleneckArg = step + "\t" + strings.Join(idle, "\n")
					return reportLines(f[11])
				},
				Store:    store.Files{},
				SeenFile: filepath.Join(t.TempDir(), "lead", "next-seen"),
			}
			var out reportTestWriter
			deps.Out = &out
			if err := Report(deps); err != nil {
				t.Fatalf("Report: %v", err)
			}
			if got := out.b.String(); got != want {
				t.Errorf("stdout:\n%s\nwant (bash):\n%s", got, want)
			}
			if out.writes != 1 {
				t.Errorf("Report wrote %d times, want once", out.writes)
			}
			if got := strings.Join(calls, " "); got != wantCalls {
				t.Errorf("reads in the order %q, want (bash) %q", got, wantCalls)
			}
			if idleArg != wantIdle || bottleneckArg != wantBottleneck {
				t.Errorf("idle given %q and bottleneck %q, want (bash) %q and %q", idleArg, bottleneckArg, wantIdle, wantBottleneck)
			}
			if f[16] != "0" {
				t.Fatalf("bash exited %s with stdout closed; the Go always exits 0 there", f[16])
			}
			deps.Out = &reportTestWriter{err: errors.New("broken pipe")}
			if err := Report(deps); err != nil {
				t.Errorf("Report with a write that fails: %v, want nil (bash exited 0)", err)
			}
		})
	}
}

// TestReportConductReview checks which start runs after which step: ConductReady after a wait step,
// ConductReview after any other step inside herdr, and neither outside herdr. ConductReview's lines
// and its warning go after the step's why, as ConductReady's do. If someone drops ConductReview (an
// epic whose PRs wait on a review agent then gets no conductor after a plan-epic, conduct or collect
// step), runs it outside herdr or beside ConductReady, or moves its lines, a case goes red.
func TestReportConductReview(t *testing.T) {
	why := "the active epic g has no stories yet"
	started := "started: conduct-e (swarm.sh conduct e)"
	for _, c := range []struct {
		name, step string
		herdr      bool
		code       int
		want, runs string
	}{
		{name: "plan-epic", step: "plan-epic g", herdr: true, want: "plan-epic g\n" + why + "\n" + started + "\nqueued: q\n", runs: "review"},
		{name: "start-fails", step: "plan-epic g", herdr: true, code: 1,
			want: "plan-epic g\n" + why + "\n" + started + "\nwarning: starting conductors for ready work failed (exit 1)\nqueued: q\n", runs: "review"},
		{name: "wait", step: "wait conduct-a", herdr: true, want: "wait conduct-a\n" + why + "\nready\nqueued: q\n", runs: "ready"},
		{name: "outside-herdr", step: "plan-epic g", want: "plan-epic g\n" + why + "\nqueued: q\n"},
	} {
		var runs []string
		var out reportTestWriter
		lines := func() []string { return nil }
		err := Report(ReportDeps{
			HerdrEnv: c.herdr,
			Step:     func() (ReportStep, error) { return ReportStep{Lines: []string{c.step, why}}, nil },
			Queued:   func() []string { return []string{"queued: q"} },
			Running:  lines,
			ConductReady: func() ([]string, int) {
				runs = append(runs, "ready")
				return []string{"ready"}, 0
			},
			ConductReview: func() ([]string, int) {
				runs = append(runs, "review")
				return []string{started}, c.code
			},
			Holds: lines, Unlisted: lines,
			Skipped:    func() string { return "" },
			Idle:       func(string) []string { return nil },
			Bottleneck: func(string, []string) []string { return nil },
			Store:      store.Files{}, SeenFile: filepath.Join(t.TempDir(), "next-seen"),
			Out: &out,
		})
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if got := out.b.String(); got != c.want || strings.Join(runs, " ") != c.runs {
			t.Errorf("%s: stdout %q after the starts %q, want %q after %q", c.name, got, runs, c.want, c.runs)
		}
	}
}

// TestReportStepFails checks that a step that fails stops the report before it reads or prints
// anything more: if someone prints the lines after it anyway, this goes red.
func TestReportStepFails(t *testing.T) {
	var out reportTestWriter
	read := false
	other := func() []string { read = true; return nil }
	err := Report(ReportDeps{
		Step:   func() (ReportStep, error) { return ReportStep{}, errors.New("no board") },
		Queued: other, Running: other, Holds: other, Unlisted: other,
		ConductReady:  func() ([]string, int) { read = true; return nil, 0 },
		ConductReview: func() ([]string, int) { read = true; return nil, 0 },
		Skipped:       func() string { read = true; return "" },
		Idle:          func(string) []string { return other() },
		Bottleneck:    func(string, []string) []string { return other() },
		Out:           &out,
	})
	if err == nil || out.writes != 0 || read {
		t.Errorf("Report on a failed step: err %v, %d writes, other reads %v; want the error, no write, no read", err, out.writes, read)
	}
	if _, err := Lines(LinesDeps{Step: func() (ReportStep, error) { return ReportStep{}, errors.New("no board") }}); err == nil {
		t.Error("Lines on a failed step: no error")
	}
}

// TestSeen runs Seen on each seen row's inputs and checks the file next-seen after it, and that the
// lead folder holds no temp file. If someone keeps a line the agent read dropped (read-drops-gone),
// writes outside herdr (outside-herdr, outside-herdr-read) or leaves the temp file, a case goes red.
func TestSeen(t *testing.T) {
	for _, r := range reportTestRows(t, "seen") {
		t.Run(r[1], func(t *testing.T) {
			f := r[2:]
			dir := filepath.Join(t.TempDir(), "lead")
			file := filepath.Join(dir, "next-seen")
			if f[4] != reportTestNone {
				if err := os.MkdirAll(dir, 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(file, []byte(f[4]), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			Seen(store.Files{}, file, f[0] == "1", ReportStep{NoAgent: f[1], NoAgentChecked: f[2] == "1", NoAgentNow: reportLines(f[3])})
			got := reportTestNone
			if data, err := os.ReadFile(file); err == nil {
				got = string(data)
			}
			if got != f[5] {
				t.Errorf("next-seen holds %q, want (bash) %q", got, f[5])
			}
			if files := reportTestFiles(t, dir); files != f[6] {
				t.Errorf("the lead folder holds %q, want (bash) %q", files, f[6])
			}
		})
	}
}

// TestUnlisted runs Unlisted on each unlisted row's inputs, gh a stand-in that gives the row's
// answer, and checks its lines and the gh read it made. A cut case runs twice: once with the
// deadline passed, so the read never starts, and once with a gh run the deadline cuts short. If
// someone lets a URL with a space pass (url-with-space), drops the head check, or matches a listed
// URL by prefix (no-board, listed-and-unlisted's pull/1 beside pull/10), a case goes red.
func TestUnlisted(t *testing.T) {
	for _, r := range reportTestRows(t, "unlisted") {
		t.Run(r[1], func(t *testing.T) {
			f := r[2:]
			rc, err := strconv.Atoi(f[3])
			if err != nil {
				t.Fatal(err)
			}
			host := &reportTestHost{res: iface.GhResult{Stdout: []byte(f[2]), Exit: rc}}
			end := reportTestAhead
			if f[4] == "1" {
				end = reportTestPassed
			}
			d := UnlistedDeps{
				Origin: f[0],
				Host:   host,
				Window: reportwindow.Window{Seconds: reportTestSeconds, End: end},
				Now:    func() time.Time { return time.Unix(reportTestEpoch, 0) },
				Prs:    func() []string { return reportLines(f[5]) },
			}
			if f[1] != reportTestNone {
				d.Kept = func([]string) ([]byte, bool) { return []byte(f[1]), true }
			}
			reportTestUnlisted(t, d, f[6], f[7])
			if f[4] == "1" && f[1] == reportTestNone {
				d.Window.End = reportTestAhead
				host.res = iface.GhResult{Exit: -1, CutShort: true}
				reportTestUnlisted(t, d, f[6], strings.Join(UnlistedArgs(f[0]), "\t"))
			}
		})
	}
}

// reportTestUnlisted checks Unlisted(d)'s lines against want and the gh read it made against args
// ("" for none).
func reportTestUnlisted(t *testing.T, d UnlistedDeps, want, args string) {
	t.Helper()
	host := d.Host.(*reportTestHost)
	host.args = nil
	lines := Unlisted(d)
	got := ""
	if len(lines) > 0 {
		got = strings.Join(lines, "\n") + "\n"
	}
	if got != want {
		t.Errorf("Unlisted:\n%s\nwant (bash):\n%s", got, want)
	}
	if strings.Join(host.args, "\t") != args {
		t.Errorf("gh read %q, want (bash) %q", host.args, args)
	}
}

// TestLines runs Lines on each lines row's inputs and checks its lines. If someone drops the
// release-held: line or puts the holds before it, a case goes red.
func TestLines(t *testing.T) {
	for _, r := range reportTestRows(t, "lines") {
		t.Run(r[1], func(t *testing.T) {
			f := r[2:]
			lines, err := Lines(LinesDeps{
				Step:  func() (ReportStep, error) { return ReportStep{Lines: reportLines(f[0]), ReleaseHeld: f[1]}, nil },
				Holds: func() []string { return reportLines(f[2]) },
			})
			if err != nil {
				t.Fatal(err)
			}
			if got := strings.Join(lines, "\n") + "\n"; got != f[3] {
				t.Errorf("Lines:\n%s\nwant (bash):\n%s", got, f[3])
			}
		})
	}
}

// reportTestDep is a dep that adds name to calls and gives text's lines.
func reportTestDep(calls *[]string, name, text string) func() []string {
	return func() []string {
		*calls = append(*calls, name)
		return reportLines(text)
	}
}

// reportTestRows is expected.tsv's rows of kind, each field unquoted. It fails the test when the file
// has no row of kind, or a row of it has the wrong number of fields.
func reportTestRows(t *testing.T, kind string) [][]string {
	t.Helper()
	data, err := os.ReadFile(reportTestExpected)
	if err != nil {
		t.Fatal(err)
	}
	var rows [][]string
	for _, l := range strings.Split(strings.TrimSuffix(string(data), "\n"), "\n") {
		f := strings.Split(l, "\t")
		if f[0] != kind {
			continue
		}
		if len(f) != reportTestFields[kind] {
			t.Fatalf("expected.tsv: %q has %d fields, want %d", l, len(f), reportTestFields[kind])
		}
		for i, s := range f {
			if f[i], err = strconv.Unquote(`"` + s + `"`); err != nil {
				t.Fatalf("expected.tsv: %q: %v", s, err)
			}
		}
		rows = append(rows, f)
	}
	if len(rows) == 0 {
		t.Fatalf("expected.tsv has no %s row", kind)
	}
	return rows
}

// reportTestFiles is the names in dir, sorted and space-joined, as record.sh's ls -A lists them; ""
// when there is no dir.
func reportTestFiles(t *testing.T, dir string) string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return ""
	}
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	sort.Strings(names)
	return strings.Join(names, " ")
}

// reportTestWriter counts its writes and keeps what they wrote, or fails each with err.
type reportTestWriter struct {
	b      strings.Builder
	writes int
	err    error
}

func (w *reportTestWriter) Write(p []byte) (int, error) {
	w.writes++
	if w.err != nil {
		return 0, w.err
	}
	return w.b.Write(p)
}

// reportTestHost is a gh that gives res and keeps the arguments it was run with.
type reportTestHost struct {
	res  iface.GhResult
	args []string
}

func (h *reportTestHost) Run(_ context.Context, args ...string) iface.GhResult {
	h.args = args
	return h.res
}
