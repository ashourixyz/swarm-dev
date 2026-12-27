package upgraderun

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/pidlock"
)

const (
	// runTestPid is the run's pid, and runTestHolderPid the pid of an upgrade already running.
	runTestPid       = 7777
	runTestHolderPid = 5
	runTestVersion   = "0.49.0"
	runTestSummary   = "a: 0.48.0 -> 0.49.0\n"
	runTestUpgrade   = "bash /x/bin/swarm.sh upgrade --foreground"
	// runTestReads is how many 1 s reads a test gives the run before it calls it hung.
	runTestReads = 50
)

// runTestStart is the wall clock at the run's start, the bash's stubbed date.
var runTestStart = time.Date(2026, 12, 24, 10, 0, 0, 0, time.Local)

// runTestCase is one case of testdata/run.json.
type runTestCase struct {
	Case   string   `json:"case"`
	Args   []string `json:"args"`
	Holder string   `json:"holder"`
	// HolderAtStart has the holder answer from the first read, so the run's own Busy check finds it.
	HolderAtStart bool   `json:"holder_at_start"`
	Tmp           string `json:"tmp"`
	Rounds        string `json:"rounds"`
	RcRecord      int    `json:"rc_record"`
	Jump          bool   `json:"jump"`
	Stops         int    `json:"stops"`
	Want          struct {
		Exit   int      `json:"exit"`
		Stdout []string `json:"stdout"`
		Die    string   `json:"die"`
		Groups []string `json:"groups"`
		Unwind []string `json:"unwind"`
	} `json:"want"`
}

// runTimer is one of the fake clock's pending timers: it fires once mono reaches at.
type runTimer struct {
	at time.Duration
	ch chan time.Time
}

// runFake is the run's fakes: a wall clock and a monotonic one, which a sleep moves and a jump does
// not, the steps' calls, and the holder's command reads.
type runFake struct {
	mu            sync.Mutex
	wall          time.Time
	mono          time.Duration
	timers        []runTimer
	groups        []string
	unwinds       []string
	cmdReads      int
	rounds        Rounds
	block         bool          // the rounds run until they are stopped
	blockUnwind   bool          // and so does the unwind
	leftAt        time.Duration // mono when the stop's leftovers ran
	workStarted   chan struct{}
	unwindStarted chan struct{}
	unwindAt      time.Duration // mono when the unwind started
	stops         chan struct{}
	rc            int
	out           bytes.Buffer
}

func runTestFake() *runFake {
	return &runFake{
		wall: runTestStart, workStarted: make(chan struct{}), unwindStarted: make(chan struct{}),
		stops: make(chan struct{}, 2),
	}
}

func (f *runFake) now() time.Time {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.wall
}

func (f *runFake) after(d time.Duration) <-chan time.Time {
	f.mu.Lock()
	defer f.mu.Unlock()
	ch := make(chan time.Time, 1)
	f.timers = append(f.timers, runTimer{at: f.mono + d, ch: ch})
	return ch
}

// pending says whether a timer waits.
func (f *runFake) pending() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.timers) > 0
}

// sleep moves both clocks on by d, as a machine awake does, and fires each timer due.
func (f *runFake) sleep(d time.Duration) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.mono += d
	f.wall = f.wall.Add(d)
	kept := f.timers[:0]
	for _, t := range f.timers {
		if t.at <= f.mono {
			t.ch <- f.wall
			continue
		}
		kept = append(kept, t)
	}
	f.timers = kept
}

// jump moves the wall clock alone, as a machine that slept finds it on waking.
func (f *runFake) jump(d time.Duration) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.wall = f.wall.Add(d)
}

func (f *runFake) monoNow() time.Duration {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.mono
}

func (f *runFake) log(list *[]string, s string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	*list = append(*list, s)
}

// command answers the holder's command read: none at the first read, as the run's own Busy check
// finds the lock free, then an upgrade.
func (f *runFake) command(int) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.cmdReads++
	if f.cmdReads == 1 {
		return "", nil
	}
	return runTestUpgrade, nil
}

