package main

import (
	"bytes"
	"errors"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/leadfile"
)

// leadCmdTestEq fails t, going on, when got is not want.
func leadCmdTestEq(t *testing.T, got, want any, what ...string) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s:\n got %#v\nwant %#v", strings.Join(what, " "), got, want)
	}
}

// leadCmdTestHas fails t, going on, when got does not hold want.
func leadCmdTestHas(t *testing.T, got, want string, what ...string) {
	t.Helper()
	if !strings.Contains(got, want) {
		t.Errorf("%s: %q does not hold %q", strings.Join(what, " "), got, want)
	}
}

// leadCmdTestOK stops t when err is not nil.
func leadCmdTestOK(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// leadCmdTestStart is the start the stub ps gives each pid it lists.
const leadCmdTestStart = "Sat Dec 13 10:00:00 2026"

// leadCmdTestStore is the real store over a temp project, with two faults a test can turn on: a
// claim row it appends to the lead file just before the second read, and an AppendLine that fails.
type leadCmdTestStore struct {
	iface.Store
	reads      int
	raceRow    string // appended to the lead file on its second read, when set
	appendFail bool
}

func (s *leadCmdTestStore) ReadFile(path string) ([]byte, error) {
	if strings.HasSuffix(path, "/leads.tsv") {
		s.reads++
		if s.reads == 2 && s.raceRow != "" {
			if err := s.Store.AppendLine(path, s.raceRow); err != nil {
				return nil, err
			}
		}
	}
	return s.Store.ReadFile(path)
}

func (s *leadCmdTestStore) AppendLine(path, line string) error {
	if s.appendFail && strings.HasSuffix(path, "/leads.tsv") {
		return errors.New("disk full")
	}
	return s.Store.AppendLine(path, line)
}

// leadCmdTestPs is a stub runner whose Processes gives out, or err, and counts its calls, and whose
// ProcessesWide gives wide, or wideErr.
type leadCmdTestPs struct {
	iface.AgentRunner
	out     string
	err     error
	calls   int
	wide    string
	wideErr error
}

func (r *leadCmdTestPs) ProcessesWide(string, time.Duration) (string, error) {
	return r.wide, r.wideErr
}

func (r *leadCmdTestPs) Processes(string, time.Duration) (string, error) {
	r.calls++
	return r.out, r.err
}

// leadCmdTestFx is one project with a board, its store, its ps and a clock that moves a minute a read.
type leadCmdTestFx struct {
	project string
	store   *leadCmdTestStore
	ps      *leadCmdTestPs
	now     time.Time
}

func newLeadCmdTestFx(t *testing.T) *leadCmdTestFx {
	t.Helper()
	t.Setenv("SWARM_FORBID_PROJECT", "")
	t.Setenv("HERDR_PANE_ID", "")
	project := t.TempDir()
	leadCmdTestOK(t, os.MkdirAll(project+"/board/stories", 0o755))
	leadCmdTestOK(t, os.WriteFile(project+"/board/stories/README.md", nil, 0o644))
	return &leadCmdTestFx{
		project: project, store: &leadCmdTestStore{Store: store.Files{}},
		ps:  &leadCmdTestPs{out: "  101 " + leadCmdTestStart + "\n  202 " + leadCmdTestStart + "\n 4242 " + leadCmdTestStart + "\n"},
		now: time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC),
	}
}

// leadCmdTestResult is what one run gave.
type leadCmdTestResult struct {
	code           int
	stdout, stderr string
}

// run runs the entry with env as the whole environment and args as its arguments.
func (fx *leadCmdTestFx) run(env map[string]string, args ...string) leadCmdTestResult {
	var stdout, stderr bytes.Buffer
	c := &call{args: args, stdout: &stdout, stderr: &stderr, store: fx.store,
		frame: frame{project: fx.project, board: fx.project + "/board", home: fx.project + "/no-plugin"}}
	d := leadCmdDeps{store: fx.store, agents: fx.ps, getenv: func(k string) string { return env[k] },
		now:  func() time.Time { fx.now = fx.now.Add(time.Minute); return fx.now },
		list: func(project string) { waitsProjectsAdd(os.LookupEnv, store.Files{}, &stderr, project) }}
	code := leadCmd(c, d)
	return leadCmdTestResult{code: code, stdout: stdout.String(), stderr: stderr.String()}
}

// session is the environment of a session with id and pid, "" leaving that variable unset.
func leadCmdTestEnv(id, pid string) map[string]string {
	env := map[string]string{}
	if id != "" {
		env[leadfile.EnvSession] = id
	}
	if pid != "" {
		env[leadfile.EnvPid] = pid
	}
	return env
}

// file is the lead file's text, "" when there is none.
func (fx *leadCmdTestFx) file(t *testing.T) string {
	t.Helper()
	return leadCmdTestRead(t, leadfile.Path(fx.project))
}

// events is events.tsv's lines as command, target and outcome, one a line.
func (fx *leadCmdTestFx) events(t *testing.T) []string {
	t.Helper()
	var got []string
	for _, line := range strings.Split(strings.TrimSpace(leadCmdTestRead(t, fx.project+"/.swarm/events.tsv")), "\n") {
		if f := strings.Split(line, "\t"); len(f) >= 5 {
			got = append(got, f[1]+" "+f[2]+" "+f[4])
		}
	}
	return got
}

func leadCmdTestRead(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return ""
	}
	leadCmdTestOK(t, err)
	return string(data)
}

// leadCmdTestRow is the line a row with these fields is written as.
func leadCmdTestRow(id string, pid int, start string, at time.Time) string {
	return leadfile.Row{Kind: leadfile.KindClaim, Session: id, Pid: pid, Start: start, At: at}.Line()
}

