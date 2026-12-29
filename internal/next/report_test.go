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
// The bash's answers were recorded before the port by record.sh, since deleted. Its text and header are at
// git show v0.49.1:internal/next/testdata/report/record.sh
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
			// bash gave lead_bottleneck the step's first line; the Go gives it all the step's lines, so
			// it sees a wait's also: lines (bottleneck-lead-steps). The idle lines are as bash gave them.
			_, bashIdle, _ := strings.Cut(wantBottleneck, "\t")
			wantBottleneck = reportText(reportLines(f[1])) + "\t" + bashIdle
			var calls []string
			idleArg, bottleneckArg := "", ""
			deps := ReportDeps{
				HerdrEnv: f[0] == "1",
				Step: func() (ReportStep, error) {
					calls = append(calls, "step")
					return ReportStep{Lines: reportLines(f[1]), ReleaseHeld: f[2]}, nil
				},
				// bash's next printed no prompt: lines, so its rows have no column for them:
				// TestReportPrompts checks where they go.
				Prompts: func() []string { return nil },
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
			Prompts:  lines,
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
		Step:    func() (ReportStep, error) { return ReportStep{}, errors.New("no board") },
		Prompts: other, Queued: other, Running: other, Holds: other, Unlisted: other,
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

// The agent, pane and times TestPromptLines' cases share: the stop was first found at
// promptTestSince and its newest own work is promptTestWork; question_minutes is promptTestMinutes.
const (
	promptTestAgent   = "tq"
	promptTestPane    = "w:p1"
	promptTestSince   = 1000000000
	promptTestWork    = "999999990"
	promptTestMinutes = 60
	promptTestLine    = "prompt: tq (prompt), exit: the user answers it in pane w:p1"
)

// promptTestStuck is a stuck record line for tq in w:p1, of kind with the given key, and the
// first-found time for a prompt.
func promptTestStuck(key, kind string) string {
	l := promptTestAgent + "\t" + promptTestPane + "\t" + key + "\t" + kind + "\t" + strconv.Itoa(promptTestSince)
	if kind == reportPromptAsk {
		l += "\t" + strconv.Itoa(promptTestSince)
	}
	return l + "\n"
}

// TestPromptLines checks the prompt: lines next prints from wait --lead's queue. An agent blocked on
// a question gives its one line, as the queue has it; once it has waited question_minutes the line
// names the wait in whole periods; once it has moved on (did work since, works now, its pane is gone,
// the record found it clear) it gives none. A manual line outlasts more turns, and a session log with
// no work found now is no sign of work since, and after a record with none, only work after its read
// is: work after the prompt was first found, whatever the record's read time. If someone prints a line the agent moved on from, drops
// one still waiting, or words the wait otherwise than prompt_lines, a case goes red.
func TestPromptLines(t *testing.T) {
	blocked := []string{promptTestAgent + "\t" + promptTestPane + "\tblocked:" + promptTestWork}
	other := "stuck: s https://github.com/o/r/pull/1 (no checks), exit: x\n"
	for _, c := range []struct {
		name, seen, stuck string
		rows              []string
		checked           bool
		after             int64 // seconds past the first-found time
		want              []string
	}{
		{name: "blocked", seen: other + promptTestLine + "\n", stuck: promptTestStuck("blocked:"+promptTestWork, "prompt"),
			rows: blocked, checked: true, after: 60, want: []string{promptTestLine}},
		{name: "idle-same-work", seen: promptTestLine + "\n", stuck: promptTestStuck("blocked:"+promptTestWork, "prompt"),
			rows: []string{promptTestAgent + "\t" + promptTestPane + "\tidle:" + promptTestWork}, checked: true, want: []string{promptTestLine}},
		{name: "waited-one-period", seen: promptTestLine + "\n", stuck: promptTestStuck("blocked:"+promptTestWork, "prompt"),
			rows: blocked, checked: true, after: 60*promptTestMinutes + 5,
			want: []string{"prompt: tq (prompt) waiting 60 min, exit: the user answers it in pane w:p1"}},
		{name: "waited-two-periods", seen: "prompt: tq (prompt) waiting 60 min, exit: the user answers it in pane w:p1\n",
			stuck: promptTestStuck("blocked:"+promptTestWork, "prompt"), rows: blocked, checked: true, after: 2*60*promptTestMinutes + 59*60,
			want: []string{"prompt: tq (prompt) waiting 120 min, exit: the user answers it in pane w:p1"}},
		{name: "just-short", seen: promptTestLine + "\n", stuck: promptTestStuck("blocked:"+promptTestWork, "prompt"),
			rows: blocked, checked: true, after: 60*promptTestMinutes - 1, want: []string{promptTestLine}},
		{name: "worked-since", seen: promptTestLine + "\n", stuck: promptTestStuck("blocked:"+promptTestWork, "prompt"),
			rows: []string{promptTestAgent + "\t" + promptTestPane + "\tidle:999999999"}, checked: true},
		{name: "working", seen: promptTestLine + "\n", stuck: promptTestStuck("blocked:"+promptTestWork, "prompt"), checked: true},
		{name: "new-pane", seen: promptTestLine + "\n", stuck: promptTestStuck("blocked:"+promptTestWork, "prompt"),
			rows: []string{promptTestAgent + "\tw:p9\tblocked:" + promptTestWork}, checked: true},
		{name: "found-clear", seen: promptTestLine + "\n", stuck: promptTestStuck("blocked:"+promptTestWork, "-"),
			rows: blocked, checked: true},
		{name: "no-record", seen: promptTestLine + "\n", rows: blocked, checked: true},
		{name: "manual-carry", seen: "prompt: tq (manual), exit: the user turns manual mode off in pane w:p1\n",
			stuck: promptTestStuck("blocked:"+promptTestWork, "manual"), rows: []string{promptTestAgent + "\t" + promptTestPane + "\tcarry"},
			checked: true, want: []string{"prompt: tq (manual), exit: the user turns manual mode off in pane w:p1"}},
		{name: "manual-after-turns", seen: "prompt: tq (manual), exit: the user turns manual mode off in pane w:p1\n",
			stuck: promptTestStuck("blocked:"+promptTestWork, "manual"), rows: []string{promptTestAgent + "\t" + promptTestPane + "\tidle:999999999"},
			checked: true, want: []string{"prompt: tq (manual), exit: the user turns manual mode off in pane w:p1"}},
		{name: "work-unknown", seen: promptTestLine + "\n", stuck: promptTestStuck("blocked:"+promptTestWork, "prompt"),
			rows: []string{promptTestAgent + "\t" + promptTestPane + "\tblocked:-"}, checked: true, want: []string{promptTestLine}},
		{name: "work-found-older", seen: promptTestLine + "\n", stuck: promptTestStuck("blocked:-", "prompt"),
			rows: blocked, checked: true, want: []string{promptTestLine}},
		{name: "work-found-newer", seen: promptTestLine + "\n", stuck: promptTestStuck("blocked:-", "prompt"),
			rows: []string{promptTestAgent + "\t" + promptTestPane + "\tidle:1000000001"}, checked: true},
		{name: "work-after-found-before-read", seen: promptTestLine + "\n",
			stuck: "tq\tw:p1\tblocked:-\tprompt\t1000000020\t1000000000\n",
			rows:  []string{promptTestAgent + "\t" + promptTestPane + "\tidle:1000000010"}, checked: true},
		{name: "login-work-found", seen: "prompt: tq (login), exit: the user runs /login, then swarm.sh tell tq resume <file>\n",
			stuck: promptTestStuck("blocked:-", "login"), rows: blocked, checked: true},
		{name: "prompt-carry", seen: promptTestLine + "\n", stuck: promptTestStuck("blocked:"+promptTestWork, "prompt"),
			rows: []string{promptTestAgent + "\t" + promptTestPane + "\tcarry"}, checked: true},
		{name: "unchecked-keeps", seen: promptTestLine + "\n", stuck: promptTestStuck("blocked:"+promptTestWork, "prompt"),
			after: 60 * promptTestMinutes, want: []string{"prompt: tq (prompt) waiting 60 min, exit: the user answers it in pane w:p1"}},
		{name: "no-queue-line", seen: other, stuck: promptTestStuck("blocked:"+promptTestWork, "prompt"), rows: blocked, checked: true},
	} {
		got := PromptLines(PromptIn{Seen: []byte(c.seen), Stuck: []byte(c.stuck), Rows: c.rows, Checked: c.checked,
			Now: promptTestSince + c.after, QuestionMinutes: promptTestMinutes})
		if strings.Join(got, "\n") != strings.Join(c.want, "\n") {
			t.Errorf("%s: PromptLines gave %q, want %q", c.name, got, c.want)
		}
	}
}

// TestReportPrompts checks that next prints the prompt: lines after the step's why, before the
// conductor starts and queued lines, and the step's later lines after them. If someone drops them
// from the report or moves them below the step's other lines, this goes red.
func TestReportPrompts(t *testing.T) {
	var out reportTestWriter
	none := func() []string { return nil }
	err := Report(ReportDeps{
		Step: func() (ReportStep, error) {
			return ReportStep{Lines: []string{"wait conduct-a", "conduct-a is building", "more"}}, nil
		},
		Prompts:       func() []string { return []string{promptTestLine} },
		Queued:        func() []string { return []string{"queued: q"} },
		Running:       none,
		ConductReady:  func() ([]string, int) { return []string{"started: conduct-b"}, 0 },
		ConductReview: func() ([]string, int) { return nil, 0 },
		Holds:         none, Unlisted: none,
		Skipped:    func() string { return "" },
		Idle:       func(string) []string { return nil },
		Bottleneck: func(string, []string) []string { return nil },
		Store:      store.Files{}, SeenFile: filepath.Join(t.TempDir(), "next-seen"),
		Out: &out,
	})
	want := "wait conduct-a\nconduct-a is building\n" + promptTestLine + "\nstarted: conduct-b\nqueued: q\nmore\n"
	if err != nil || out.b.String() != want {
		t.Errorf("Report: %v, stdout %q, want %q", err, out.b.String(), want)
	}
}