func (f *runFake) deps(t *testing.T, project string) Deps {
	return Deps{
		Lock: pidlock.Deps{
			Store: store.Files{}, MoveNew: store.Files{}.MoveNew, Command: f.command, Sleep: func(time.Duration) {},
			Pid: runTestPid,
		},
		PidFile:      project + "/.swarm/upgrade.pid",
		Out:          &f.out,
		HerdrVersion: func() error { return nil },
		Version:      func() (string, error) { return runTestVersion, nil },
		Detach: func(string, string) (int, error) {
			t.Error("the run detached, where it should have stopped or run in the foreground")
			return 1, nil
		},
		Want: func(string) string { return "W" },
		Work: func(ctx context.Context, _ Plan) Rounds {
			close(f.workStarted)
			if f.block {
				<-ctx.Done()
			}
			return f.rounds
		},
		Leftovers: func(Plan, string) {
			f.mu.Lock()
			f.leftAt = f.mono
			f.mu.Unlock()
		},
		Unwind: func(ctx context.Context, _ Plan, phrase string) {
			f.log(&f.unwinds, phrase)
			f.mu.Lock()
			f.unwindAt = f.mono
			f.mu.Unlock()
			close(f.unwindStarted)
			if f.blockUnwind {
				<-ctx.Done()
			}
		},
		Untold:   func(Plan, string) {},
		Summary:  func(Plan) string { return runTestSummary },
		Tally:    func(_ Plan, label string, rc int) string { return "tally " + label + " " + strconv.Itoa(rc) + "\n" },
		Rc:       func(Plan) int { return f.rc },
		EndGroup: func(g Group) { f.log(&f.groups, map[Group]string{GroupRounds: "rounds", GroupUnwind: "unwind"}[g]) },
		Now:      f.now,
		After:    f.after,
		Stops:    f.stops,
	}
}

// runTestProject makes a project with its board, epics e1 and Bad, and gives the project and board.
func runTestProject(t *testing.T) (project, board string) {
	project = filepath.Join(t.TempDir(), "p")
	board = project + "/docs"
	runTestMust(t, os.MkdirAll(board+"/epics", 0o755))
	runTestMust(t, os.MkdirAll(project+"/.swarm", 0o755))
	for _, e := range []string{"e1", "Bad"} {
		runTestMust(t, os.WriteFile(board+"/epics/"+e+".md", nil, 0o644))
	}
	return project, board
}

type runResult struct {
	code int
	err  error
}

// runTestGo starts Run and gives the channel its result comes on.
func runTestGo(d Deps, in Input) <-chan runResult {
	res := make(chan runResult, 1)
	go func() {
		code, err := Run(d, in)
		res <- runResult{code, err}
	}()
	return res
}

// runTestDrive moves the fake's clocks on a second at a time, each time a timer waits, until the run
// ends or it has had runTestReads of them; it gives the result and how many seconds it moved.
func runTestDrive(t *testing.T, f *runFake, res <-chan runResult) (runResult, int) {
	for n := 0; n <= runTestReads; {
		select {
		case r := <-res:
			return r, n
		case <-time.After(time.Millisecond):
		}
		if f.pending() {
			f.sleep(TickSeconds * time.Second)
			n++
		}
	}
	t.Fatalf("the run did not end within %d reads of a second", runTestReads)
	return runResult{}, 0
}

// TestRunIsTheBash: each case of testdata/run.json, recorded from bash's upgrade_agents, gives the
// same lines, die, exit, group ends and unwind phrase.
func TestRunIsTheBash(t *testing.T) {
	raw, err := os.ReadFile("testdata/run.json")
	runTestMust(t, err)
	var rec struct {
		Cases []runTestCase `json:"cases"`
	}
	runTestMust(t, json.Unmarshal(raw, &rec))
	if len(rec.Cases) != 17 {
		t.Fatalf("testdata/run.json holds %d cases, want 17", len(rec.Cases))
	}
	for _, c := range rec.Cases {
		t.Run(c.Case, func(t *testing.T) { runTestCaseRun(t, c) })
	}
}

func runTestCaseRun(t *testing.T, c runTestCase) {
	project, board := runTestProject(t)
	f := runTestFake()
	f.rc, f.block, f.blockUnwind = c.RcRecord, c.Rounds == "block", c.Stops > 1
	switch c.Rounds {
	case "limit":
		f.rounds.Limit = true
	case "fail 3":
		f.rounds.Rc = 3
	case "fail 143":
		f.rounds.Rc = ExitStopped
	}
	d := runTestDeps(t, f, project, c)
	res := runTestGo(d, Input{Args: c.Args, Board: board, Project: project, Tmp: runTestTmp(t, c)})
	if c.Jump || c.Stops > 0 {
		<-f.workStarted
	}
	if c.Jump {
		f.jump((WaitMsDefault + StopMsDefault) * time.Millisecond)
	}
	if c.Stops > 0 {
		f.stops <- struct{}{}
	}
	if c.Stops > 1 {
		<-f.unwindStarted
		f.stops <- struct{}{}
	}
	r, _ := runTestDrive(t, f, res)
	runTestEqual(t, c.Want.Exit, r.code)
	if c.Want.Die != "" {
		runTestEqual(t, strings.ReplaceAll(c.Want.Die, "{board}", board), fmt.Sprint(r.err))
	} else if r.err != nil {
		t.Errorf("die %q, want none", r.err)
	}
	want := ""
	for _, l := range c.Want.Stdout {
		want += strings.ReplaceAll(l, "{pid}", strconv.Itoa(runTestPid)) + "\n"
	}
	runTestEqual(t, want, f.out.String())
	runTestEqual(t, c.Want.Groups, f.groups)
	runTestEqual(t, c.Want.Unwind, f.unwinds)
	if _, err := os.Stat(d.PidFile); c.Holder == "" && err == nil {
		t.Error("the run kept its lock")
	}
}