func TestLeadCmdTakeOver(t *testing.T) {
	fx := newLeadCmdTestFx(t)

	got := fx.run(leadCmdTestEnv("sess-a", "101"))
	leadCmdTestEq(t, got, leadCmdTestResult{stdout: "lead: this session took the lead\n"})
	aAt := fx.now.Add(-time.Minute) // the row's time: the clock moved again for the events line
	leadCmdTestEq(t, fx.file(t), leadCmdTestRow("sess-a", 101, leadCmdTestStart, aAt)+"\n")
	leadCmdTestEq(t, fx.events(t), []string{"lead sess-a took"})

	got = fx.run(leadCmdTestEnv("sess-b", "202"))
	leadCmdTestEq(t, got, leadCmdTestResult{stdout: "lead: this session took the lead from session sess-a (pid 101)\n"})
	bAt := fx.now.Add(-time.Minute)
	leadCmdTestEq(t, fx.file(t), leadCmdTestRow("sess-a", 101, leadCmdTestStart, aAt)+"\n"+
		leadCmdTestRow("sess-b", 202, leadCmdTestStart, bAt)+"\n")
	leadCmdTestEq(t, fx.events(t), []string{"lead sess-a took", "lead sess-b took-over sess-a"})

	before, calls := fx.file(t), fx.ps.calls
	got = fx.run(leadCmdTestEnv("sess-a", "101"))
	leadCmdTestEq(t, got, leadCmdTestResult{stdout: leadfile.SupersededLine(bAt) + "\n"}, "sess-a's rerun is superseded at sess-b's time")
	leadCmdTestEq(t, fx.file(t), before, "sess-a's rerun leaves the lead file byte for byte")
	leadCmdTestEq(t, len(fx.events(t)), 2, "sess-a's rerun logs nothing")
	leadCmdTestEq(t, fx.ps.calls, calls, "sess-a's rerun runs no ps")

	got = fx.run(leadCmdTestEnv("sess-b", "202"))
	leadCmdTestEq(t, got, leadCmdTestResult{stdout: "lead: this session is the lead already\n"})
	leadCmdTestEq(t, fx.file(t), before, "sess-b's rerun writes nothing")
	leadCmdTestEq(t, len(fx.events(t)), 2, "sess-b's rerun logs nothing")
	leadCmdTestEq(t, fx.ps.calls, calls, "sess-b's rerun runs no ps")
}

func TestLeadCmdRace(t *testing.T) {
	fx := newLeadCmdTestFx(t)
	leadCmdTestEq(t, fx.run(leadCmdTestEnv("sess-a", "101")).code, 0)
	fx.store.reads = 0
	xAt := time.Date(2026, 12, 15, 11, 0, 0, 0, time.UTC)
	fx.store.raceRow = leadCmdTestRow("sess-x", 0, leadfile.NoStart, xAt)

	got := fx.run(leadCmdTestEnv("sess-b", "202"))
	leadCmdTestEq(t, got, leadCmdTestResult{stdout: leadfile.SupersededLine(xAt) + "\n"},
		"a claim that lands after sess-b's own supersedes it")
	leadCmdTestEq(t, fx.events(t), []string{"lead sess-a took"}, "the superseded claim logs nothing")
}

func TestLeadCmdStart(t *testing.T) {
	fx := newLeadCmdTestFx(t)
	fx.ps.out = "   42 " + leadCmdTestStart + "\n"
	leadCmdTestEq(t, fx.run(leadCmdTestEnv("sess-a", "4")).code, 0)
	leadCmdTestHas(t, fx.file(t), "\tsess-a\t4\t-\t", "ps's row for pid 42 is not pid 4's")

	fx = newLeadCmdTestFx(t)
	fx.ps.err = errors.New("ps: cut short")
	leadCmdTestEq(t, fx.run(leadCmdTestEnv("sess-a", "101")).code, 0)
	leadCmdTestHas(t, fx.file(t), "\tsess-a\t101\t-\t", "a failed ps read records -")

	fx = newLeadCmdTestFx(t)
	leadCmdTestEq(t, fx.run(leadCmdTestEnv("sess-a", "")).code, 0)
	leadCmdTestHas(t, fx.file(t), "\tsess-a\t0\t-\t", "no CLAUDE_PID records 0")
	leadCmdTestEq(t, fx.ps.calls, 0, "no CLAUDE_PID runs no ps")
	got := fx.run(leadCmdTestEnv("sess-b", "202"))
	leadCmdTestEq(t, got.stdout, "lead: this session took the lead from session sess-a (pid not recorded)\n")
}

