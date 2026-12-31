package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/herdr"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/leadfile"
)

// The old lead's recorded pid and start, the caller's own CLAUDE_PID and start, and a start that is
// no process's.
const (
	nextTookOverTestOldPid   = 4242
	nextTookOverTestOldStart = "Mon Dec 14 09:00:00 2026"
	nextTookOverTestOwnPid   = 5151
	nextTookOverTestOwnStart = "Tue Dec 15 08:00:00 2026"
	nextTookOverTestReused   = "Tue Dec 15 09:30:00 2026"
)

// nextTookOverTestWant is the line for sess-b, which took the lead at 10:01 from the old lead's pid.
const nextTookOverTestWant = "took-over: this session took the lead at 2026-12-15T10:01:00Z from the session with pid 4242, which is still open; it no longer leads, and closing it is yours when you like"

// nextTookOverTestPs is a ps stub: it gives out, or err, and counts its reads.
type nextTookOverTestPs struct {
	out   string
	err   error
	reads int
}

func (p *nextTookOverTestPs) read() (string, error) {
	p.reads++
	return p.out, p.err
}

// nextTookOverTestRow is a claim row at minute m past 10:00 on 2026-12-15.
func nextTookOverTestRow(session string, pid int, start string, m int) string {
	at := time.Date(2026, 12, 15, 10, m, 0, 0, time.UTC)
	return leadfile.Row{Kind: leadfile.KindClaim, Session: session, Pid: pid, Start: start, At: at}.Line() + "\n"
}