// runTestDeps is the fake's Deps, with the case's holder planted in the pid file.
func runTestDeps(t *testing.T, f *runFake, project string, c runTestCase) Deps {
	d := f.deps(t, project)
	if c.Holder != "" {
		runTestMust(t, os.WriteFile(d.PidFile, []byte(c.Holder+"\n"), 0o644))
		if c.HolderAtStart {
			d.Lock.Command = func(int) (string, error) { return runTestUpgrade, nil }
		}
	} else {
		d.Lock.Command = func(int) (string, error) { return "", nil }
	}
	return d
}

// runTestTmp is the case's TMPDIR, a fresh folder when it names none.
func runTestTmp(t *testing.T, c runTestCase) string {
	if c.Tmp != "" {
		return c.Tmp
	}
	return t.TempDir()
}

// TestRunStopsWithinOneReadOfAClockJump: a wall clock that jumps past the halt, as a Mac that slept
// finds it, stops the run at the next 1 s read, never at a timer to the halt.
func TestRunStopsWithinOneReadOfAClockJump(t *testing.T) {
	project, board := runTestProject(t)
	f := runTestFake()
	f.block, f.rc = true, 1
	d := f.deps(t, project)
	d.Lock.Command = func(int) (string, error) { return "", nil }
	res := runTestGo(d, Input{Args: []string{"--foreground"}, Board: board, Project: project, Tmp: t.TempDir()})
	<-f.workStarted
	jumped := f.monoNow()
	f.jump((WaitMsDefault + StopMsDefault) * time.Millisecond)
	r, _ := runTestDrive(t, f, res)
	if f.leftAt-jumped > TickSeconds*time.Second {
		t.Errorf("the stop began %v after the jump, want within one 1 s read", f.leftAt-jumped)
	}
	runTestEqual(t, 1, r.code)
	if !strings.Contains(f.out.String(), "tally "+labelLimit+" 1\n") {
		t.Errorf("output %q has no time limit tally", f.out.String())
	}
	runTestEqual(t, []string{phraseLimit}, f.unwinds)
}

// TestRunSecondStopCutsTheUnwind: a TERM mid-round stops the run with 143, and a second one cuts its
// unwind short, well before UnwindSeconds, its calls then ended.
func TestRunSecondStopCutsTheUnwind(t *testing.T) {
	project, board := runTestProject(t)
	f := runTestFake()
	f.block, f.blockUnwind = true, true
	d := f.deps(t, project)
	d.Lock.Command = func(int) (string, error) { return "", nil }
	res := runTestGo(d, Input{Args: []string{"--foreground"}, Board: board, Project: project, Tmp: t.TempDir()})
	<-f.workStarted
	f.stops <- struct{}{}
	<-f.unwindStarted
	f.stops <- struct{}{}
	r, _ := runTestDrive(t, f, res)
	runTestEqual(t, ExitStopped, r.code)
	if took := f.monoNow() - f.unwindAt; took >= UnwindSeconds*time.Second {
		t.Errorf("the unwind took %v, want the second stop to cut it short of %ds", took, UnwindSeconds)
	}
	runTestEqual(t, []string{"rounds", "unwind"}, f.groups)
}

// TestRunLockErrorIsADie: a Lock whose Take fails with an error, not a holder, gives the run's die
// with Take's line: never the already-runs line, nor exit 0.
func TestRunLockErrorIsADie(t *testing.T) {
	project, board := runTestProject(t)
	f := runTestFake()
	d := f.deps(t, project)
	blocker := project + "/.swarm/x"
	runTestMust(t, os.WriteFile(blocker, nil, 0o644))
	d.PidFile = blocker + "/upgrade.pid" // under a file, so the take cannot write its temp file
	d.Lock.Command = func(int) (string, error) { return "", nil }
	code, err := Run(d, Input{Args: []string{"--foreground"}, Board: board, Project: project, Tmp: t.TempDir()})
	runTestEqual(t, 1, code)
	runTestEqual(t, "cannot write "+d.PidFile+"."+strconv.Itoa(runTestPid), fmt.Sprint(err))
	runTestEqual(t, "", f.out.String())
}