func TestLeadCmdRefusals(t *testing.T) {
	for name, tc := range map[string]struct {
		env  map[string]string
		args []string
		noBoard,
		badRow bool
		code   int
		stdout string
		stderr string
	}{
		"an agent":             {env: map[string]string{"SWARM_AGENT": "builder", leadfile.EnvSession: "sess-a"}, code: leadCmdAgentExit, stderr: "agent's session"},
		"a gh caller":          {env: map[string]string{"SWARM_GH_CALLER": "x", leadfile.EnvSession: "sess-a"}, code: leadCmdAgentExit, stderr: "agent's session"},
		"an argument":          {env: leadCmdTestEnv("sess-a", "101"), args: []string{"--take"}, code: exitUsage, stderr: leadCmdUsage},
		"--take-back and more": {env: leadCmdTestEnv("sess-a", "101"), args: []string{leadCmdFlagTakeBack, "x"}, code: exitUsage, stderr: leadCmdUsage},
		"no board":             {env: leadCmdTestEnv("sess-a", "101"), noBoard: true, stdout: "lead: no board yet, so no lead is recorded\n"},
		"no session id":        {env: leadCmdTestEnv("", "101"), stdout: "lead: no session id (CLAUDE_CODE_SESSION_ID is not set), so no lead is recorded\n"},
		"a bad session id":     {env: leadCmdTestEnv("sess a", "101"), stdout: "lead: no session id (CLAUDE_CODE_SESSION_ID is not a session id), so no lead is recorded\n"},
		"a bad lead file row":  {env: leadCmdTestEnv("sess-a", "101"), badRow: true, stdout: leadCmdLineBadFile + "\n", stderr: "leads.tsv: line 1: "},
	} {
		t.Run(name, func(t *testing.T) {
			fx := newLeadCmdTestFx(t)
			if tc.noBoard {
				leadCmdTestOK(t, os.RemoveAll(fx.project+"/board/stories"))
			}
			if tc.badRow {
				leadCmdTestOK(t, os.MkdirAll(fx.project+"/.swarm/lead", 0o755))
				leadCmdTestOK(t, os.WriteFile(leadfile.Path(fx.project), []byte("claim\tsess-z\n"), 0o644))
			}
			before := fx.file(t)
			got := fx.run(tc.env, tc.args...)
			leadCmdTestEq(t, got.code, tc.code)
			leadCmdTestEq(t, got.stdout, tc.stdout)
			if tc.stderr == "" {
				leadCmdTestEq(t, got.stderr, "", "stderr")
			} else {
				leadCmdTestHas(t, got.stderr, tc.stderr)
				leadCmdTestEq(t, strings.Count(got.stderr, "\n"), 1, "one line on stderr")
			}
			leadCmdTestEq(t, fx.file(t), before, "the lead file is as it was")
			leadCmdTestEq(t, len(fx.events(t)), 0, "nothing is logged")
			leadCmdTestEq(t, fx.ps.calls, 0, "no ps runs")
		})
	}
}

// A board made by hand has stories/ or epics/ and no stories/README.md: the lead is recorded on it all the same.
func TestLeadCmdBoardWithoutReadme(t *testing.T) {
	for name, drop := range map[string]string{"stories only": "/board/epics", "epics only": "/board/stories"} {
		t.Run(name, func(t *testing.T) {
			fx := newLeadCmdTestFx(t)
			leadCmdTestOK(t, os.Remove(fx.project+"/board/stories/README.md"))
			leadCmdTestOK(t, os.MkdirAll(fx.project+"/board/epics", 0o755))
			leadCmdTestOK(t, os.RemoveAll(fx.project+drop))
			leadCmdTestEq(t, fx.run(leadCmdTestEnv("sess-a", "101")).stdout, "lead: this session took the lead\n")
			got := fx.run(leadCmdTestEnv("sess-b", "202"))
			leadCmdTestHas(t, got.stdout, "lead: this session took the lead from session sess-a")
			leadCmdTestHas(t, fx.run(leadCmdTestEnv("sess-a", "101")).stdout, "superseded:")
		})
	}
}

func TestLeadCmdAppendFails(t *testing.T) {
	fx := newLeadCmdTestFx(t)
	fx.store.appendFail = true
	got := fx.run(leadCmdTestEnv("sess-a", "101"))
	leadCmdTestEq(t, got.code, 0)
	leadCmdTestEq(t, got.stdout, "lead: the lead file could not be written, so no lead is recorded\n")
	leadCmdTestHas(t, got.stderr, "disk full")
	leadCmdTestEq(t, strings.Count(got.stderr, "\n"), 1, "one warning")
	leadCmdTestEq(t, fx.file(t), "", "the lead file")
	leadCmdTestEq(t, len(fx.events(t)), 0, "events")
}

func TestLeadCmdPair(t *testing.T) {
	// (a) a /loop tick after /clear: a new id, the lead's pid and start.
	fx := newLeadCmdTestFx(t)
	leadCmdTestEq(t, fx.run(leadCmdTestEnv("sess-a", "4242")).code, 0)
	got := fx.run(leadCmdTestEnv("sess-a2", "4242"))
	leadCmdTestEq(t, got.stdout, "lead: this session is the lead already (its id changed from sess-a)\n")
	rows := strings.Split(strings.TrimSpace(fx.file(t)), "\n")
	if len(rows) != 2 {
		t.Fatalf("rows = %q, want 2", rows)
	}
	leadCmdTestEq(t, rows[1], leadCmdTestRow("sess-a2", 4242, leadCmdTestStart, fx.now.Add(-time.Minute)))
	leadCmdTestEq(t, fx.events(t), []string{"lead sess-a took", "lead sess-a2 rekeyed sess-a"})
	// A second /clear rekeys again, from the rekeyed row, and is not refused as sess-a's process.
	got = fx.run(leadCmdTestEnv("sess-a3", "4242"))
	leadCmdTestEq(t, got.stdout, "lead: this session is the lead already (its id changed from sess-a2)\n")

	// The old id, from the same process, is the lead already and writes nothing.
	before := fx.file(t)
	got = fx.run(leadCmdTestEnv("sess-a", "4242"))
	leadCmdTestEq(t, got.stdout, "lead: this session is the lead already\n", "an old id of the lead's process")
	leadCmdTestEq(t, fx.file(t), before, "an old id of the lead's process writes nothing")
	leadCmdTestEq(t, len(fx.events(t)), 3, "an old id of the lead's process logs nothing")

	// (b) claude --resume: the lead's id, another pid.
	fx = newLeadCmdTestFx(t)
	leadCmdTestEq(t, fx.run(leadCmdTestEnv("sess-a", "4242")).code, 0)
	before = fx.file(t)
	got = fx.run(leadCmdTestEnv("sess-a", "5151"))
	leadCmdTestEq(t, got.stdout, "lead: this session is the lead already\n")
	leadCmdTestEq(t, fx.file(t), before, "4242 still runs")

	// (c) neither half: another pid, or the lead's pid with another start.
	for name, ps := range map[string]string{
		"another pid":   " 4242 " + leadCmdTestStart + "\n 6161 " + leadCmdTestStart + "\n",
		"another start": " 4242 Sun Dec 14 10:00:00 2026\n",
	} {
		fx = newLeadCmdTestFx(t)
		leadCmdTestEq(t, fx.run(leadCmdTestEnv("sess-a", "4242")).code, 0, name)
		fx.ps.out = ps
		pid := "6161"
		if name == "another start" {
			pid = "4242"
		}
		got = fx.run(leadCmdTestEnv("sess-c", pid))
		leadCmdTestEq(t, got.stdout, "lead: this session took the lead from session sess-a (pid 4242)\n", name)
		leadCmdTestEq(t, len(strings.Split(strings.TrimSpace(fx.file(t)), "\n")), 2, name)
	}
}