// nextTookOverTestRows writes a lead file that holds lines, and gives the rows leadfile reads back.
func nextTookOverTestRows(t *testing.T, lines ...string) []leadfile.Row {
	t.Helper()
	f := leadfile.File{Store: store.Files{}, Path: leadfile.Path(t.TempDir())}
	nextTestWrite(t, f.Path, strings.Join(lines, ""))
	rows, err := f.Read()
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

// nextTookOverTestCase is a lead file's rows, a caller's id and CLAUDE_PID, the pids alive, ps's
// output, and the line and the count of ps reads it wants.
type nextTookOverTestCase struct {
	name   string
	rows   []string
	id     string
	pid    string
	alive  map[int]bool
	ps     string
	want   string
	wantPs int // the ps reads it may make; -1 for any
}

// run fails unless the line for the case's caller is want, with no error and wantPs ps reads.
func (tc nextTookOverTestCase) run(t *testing.T) {
	t.Helper()
	ps := &nextTookOverTestPs{out: tc.ps}
	env := map[string]string{leadfile.EnvSession: tc.id, leadfile.EnvPid: tc.pid}
	got, err := nextTookOverLine(nextTookOverDeps{rows: nextTookOverTestRows(t, tc.rows...),
		alive: func(pid int) bool { return tc.alive[pid] }, getenv: func(k string) string { return env[k] }, ps: ps.read})
	if err != nil {
		t.Fatalf("error %v; want none", err)
	}
	if got != tc.want {
		t.Errorf("line = %q; want %q", got, tc.want)
	}
	if tc.wantPs >= 0 && ps.reads != tc.wantPs {
		t.Errorf("ps reads = %d; want %d", ps.reads, tc.wantPs)
	}
}

// If the line were printed for a pid alone, for a reused pid, for a dead pid (or ps ran for one), for
// an unrecorded pid or start, for the caller's own process under a new id, or for a session that is not
// the lead by either half of the pair, a case here goes red.
func TestNextTookOverLine(t *testing.T) {
	old := strconv.Itoa(nextTookOverTestOldPid)
	own := strconv.Itoa(nextTookOverTestOwnPid)
	oldRow := nextTookOverTestRow("sess-a", nextTookOverTestOldPid, nextTookOverTestOldStart, 0)
	newRow := nextTookOverTestRow("sess-b", nextTookOverTestOwnPid, nextTookOverTestOwnStart, 1)
	both := []string{oldRow, newRow}
	alive := map[int]bool{nextTookOverTestOldPid: true, nextTookOverTestOwnPid: true}
	psOld := "  " + old + " " + nextTookOverTestOldStart + "\n" + own + " " + nextTookOverTestOwnStart + "\n"
	psReused := old + " " + nextTookOverTestReused + "\n" + own + " " + nextTookOverTestOwnStart + "\n"
	cases := []nextTookOverTestCase{
		{name: "the old lead runs with its recorded start", rows: both, id: "sess-b", pid: own, alive: alive,
			ps: psOld, want: nextTookOverTestWant, wantPs: 1},
		{name: "a reused pid: alive with another start", rows: both, id: "sess-b", pid: own, alive: alive,
			ps: psReused, wantPs: 1},
		{name: "a dead pid runs no ps", rows: both, id: "sess-b", pid: own, alive: map[int]bool{}, ps: psOld},
		{name: "pid 0", rows: []string{nextTookOverTestRow("sess-a", 0, nextTookOverTestOldStart, 0), newRow},
			id: "sess-b", pid: own, alive: map[int]bool{0: true}, ps: "0 " + nextTookOverTestOldStart + "\n"},
		{name: "start -", rows: []string{nextTookOverTestRow("sess-a", nextTookOverTestOldPid, leadfile.NoStart, 0), newRow},
			id: "sess-b", pid: own, alive: alive, ps: old + " -\n"},
		{name: "the old row is sess-b's own process", id: "sess-b", pid: own, alive: alive, wantPs: -1,
			rows: []string{nextTookOverTestRow("sess-a", nextTookOverTestOwnPid, nextTookOverTestOwnStart, 0), newRow},
			ps:   own + " " + nextTookOverTestOwnStart + "\n"},
		{name: "sess-a, the superseded session", rows: both, id: "sess-a", pid: old, alive: alive, ps: psOld, wantPs: -1},
		{name: "sess-c, no lead by either half", rows: both, id: "sess-c", pid: "6161", alive: alive, ps: psOld},
		{name: "sess-c with no CLAUDE_PID", rows: both, id: "sess-c", alive: alive, ps: psOld},
		{name: "no lead file reads no ps", id: "sess-b", pid: own, alive: alive, ps: psOld},
		// The pair (a): a /loop tick after /clear, under a new id, in the old lead's own process.
		{name: "pair (a): the old row is this process under another id", id: "sess-x", pid: own, alive: alive,
			rows: []string{nextTookOverTestRow("sess-a", nextTookOverTestOwnPid, nextTookOverTestOwnStart, 0), newRow},
			ps:   own + " " + nextTookOverTestOwnStart + "\n", wantPs: -1},
		// The pair (b): claude --resume gave sess-b a new CLAUDE_PID; sess-a still runs.
		{name: "pair (b): the lead's id with a new CLAUDE_PID", rows: both, id: "sess-b", pid: "7171", alive: alive,
			ps: psOld, want: nextTookOverTestWant, wantPs: 1},
		// The lead by its pid half: a new id after /clear in the lead row's process. It asks for ps twice,
		// its own start and the old lead's; nextTookOverOnce runs ps once for both.
		{name: "the lead by its pid and start under a new id", rows: both, id: "sess-b2", pid: own, alive: alive,
			ps: psOld, want: nextTookOverTestWant, wantPs: 2},
		{name: "the lead row's pid with another start is not the lead", rows: both, id: "sess-b2", pid: own, alive: alive,
			ps: old + " " + nextTookOverTestOldStart + "\n" + own + " " + nextTookOverTestReused + "\n", wantPs: 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, tc.run)
	}
}

// If a ps read that failed printed a line, printed nothing on stderr, or printed more than one
// warning; or if a lead file that cannot be read warned beside nextLeadSuperseded's warning (a valid
// id), or gave no warning where nextLeadSuperseded reads nothing (no id): this goes red.
func TestNextTookOverPrintWarnsOnce(t *testing.T) {
	rows := nextTookOverTestRows(t, nextTookOverTestRow("sess-a", nextTookOverTestOldPid, nextTookOverTestOldStart, 0),
		nextTookOverTestRow("sess-b", nextTookOverTestOwnPid, nextTookOverTestOwnStart, 1))
	bad := errors.New("leads.tsv: line 2: 2 fields, not 5")
	cases := []struct {
		name    string
		id      string
		readErr error
		ps      *nextTookOverTestPs
		warns   int
	}{
		{"a ps read that fails", "sess-b", nil, &nextTookOverTestPs{err: errors.New("ps: exit status 1")}, 1},
		{"a bad lead file, a valid id: the superseded check warned", "sess-b", bad, &nextTookOverTestPs{}, 0},
		{"a bad lead file, no id", "", bad, &nextTookOverTestPs{}, 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var out, errb bytes.Buffer
			env := map[string]string{leadfile.EnvSession: tc.id}
			nextTookOverPrint(&out, &errb, nextTookOverDeps{rows: rows, readErr: tc.readErr, alive: func(int) bool { return true },
				getenv: func(k string) string { return env[k] }, ps: tc.ps.read})
			if out.Len() != 0 {
				t.Errorf("stdout = %q; want nothing", out.String())
			}
			if n := strings.Count(errb.String(), nextTookOverWarn); n != tc.warns || strings.Count(errb.String(), "\n") != tc.warns {
				t.Errorf("stderr = %q; want %d warning: line(s)", errb.String(), tc.warns)
			}
		})
	}
}

// nextTookOverTestRun runs nextCmd on project's board, and gives its stdout and stderr.
func nextTookOverTestRun(t *testing.T, project string) (string, string) {
	t.Helper()
	return nextNowaitTestRun(t, project, nextCmd)
}

// nextTookOverTestProcStart is this test's own pid and ps's start for it, the old lead's stand-in.
func nextTookOverTestProcStart(t *testing.T) (int, string) {
	t.Helper()
	pid := os.Getpid()
	out, err := herdr.Runner{}.Processes(leadfile.PsColumns, nextLeadPsBound)
	if err != nil {
		t.Fatalf("ps: %v", err)
	}
	start, ok := leadfile.StartOf(out, pid)
	if !ok {
		t.Fatalf("ps lists no start for this test's pid %d", pid)
	}
	return pid, start
}