// TestRunRefusesWhenPsFails: while the pid file names an upgrade ps cannot read, the run starts nothing,
// detached or not, dies with a line of its own and leaves the file, whether the read fails at the run's
// own check or only at the take. A run that read it as none running would move agents a live upgrade moves.
func TestRunRefusesWhenPsFails(t *testing.T) {
	const holds = "4242 - /x/upgrade.log\n"
	for _, c := range []struct {
		name string
		args []string
		fine int // how many command reads answer, naming no upgrade, before they fail
	}{
		{"detached", nil, 0},
		{"foreground", []string{"--foreground"}, 0},
		{"at the take", []string{"--foreground"}, 1},
	} {
		t.Run(c.name, func(t *testing.T) {
			project, board := runTestProject(t)
			f := runTestFake()
			d := f.deps(t, project) // its Detach fails the test
			d.Work = func(context.Context, Plan) Rounds { t.Error("the rounds ran"); return Rounds{} }
			runTestMust(t, os.WriteFile(d.PidFile, []byte(holds), 0o644))
			reads := 0
			d.Lock.Command = func(int) (string, error) {
				if reads++; reads <= c.fine {
					return "", nil
				}
				return "", context.DeadlineExceeded
			}
			code, err := Run(d, Input{Args: c.args, Board: board, Project: project, Tmp: t.TempDir()})
			runTestEqual(t, 1, code)
			runTestEqual(t, "upgrade: ps could not say whether pid 4242 in "+d.PidFile+" still runs an upgrade ("+
				context.DeadlineExceeded.Error()+"), so nothing was started: run it again, or remove that file if none runs", fmt.Sprint(err))
			runTestEqual(t, "", f.out.String())
			left, err := os.ReadFile(d.PidFile)
			runTestMust(t, err)
			runTestEqual(t, holds, string(left))
		})
	}
}

// TestRunDetachesUnlessForeground: a run neither --foreground nor the worker gives Detach's exit, with
// the log and epic, and a worker runs in the foreground.
func TestRunDetachesUnlessForeground(t *testing.T) {
	project, board := runTestProject(t)
	f := runTestFake()
	d := f.deps(t, project)
	d.Lock.Command = func(int) (string, error) { return "", nil }
	var got []string
	d.Detach = func(log, epic string) (int, error) { got = []string{log, epic}; return 4, nil }
	code, err := Run(d, Input{Args: []string{"e1"}, Board: board, Project: project})
	runTestMust(t, err)
	runTestEqual(t, 4, code)
	runTestEqual(t, []string{project + "/.swarm/upgrade-0.49.0.log", "e1"}, got)
	_, fg, err := Args(d, Input{Args: []string{"e1"}, Board: board, Worker: true})
	runTestMust(t, err)
	if !fg {
		t.Error("a worker ran detached")
	}
}

// TestUnlockLeavesAnotherPidsFile: Unlock removes the pid file only while it names this run.
func TestUnlockLeavesAnotherPidsFile(t *testing.T) {
	project, _ := runTestProject(t)
	d := runTestFake().deps(t, project)
	runTestMust(t, os.WriteFile(d.PidFile, []byte("999 - L\n"), 0o644))
	Unlock(d)
	if _, err := os.Stat(d.PidFile); err != nil {
		t.Errorf("Unlock removed another pid's file: %v", err)
	}
	runTestMust(t, os.WriteFile(d.PidFile, []byte(strconv.Itoa(runTestPid)+" - L\n"), 0o644))
	Unlock(d)
	if _, err := os.Stat(d.PidFile); err == nil {
		t.Error("Unlock kept this run's file")
	}
}

// TestRunStopMs: SWARM_UPGRADE_STOP_MS stands only as a whole number of at least 1.
func TestRunStopMs(t *testing.T) {
	for v, want := range map[string]int64{"": StopMsDefault, "0": StopMsDefault, "01": StopMsDefault, "x": StopMsDefault, "5": 5} {
		if got := runStopMs(v); got != want {
			t.Errorf("runStopMs(%q) = %d, want %d", v, got, want)
		}
	}
}

// runTestMust stops the test on a setup step's error.
func runTestMust(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// runTestEqual fails the test, going on, when got is not want.
func runTestEqual(t *testing.T, want, got any) {
	t.Helper()
	if !reflect.DeepEqual(want, got) {
		t.Errorf("got %#v, want %#v", got, want)
	}
}