// leadCmdTestState is what the lead file's rows make.
func (fx *leadCmdTestFx) state(t *testing.T) leadfile.State {
	t.Helper()
	rows, err := leadfile.File{Store: fx.store, Path: leadfile.Path(fx.project)}.Read()
	leadCmdTestOK(t, err)
	return leadfile.Replay(rows)
}

// leadCmdTestResumed is the start the stub ps gives pid 202 once the lead has resumed there.
const leadCmdTestResumed = "Sun Dec 14 11:00:00 2026"

// leadCmdTestResumedPs is ps with pid 101 gone and pid 202 the resumed lead.
const leadCmdTestResumedPs = "  202 " + leadCmdTestResumed + "\n"

// After claude --resume the lead's claim records its new process, says what it said before and logs nothing,
// and the next tick there reads no ps. If the append were dropped, or Replay skipped the row, the lead row
// would still name pid 101: red.
func TestLeadCmdResumed(t *testing.T) {
	for name, ps := range map[string]string{
		"its old process gone": leadCmdTestResumedPs,
		"its old pid reused":   "  101 " + leadCmdTestResumed + "\n" + leadCmdTestResumedPs,
	} {
		t.Run(name, func(t *testing.T) {
			fx := newLeadCmdTestFx(t)
			leadCmdTestEq(t, fx.run(leadCmdTestEnv("sess-a", "101")).code, 0)
			before, calls := fx.file(t), fx.ps.calls
			fx.ps.out = ps

			leadCmdTestEq(t, fx.run(leadCmdTestEnv("sess-a", "202")), leadCmdTestResult{stdout: leadCmdLineAlready + "\n"})
			leadCmdTestEq(t, fx.file(t), before+leadCmdTestRow("sess-a", 202, leadCmdTestResumed, fx.now)+"\n")
			lead := fx.state(t).LeadRow
			leadCmdTestEq(t, []any{lead.Pid, lead.Start}, []any{202, leadCmdTestResumed}, "the lead's process")
			leadCmdTestEq(t, fx.events(t), []string{"lead sess-a took"}, "the resume logs nothing")
			leadCmdTestEq(t, fx.ps.calls, calls+1, "the resume reads ps once")

			after := fx.file(t)
			leadCmdTestEq(t, fx.run(leadCmdTestEnv("sess-a", "202")), leadCmdTestResult{stdout: leadCmdLineAlready + "\n"}, "the next tick")
			leadCmdTestEq(t, fx.file(t), after, "the next tick adds no row")
			leadCmdTestEq(t, fx.ps.calls, calls+1, "the next tick reads no ps")
		})
	}
}

// The lead's claim at another pid adds no row while the recorded process may still run, or when ps cannot say
// what the new one is. Drop a check and its case goes red.
func TestLeadCmdResumedWritesNothing(t *testing.T) {
	both := "  101 " + leadCmdTestStart + "\n" + leadCmdTestResumedPs
	for name, tc := range map[string]struct {
		pid   string // the lead row's pid, "" for none
		start string // its start, as ps gives it to the first claim; "" for none
		ps    string
		err   error
	}{
		"the old process still runs":             {pid: "101", start: leadCmdTestStart, ps: both},
		"a ps that fails":                        {pid: "101", start: leadCmdTestStart, ps: leadCmdTestResumedPs, err: errors.New("cut short")},
		"no start for the new pid":               {pid: "101", start: leadCmdTestStart, ps: "  20 " + leadCmdTestResumed + "\n  2020 " + leadCmdTestResumed + "\n"},
		"the old pid runs, its start unrecorded": {pid: "101", ps: both},
		"no pid recorded":                        {ps: leadCmdTestResumedPs},
	} {
		t.Run(name, func(t *testing.T) {
			fx := newLeadCmdTestFx(t)
			fx.ps.out = ""
			if tc.start != "" {
				fx.ps.out = "  101 " + tc.start + "\n"
			}
			leadCmdTestEq(t, fx.run(leadCmdTestEnv("sess-a", tc.pid)).code, 0)
			before := fx.file(t)
			fx.ps.out, fx.ps.err = tc.ps, tc.err
			leadCmdTestEq(t, fx.run(leadCmdTestEnv("sess-a", "202")), leadCmdTestResult{stdout: leadCmdLineAlready + "\n"})
			leadCmdTestEq(t, fx.file(t), before, "the lead file")
		})
	}
}