// Through nextCmd, with the real store and ps, the old lead being this test's own process: if the line
// came before the front lines, after the step, or changed any other line, or if a bad lead file or a
// failed ps changed the front lines or the step or warned more than once, this goes red.
func TestNextTookOverInNext(t *testing.T) {
	t.Setenv(nextEnvPane, "")
	t.Setenv(nextEnvHerdr, "")
	t.Setenv(leadfile.EnvSession, "sess-b")
	t.Setenv(leadfile.EnvPid, "")
	project := t.TempDir()
	nextTestWrite(t, filepath.Join(project, "docs", "stories", "README.md"), "# Stories\n")
	nextTestWrite(t, filepath.Join(project, "docs", "stories", "h.md"), "---\nkind: code\nstatus: ready\nheld_for: paused\n---\n# h\n")
	base, baseErr := nextTookOverTestRun(t, project)
	baseLines := strings.Split(strings.TrimSuffix(base, "\n"), "\n")
	if len(baseLines) < 2 || !strings.HasPrefix(baseLines[0], "held h ") {
		t.Fatalf("next with no lead file = %q; want the held front line, then the step", base)
	}

	pid, start := nextTookOverTestProcStart(t)
	at := time.Date(2026, 12, 15, 10, 1, 0, 0, time.UTC)
	rows := nextTookOverTestRow("sess-a", pid, start, 0) +
		leadfile.Row{Kind: leadfile.KindClaim, Session: "sess-b", Pid: 0, Start: leadfile.NoStart, At: at}.Line() + "\n"
	nextTestWrite(t, leadfile.Path(project), rows)
	got, _ := nextTookOverTestRun(t, project)
	line := strings.Replace(nextTookOverTestWant, "pid 4242", "pid "+strconv.Itoa(pid), 1)
	want := baseLines[0] + "\n" + line + "\n" + strings.Join(baseLines[1:], "\n") + "\n"
	if got != want {
		t.Errorf("next = %q; want %q", got, want)
	}
	if again, _ := nextTookOverTestRun(t, project); again != base {
		t.Errorf("next again = %q; want no took-over: line, %q", again, base)
	}

	nextTestWrite(t, leadfile.Path(project), rows+"claim\tbad\n")
	nextTookOverTestSame(t, "a bad row", project, base, baseErr)

	nextTestWrite(t, leadfile.Path(project), rows)
	bin := t.TempDir()
	writeExecutable(t, filepath.Join(bin, "ps"), "#!/bin/sh\nexit 1\n")
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	nextTookOverTestSame(t, "a ps read that fails", project, base, baseErr)
}

// If the line came on every run while the old session lives, came only for the first takeover, or was
// lost when its record cannot be written, this goes red.
func TestNextTookOverPrintsOncePerTakeover(t *testing.T) {
	project := t.TempDir()
	row := func(session string, pid, m int) string {
		return nextTookOverTestRow(session, pid, nextTookOverTestOldStart, m)
	}
	first := row("sess-a", nextTookOverTestOldPid, 0) + row("sess-b", nextTookOverTestOwnPid, 1)
	second := first + row("sess-c", 6161, 2)
	psOut := ""
	for _, pid := range []int{nextTookOverTestOldPid, nextTookOverTestOwnPid} {
		psOut += strconv.Itoa(pid) + " " + nextTookOverTestOldStart + "\n"
	}
	run := func(rows, session, want string) {
		t.Helper()
		var out, errb bytes.Buffer
		nextTookOverPrint(&out, &errb, nextTookOverDeps{rows: nextTookOverTestRows(t, rows),
			alive: func(int) bool { return true }, ps: (&nextTookOverTestPs{out: psOut}).read,
			getenv: func(k string) string { return map[string]string{leadfile.EnvSession: session}[k] },
			store:  store.Files{}, seen: project + nextTookOverSeenFile})
		if out.String() != want || errb.Len() != 0 {
			t.Errorf("%s: stdout %q, stderr %q; want %q and no stderr", session, out.String(), errb.String(), want)
		}
	}
	firstLine := nextTookOverTestWant + "\n"
	secondLine := strings.NewReplacer("10:01", "10:02", "4242", "5151").Replace(firstLine)

	run(first, "sess-b", firstLine) // no .swarm/lead yet, so no record can be written
	run(first, "sess-b", firstLine)

	nextTestWrite(t, leadfile.Path(project), first)
	run(first, "sess-b", firstLine)
	run(first, "sess-b", "")
	run(second, "sess-c", secondLine)
	run(second, "sess-c", "")
}

// nextTookOverTestSame fails unless next on project prints base, with one warning: line on stderr
// past baseErr's.
func nextTookOverTestSame(t *testing.T, name, project, base, baseErr string) {
	t.Helper()
	got, gotErr := nextTookOverTestRun(t, project)
	if got != base {
		t.Errorf("%s: next = %q; want it as with no lead file, %q", name, got, base)
	}
	extra := strings.Replace(gotErr, baseErr, "", 1)
	if strings.Count(extra, "\n") != 1 || !strings.HasPrefix(extra, "warning: ") {
		t.Errorf("%s: stderr = %q; want %q and one warning: line", name, gotErr, baseErr)
	}
}