// A resumed lead's row that cannot be written is one warning: the session leads all the same. If the error
// were dropped or refused the claim, this goes red.
func TestLeadCmdResumedAppendFails(t *testing.T) {
	fx := newLeadCmdTestFx(t)
	leadCmdTestEq(t, fx.run(leadCmdTestEnv("sess-a", "101")).code, 0)
	fx.ps.out, fx.store.appendFail = leadCmdTestResumedPs, true
	leadCmdTestEq(t, fx.run(leadCmdTestEnv("sess-a", "202")),
		leadCmdTestResult{stdout: leadCmdLineAlready + "\n", stderr: "lead: disk full\n"})
}

// A /clear after the resume gives the lead's new process a new id, which is still the lead. If the file kept
// the process before the resume, that claim would read as a take-over from another session: red.
func TestLeadCmdRekeyAfterResume(t *testing.T) {
	fx := newLeadCmdTestFx(t)
	leadCmdTestEq(t, fx.run(leadCmdTestEnv("sess-a", "101")).code, 0)
	fx.ps.out = leadCmdTestResumedPs
	leadCmdTestEq(t, fx.run(leadCmdTestEnv("sess-a", "202")).code, 0)
	leadCmdTestEq(t, fx.run(leadCmdTestEnv("sess-a2", "202")),
		leadCmdTestResult{stdout: "lead: this session is the lead already (its id changed from sess-a)\n"})
	leadCmdTestEq(t, fx.events(t), []string{"lead sess-a took", "lead sess-a2 rekeyed sess-a"})
}

// A superseded session's /loop tick after /clear has a new id but its process's pid and start: it is
// still superseded, so its claim takes nothing back.
func TestLeadCmdSupersededProcess(t *testing.T) {
	fx := newLeadCmdTestFx(t)
	leadCmdTestEq(t, fx.run(leadCmdTestEnv("sess-a", "101")).code, 0)
	leadCmdTestEq(t, fx.run(leadCmdTestEnv("sess-b", "202")).code, 0)
	bAt := fx.now.Add(-time.Minute)
	before := fx.file(t)
	got := fx.run(leadCmdTestEnv("sess-a2", "101"))
	leadCmdTestEq(t, got.stdout, leadfile.SupersededLine(bAt)+"\n")
	leadCmdTestEq(t, fx.file(t), before)
	leadCmdTestEq(t, len(fx.events(t)), 2)
}

// A process that rekeyed and then lost the lead is superseded at the take-over's time, not the rekey's.
func TestLeadCmdSupersededAfterRekey(t *testing.T) {
	fx := newLeadCmdTestFx(t)
	leadCmdTestEq(t, fx.run(leadCmdTestEnv("sess-a", "101")).code, 0)
	leadCmdTestEq(t, fx.run(leadCmdTestEnv("sess-a2", "101")).stdout, "lead: this session is the lead already (its id changed from sess-a)\n")
	leadCmdTestEq(t, fx.run(leadCmdTestEnv("sess-b", "202")).code, 0)
	bAt := fx.now.Add(-time.Minute)
	got := fx.run(leadCmdTestEnv("sess-a3", "101"))
	leadCmdTestEq(t, got.stdout, leadfile.SupersededLine(bAt)+"\n")
}

// sess-b took over from sess-a; sess-a's typed --take-back takes it back, and sess-b's later claims
// (its /loop ticks) are superseded at the take-back's time.
func TestLeadCmdTakeBack(t *testing.T) {
	fx := newLeadCmdTestFx(t)
	leadCmdTestEq(t, fx.run(leadCmdTestEnv("sess-a", "101")).code, 0)
	leadCmdTestEq(t, fx.run(leadCmdTestEnv("sess-b", "202")).code, 0)

	got := fx.run(leadCmdTestEnv("sess-a", "101"), leadCmdFlagTakeBack)
	leadCmdTestEq(t, got, leadCmdTestResult{stdout: "lead: this session took the lead back from session sess-b (pid 202)\n"})
	backAt := fx.now.Add(-time.Minute)
	rows := strings.Split(strings.TrimSpace(fx.file(t)), "\n")
	leadCmdTestEq(t, rows[len(rows)-1], leadfile.Row{Kind: leadfile.KindTakeBack, Session: "sess-a", Pid: 101,
		Start: leadCmdTestStart, At: backAt}.Line(), "the take-back row")
	leadCmdTestEq(t, fx.events(t), []string{"lead sess-a took", "lead sess-b took-over sess-a", "lead sess-a took-back sess-b"})

	before := fx.file(t)
	leadCmdTestEq(t, fx.run(leadCmdTestEnv("sess-a", "101")).stdout, leadCmdLineAlready+"\n", "sess-a's claim")
	leadCmdTestEq(t, fx.run(leadCmdTestEnv("sess-a", "101"), leadCmdFlagTakeBack).stdout, leadCmdLineAlready+"\n", "sess-a's second take-back")
	leadCmdTestEq(t, fx.run(leadCmdTestEnv("sess-b", "202")).stdout, leadfile.SupersededLine(backAt)+"\n", "sess-b's /loop tick")
	leadCmdTestEq(t, fx.file(t), before, "none of the three writes")
	leadCmdTestEq(t, len(fx.events(t)), 3, "none of the three logs")
}

func TestLeadCmdTakeBackEmpty(t *testing.T) {
	fx := newLeadCmdTestFx(t)
	got := fx.run(leadCmdTestEnv("sess-a", "101"), leadCmdFlagTakeBack)
	leadCmdTestEq(t, got, leadCmdTestResult{stdout: leadCmdLineTook + "\n"})
	leadCmdTestHas(t, fx.file(t), leadfile.KindTakeBack+"\tsess-a\t101\t", "the take-back row")
	leadCmdTestEq(t, fx.events(t), []string{"lead sess-a took"})
}

// A claim row that lands after the take-back's supersedes it, as one that lands after a claim does.
func TestLeadCmdTakeBackRace(t *testing.T) {
	fx := newLeadCmdTestFx(t)
	leadCmdTestEq(t, fx.run(leadCmdTestEnv("sess-a", "101")).code, 0)
	leadCmdTestEq(t, fx.run(leadCmdTestEnv("sess-b", "202")).code, 0)
	fx.store.reads = 0
	xAt := time.Date(2026, 12, 15, 11, 0, 0, 0, time.UTC)
	fx.store.raceRow = leadCmdTestRow("sess-x", 0, leadfile.NoStart, xAt)

	got := fx.run(leadCmdTestEnv("sess-a", "101"), leadCmdFlagTakeBack)
	leadCmdTestEq(t, got, leadCmdTestResult{stdout: leadfile.SupersededLine(xAt) + "\n"})
	leadCmdTestEq(t, len(fx.events(t)), 2, "the superseded take-back logs nothing")
}

func TestLeadCmdTakeBackRefusals(t *testing.T) {
	for name, tc := range map[string]struct {
		env     map[string]string
		badRow  bool
		noBoard bool
		append  bool // the append fails
		code    int
		stderr  string
	}{
		"an agent":            {env: map[string]string{"SWARM_AGENT": "builder", leadfile.EnvSession: "sess-a"}, code: leadCmdAgentExit, stderr: "agent's session"},
		"no board":            {env: leadCmdTestEnv("sess-a", "101"), noBoard: true, code: leadCmdTakeBackExit, stderr: "lead: no board yet, so the lead is not taken back"},
		"no session id":       {env: leadCmdTestEnv("", "101"), code: leadCmdTakeBackExit, stderr: "lead: no session id (CLAUDE_CODE_SESSION_ID is not set), so the lead is not taken back"},
		"a bad session id":    {env: leadCmdTestEnv("sess a", "101"), code: leadCmdTakeBackExit, stderr: "is not a session id), so the lead is not taken back"},
		"a bad lead file row": {env: leadCmdTestEnv("sess-a", "101"), badRow: true, code: leadCmdTakeBackExit, stderr: "leads.tsv: line 1: "},
		"a failed append":     {env: leadCmdTestEnv("sess-a", "101"), append: true, code: leadCmdTakeBackExit, stderr: "disk full, so the lead is not taken back"},
	} {
		t.Run(name, func(t *testing.T) {
			fx := newLeadCmdTestFx(t)
			if tc.noBoard {
				leadCmdTestOK(t, os.RemoveAll(fx.project+"/board/stories"))
			}
			if tc.badRow {
				leadCmdTestOK(t, os.MkdirAll(fx.project+"/.swarm/lead", 0o755))
				leadCmdTestOK(t, os.WriteFile(leadfile.Path(fx.project), []byte("claim\tsess-z\n"), 0o644))
			}
			fx.store.appendFail = tc.append
			before := fx.file(t)
			got := fx.run(tc.env, leadCmdFlagTakeBack)
			leadCmdTestEq(t, got.code, tc.code)
			leadCmdTestEq(t, got.stdout, "", "stdout")
			leadCmdTestHas(t, got.stderr, tc.stderr)
			leadCmdTestEq(t, strings.Count(got.stderr, "\n"), 1, "one line on stderr")
			leadCmdTestEq(t, fx.file(t), before, "the lead file is as it was")
			leadCmdTestEq(t, len(fx.events(t)), 0, "nothing is logged")
		})
	}
}

// leadCmdTestWide is the wide ps read with pid 202 a background session's process, as Claude Code 2.1.358
// runs one, and pid 101 a session in a terminal.
const leadCmdTestWide = "  100     1 /bin/zsh -f\n  101   100 claude --resume sess-a\n" +
	"  200     1 claude bg-pty-host --bg-pty-host /tmp/cc/1.pty.sock 200 50 -- /v/2.1.358 --bg-spare /tmp/cc/1.claim.sock\n" +
	"  202   200 claude bg-spare --bg-spare /tmp/cc/1.claim.sock\n"

// A background copy of the lead's session (a new id in a process of its own) takes nothing from the lead.
// If its claim took over, as the same claim from a terminal does, the user's session would be superseded.
func TestLeadCmdBackgroundTakesNoLead(t *testing.T) {
	fx := newLeadCmdTestFx(t)
	fx.ps.wide = leadCmdTestWide
	leadCmdTestEq(t, fx.run(leadCmdTestEnv("sess-a", "101")).code, 0)
	before := fx.file(t)

	got := fx.run(leadCmdTestEnv("sess-bg", "202"))
	leadCmdTestEq(t, got, leadCmdTestResult{stdout: "superseded: a background session takes no lead from session sess-a, " +
		"exit: end this session, or the user types swarm.sh lead --take-back in it if it should lead\n"})
	leadCmdTestEq(t, fx.file(t), before, "the lead file is as it was")
	leadCmdTestEq(t, fx.events(t), []string{"lead sess-a took"}, "the refused claim logs nothing")
	leadCmdTestEq(t, fx.run(leadCmdTestEnv("sess-a", "5151")).stdout, leadCmdLineAlready+"\n", "the resumed session still leads")

	fx.ps.wide = strings.ReplaceAll(strings.ReplaceAll(leadCmdTestWide, "claude bg-spare --bg-spare", "claude"), "claude bg-pty-host --bg-pty-host", "zsh")
	got = fx.run(leadCmdTestEnv("sess-bg", "202"))
	leadCmdTestEq(t, got, leadCmdTestResult{stdout: "lead: this session took the lead from session sess-a (pid 101)\n"}, "the same claim without the mark")
}

func TestLeadCmdBackgroundTakesAnEmptyBoard(t *testing.T) {
	fx := newLeadCmdTestFx(t)
	fx.ps.wide = leadCmdTestWide
	leadCmdTestEq(t, fx.run(leadCmdTestEnv("sess-bg", "202")), leadCmdTestResult{stdout: leadCmdLineTook + "\n"})
	leadCmdTestEq(t, fx.events(t), []string{"lead sess-bg took"})
}

// A lead that is itself in the background stays the lead: by its id in a new process, and by its process
// under the new id a /clear gives.
func TestLeadCmdBackgroundStaysLead(t *testing.T) {
	fx := newLeadCmdTestFx(t)
	fx.ps.wide = leadCmdTestWide
	leadCmdTestEq(t, fx.run(leadCmdTestEnv("sess-bg", "4242")).code, 0)
	leadCmdTestEq(t, fx.run(leadCmdTestEnv("sess-bg", "202")).stdout, leadCmdLineAlready+"\n", "by its id")

	fx = newLeadCmdTestFx(t)
	fx.ps.wide = leadCmdTestWide
	leadCmdTestEq(t, fx.run(leadCmdTestEnv("sess-bg", "202")).code, 0)
	leadCmdTestEq(t, fx.run(leadCmdTestEnv("sess-bg2", "202")).stdout,
		"lead: this session is the lead already (its id changed from sess-bg)\n", "by its process")
}

func TestLeadCmdBackgroundTakeBack(t *testing.T) {
	fx := newLeadCmdTestFx(t)
	fx.ps.wide = leadCmdTestWide
	leadCmdTestEq(t, fx.run(leadCmdTestEnv("sess-a", "101")).code, 0)
	got := fx.run(leadCmdTestEnv("sess-bg", "202"), leadCmdFlagTakeBack)
	leadCmdTestEq(t, got, leadCmdTestResult{stdout: "lead: this session took the lead back from session sess-a (pid 101)\n"})
	leadCmdTestEq(t, fx.events(t), []string{"lead sess-a took", "lead sess-bg took-back sess-a"})
}

// A ps read that fails cannot tell a background session: the claim goes on as before, with one warning.
func TestLeadCmdBackgroundPsFails(t *testing.T) {
	fx := newLeadCmdTestFx(t)
	leadCmdTestEq(t, fx.run(leadCmdTestEnv("sess-a", "101")).code, 0)
	fx.ps.wideErr = errors.New("cut short")
	got := fx.run(leadCmdTestEnv("sess-b", "202"))
	leadCmdTestEq(t, got, leadCmdTestResult{stdout: "lead: this session took the lead from session sess-a (pid 101)\n",
		stderr: "lead: cannot tell whether this session is in the background, so it claims: ps: cut short\n"})
}

// leadCmdTestProjects points the list of this machine's projects at $HOME/.swarm/projects under a new home,
// and gives its path.
func leadCmdTestProjects(t *testing.T) string {
	t.Helper()
	t.Setenv(waitsProjectsEnv, "") // so the test's end puts it back
	leadCmdTestOK(t, os.Unsetenv(waitsProjectsEnv))
	home := t.TempDir()
	t.Setenv("HOME", home)
	return home + "/.swarm/projects"
}

// Each way a run ends as the lead lists the project once, says so once, and a second run adds nothing. Drop
// the add on a path and its case goes red, as a run that lists the project twice does.
func TestLeadCmdListsTheProject(t *testing.T) {
	a, b := leadCmdTestEnv("sess-a", "101"), leadCmdTestEnv("sess-b", "202")
	type run struct {
		env  map[string]string
		args []string
	}
	for name, tc := range map[string]struct {
		before []run // run with the list off
		last   run
		want   string
	}{
		"took":      {nil, run{env: a}, leadCmdLineTook},
		"took over": {[]run{{env: a}}, run{env: b}, "lead: this session took the lead from session sess-a (pid 101)"},
		"rekeyed": {[]run{{env: a}}, run{env: leadCmdTestEnv("sess-a2", "101")},
			"lead: this session is the lead already (its id changed from sess-a)"},
		"took back": {[]run{{env: a}, {env: b}}, run{a, []string{leadCmdFlagTakeBack}},
			"lead: this session took the lead back from session sess-b (pid 202)"},
		"leads already, by its id": {[]run{{env: a}}, run{env: a}, leadCmdLineAlready},
		"leads already, by its process": {[]run{{env: a}, {env: leadCmdTestEnv("sess-a2", "101")}},
			run{env: a}, leadCmdLineAlready},
		"leads already, on a take-back": {[]run{{env: a}}, run{a, []string{leadCmdFlagTakeBack}}, leadCmdLineAlready},
	} {
		t.Run(name, func(t *testing.T) {
			fx := newLeadCmdTestFx(t)
			for _, r := range tc.before {
				leadCmdTestEq(t, fx.run(r.env, r.args...).stderr, "", "a run with the list off")
			}
			list := leadCmdTestProjects(t)
			leadCmdTestEq(t, fx.run(tc.last.env, tc.last.args...), leadCmdTestResult{stdout: tc.want + "\n",
				stderr: "lead: added " + fx.project + " to the list of this machine's projects, " + list + "\n"})
			leadCmdTestEq(t, leadCmdTestRead(t, list), fx.project+"\n", "the list")
			leadCmdTestEq(t, fx.run(tc.last.env, tc.last.args...), leadCmdTestResult{stdout: leadCmdLineAlready + "\n"}, "the second run")
			leadCmdTestEq(t, leadCmdTestRead(t, list), fx.project+"\n", "the list after the second run")
		})
	}
}

// A run that does not end as the lead lists nothing, and makes no folder in HOME. If one did, its case goes red.
func TestLeadCmdListsNoOtherRun(t *testing.T) {
	agent := leadCmdTestEnv("sess-b", "202")
	agent[leadCmdEnvAgent] = "builder"
	for name, tc := range map[string]struct {
		env     map[string]string
		noBoard bool
		forbid  bool
		wide    string
		want    string
	}{
		"superseded":            {env: leadCmdTestEnv("sess-0", "101"), want: "superseded:"},
		"in the background":     {env: leadCmdTestEnv("sess-bg", "202"), wide: leadCmdTestWide, want: "superseded: a background session"},
		"an agent":              {env: agent},
		"no board":              {env: leadCmdTestEnv("sess-b", "202"), noBoard: true, want: "lead: no board yet"},
		"the forbidden project": {env: leadCmdTestEnv("sess-a", "4242"), forbid: true, want: leadCmdLineAlready},
	} {
		t.Run(name, func(t *testing.T) {
			fx := newLeadCmdTestFx(t)
			leadCmdTestEq(t, fx.run(leadCmdTestEnv("sess-0", "101")).code, 0)
			leadCmdTestEq(t, fx.run(leadCmdTestEnv("sess-a", "4242")).code, 0)
			if tc.noBoard {
				leadCmdTestOK(t, os.RemoveAll(fx.project+"/board/stories"))
			}
			if tc.forbid {
				t.Setenv("SWARM_FORBID_PROJECT", fx.project)
			}
			fx.ps.wide = tc.wide
			list := leadCmdTestProjects(t)
			leadCmdTestHas(t, fx.run(tc.env).stdout, tc.want)
			left, err := os.ReadDir(strings.TrimSuffix(list, "/.swarm/projects"))
			leadCmdTestOK(t, err)
			leadCmdTestEq(t, len(left), 0, "files in HOME")
		})
	}
}

// A list that cannot be written is one warning, and the claim's line, exit and row stay as they are. Each link's
// target stays as it was: if only the list's folder were checked, or the file it names were written through,
// its case goes red.
func TestLeadCmdListFails(t *testing.T) {
	other := "not a list of projects\n"
	link := func(t *testing.T, target, path string) {
		leadCmdTestOK(t, os.Symlink(target, path))
	}
	for name, set := range map[string]func(t *testing.T, home, target string){
		"a linked file": func(t *testing.T, home, target string) {
			leadCmdTestOK(t, os.Mkdir(home+"/.swarm", 0o755))
			link(t, target, home+"/.swarm/projects")
		},
		"a linked file SWARM_PROJECTS names": func(t *testing.T, home, target string) {
			link(t, target, home+"/link")
			t.Setenv(waitsProjectsEnv, home+"/link")
		},
		"a linked folder": func(t *testing.T, home, target string) {
			leadCmdTestOK(t, os.Rename(target, target+"s")) // the folder's own projects file
			link(t, home+"/other", home+"/.swarm")
		},
		"a file for the folder": func(t *testing.T, home, _ string) {
			leadCmdTestOK(t, os.WriteFile(home+"/.swarm", nil, 0o644))
		},
		"a folder for the file": func(t *testing.T, home, _ string) { t.Setenv(waitsProjectsEnv, home) },
		"no folder for SWARM_PROJECTS": func(t *testing.T, home, _ string) {
			t.Setenv(waitsProjectsEnv, home+"/none/projects")
		},
		"a relative SWARM_PROJECTS": func(t *testing.T, _, _ string) { t.Setenv(waitsProjectsEnv, "projects") },
		"no HOME":                   func(t *testing.T, _, _ string) { t.Setenv("HOME", "") },
	} {
		t.Run(name, func(t *testing.T) {
			fx := newLeadCmdTestFx(t)
			home := strings.TrimSuffix(leadCmdTestProjects(t), "/.swarm/projects")
			target := home + "/other/project"
			leadCmdTestOK(t, os.Mkdir(home+"/other", 0o755))
			leadCmdTestOK(t, os.WriteFile(target, []byte(other), 0o644))
			set(t, home, target)
			got := fx.run(leadCmdTestEnv("sess-a", "101"))
			leadCmdTestEq(t, leadCmdTestResult{code: got.code, stdout: got.stdout}, leadCmdTestResult{stdout: leadCmdLineTook + "\n"})
			leadCmdTestHas(t, got.stderr, "lead: this project could not be added to the list of this machine's projects: ")
			leadCmdTestEq(t, strings.Count(got.stderr, "\n"), 1, "one warning, not "+got.stderr)
			leadCmdTestHas(t, fx.file(t), "\tsess-a\t101\t", "the lead file")
			if name == "a linked folder" {
				target += "s"
			}
			leadCmdTestEq(t, leadCmdTestRead(t, target), other, "the file a link leads to")
		})
	}
}

// With SWARM_PROJECTS empty, as TestMain sets it, a lead leaves nothing in HOME. If empty were read as unset,
// each test that runs a lead would write the real $HOME: red.
func TestLeadCmdListOff(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	fx := newLeadCmdTestFx(t)
	leadCmdTestEq(t, fx.run(leadCmdTestEnv("sess-a", "101")), leadCmdTestResult{stdout: leadCmdLineTook + "\n"})
	left, err := os.ReadDir(home)
	leadCmdTestOK(t, err)
	leadCmdTestEq(t, len(left), 0, "files in HOME")
}
