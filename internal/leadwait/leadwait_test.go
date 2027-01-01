package leadwait

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/ghrate"
)

// leadwaitTestStart is the fake clock's start.
const leadwaitTestStart = 1700000000

// leadwaitTestRig is a run over fakes: a project in a temp folder, a fake clock that each pause moves
// on, and steps that log their names in calls. A test swaps the steps it is about.
type leadwaitTestRig struct {
	t       *testing.T
	dir     string
	now     time.Time
	out     bytes.Buffer
	err     bytes.Buffer
	sig     chan Signal
	calls   []string
	pauses  []time.Duration
	polls   int // the queue reads so far: the poll's number while it runs
	died    []string
	deps    Deps
	setting Settings
}

func leadwaitTestNew(t *testing.T) *leadwaitTestRig {
	g := &leadwaitTestRig{t: t, dir: t.TempDir(), now: time.Unix(leadwaitTestStart, 0), sig: make(chan Signal, 4)}
	g.setting = Settings{Timeout: "0", Drive: loopDriveOff}
	call := func(name string) { g.calls = append(g.calls, name) }
	none := func(name string) func() error { return func() error { call(name); return nil } }
	g.deps = Deps{
		Store:   store.Files{},
		Project: g.dir,
		Stdout:  &g.out,
		Stderr:  &g.err,
		Now:     func() time.Time { return g.now },
		After: func(d time.Duration) <-chan time.Time {
			g.pauses = append(g.pauses, d)
			g.now = g.now.Add(d)
			c := make(chan time.Time, 1)
			c <- g.now
			return c
		},
		Signals:  g.sig,
		Die:      func(msg string) { g.died = append(g.died, msg) },
		Lock:     func() error { call("lock"); return nil },
		Release:  func() { call("release") },
		LoadHeld: func() bool { return false },
		Tick: func(held bool) int {
			call("tick held=" + strconv.FormatBool(held))
			return 0
		},
		Agents:  func() bool { call("agents"); return true },
		Idle:    func() bool { return false },
		Events:  func() bool { call("events"); return false },
		Heads:   none("heads"),
		OpenPRs: func() ([]byte, error) { call("prs"); return []byte("row " + strconv.Itoa(g.polls) + "\n"), nil },
		Threads: none("threads"),
		Dropped: none("dropped"),
		Bases:   none("bases"),
		FixRuns: none("fixruns"),
		Queue: func(prsAt int64) (string, int) {
			g.polls++
			call("queue prsAt=" + strconv.FormatInt(prsAt, 10))
			return "", 0
		},
		Resend: func(Reads, *Procs) error { call("resend"); return nil },
		Unsent: func() string { call("unsent"); return "" },
		Wanted: func() bool { return false },
		Prompt: func(Reads, *Procs) string { call("prompt"); return "" },
		Strays: func() string { call("strays"); return "" },
		Usage:  func() string { call("usage"); return "" },
		PS:     func() (string, error) { return "ps", nil },
		Fold: func(lines string, quiet bool) bool {
			call("fold quiet=" + strconv.FormatBool(quiet))
			_ = os.WriteFile(g.file(pollSeen), []byte(lines+"\n"), 0o644)
			return false
		},
		Notify: func(context.Context, time.Duration) error { call("notify"); return nil },
	}
	g.deps.Rate = &ghrate.Loop{Name: "wait --lead", File: ghrate.File{Store: store.Files{}, Path: g.file(".swarm/gh-rate")},
		Stderr: &g.err, Now: func() time.Time { return g.now }}
	if err := os.MkdirAll(g.file(".swarm/lead"), 0o755); err != nil {
		t.Fatal(err)
	}
	return g
}

// file is rel under the rig's project.
func (g *leadwaitTestRig) file(rel string) string { return filepath.Join(g.dir, rel) }

// write puts data at rel under the project.
func (g *leadwaitTestRig) write(rel, data string) {
	g.t.Helper()
	if err := os.WriteFile(g.file(rel), []byte(data), 0o644); err != nil {
		g.t.Fatal(err)
	}
}

// read is rel's text under the project, "" when it is missing.
func (g *leadwaitTestRig) read(rel string) string {
	data, _ := os.ReadFile(g.file(rel))
	return string(data)
}

// run runs the loop and gives its code.
func (g *leadwaitTestRig) run() int { return Run(g.setting, g.deps) }

// count is how many calls start with prefix.
func (g *leadwaitTestRig) count(prefix string) int {
	n := 0
	for _, c := range g.calls {
		if strings.HasPrefix(c, prefix) {
			n++
		}
	}
	return n
}

// has fails unless calls holds name.
func (g *leadwaitTestRig) has(name string) {
	g.t.Helper()
	if !slices.Contains(g.calls, name) {
		g.t.Errorf("calls %q lack %q", g.calls, name)
	}
}

// wantOut fails unless stdout is exactly want.
func (g *leadwaitTestRig) wantOut(want string) {
	g.t.Helper()
	if got := g.out.String(); got != want {
		g.t.Errorf("stdout = %q, want %q", got, want)
	}
}

// If the queue's failure did not end the run with its code, or the seen write came before the queue
// read, seen would change and the wait-failed: line or code would be wrong.
func TestQueueFailureEndsTheRun(t *testing.T) {
	g := leadwaitTestNew(t)
	g.write(pollSeen, "old\n")
	g.deps.Queue = func(int64) (string, int) { return "new", 7 }
	if code := g.run(); code != 7 {
		t.Errorf("code = %d, want 7", code)
	}
	g.wantOut("wait-failed: exit 7, exit: swarm.sh wait --lead\n")
	if got := g.read(pollSeen); got != "old\n" {
		t.Errorf("seen = %q, want it left as old", got)
	}
	if g.count("resend") != 0 || g.count("fold") != 0 {
		t.Errorf("calls %q: no step runs after a failed queue", g.calls)
	}
}

// A failed step but the queue lets the poll go on to the queue and the fold.
func TestFailedStepsLetThePollGoOn(t *testing.T) {
	g := leadwaitTestNew(t)
	fail := errors.New("read failed")
	g.deps.Heads = func() error { g.calls = append(g.calls, "heads"); return fail }
	g.deps.Events = func() bool { g.calls = append(g.calls, "events"); return false }
	g.deps.OpenPRs = func() ([]byte, error) { g.calls = append(g.calls, "prs"); return nil, fail }
	g.deps.Threads = func() error { g.calls = append(g.calls, "threads"); return fail }
	g.deps.Dropped = func() error { g.calls = append(g.calls, "dropped"); return fail }
	g.deps.Bases = func() error { g.calls = append(g.calls, "bases"); return fail }
	if code := g.run(); code != 1 {
		t.Errorf("code = %d, want 1", code)
	}
	want := []string{"lock", "agents", "events", "heads", "prs", "threads", "dropped", "bases", "fixruns", "queue prsAt=0", "resend", "fold quiet=true", "release"}
	if !slices.Equal(g.calls, want) {
		t.Errorf("calls = %q, want %q", g.calls, want)
	}
	g.wantOut("")
}

// If a failed open-PR read replaced the rows or their time, the second pass's failure would show.
func TestFailedOpenPRReadKeepsRows(t *testing.T) {
	g := leadwaitTestNew(t)
	g.setting.Timeout = "60000"
	g.deps.Events = func() bool { return true } // a merge line each poll: a heads pass each poll
	g.deps.OpenPRs = func() ([]byte, error) {
		if g.polls == 0 {
			return []byte("first\n"), nil
		}
		return []byte("cut"), errors.New("read failed")
	}
	g.run()
	if got := g.read(pollPRs); got != "first\n" {
		t.Errorf("rows = %q, want the first pass's", got)
	}
	if n := g.count("queue"); n < 2 || g.count("queue prsAt=1700000000") != n {
		t.Errorf("calls %q: each queue read wants the first pass's time", g.calls)
	}
}

// If the heads pass ignored its cadence, or the merge line's word, the passes would differ.
func TestHeadsPassCadence(t *testing.T) {
	g := leadwaitTestNew(t)
	g.setting.Timeout = "90000"
	g.deps.Events = func() bool { return g.polls == 2 } // the third poll's events fold finds a merge line
	g.run()
	var passes []int
	poll := 0
	for _, c := range g.calls {
		switch {
		case c == "heads":
			passes = append(passes, poll)
		case strings.HasPrefix(c, "queue"):
			poll++
		}
	}
	if want := []int{0, 2}; !slices.Equal(passes, want) {
		t.Errorf("heads passes on polls %v, want %v", passes, want)
	}
}

// A pass every LEAD_HEADS_EVERY seconds, polls between them making none.
func TestHeadsPassEvery(t *testing.T) {
	g := leadwaitTestNew(t)
	g.setting.Timeout = "130000"
	g.setting.HeadsEvery = "60"
	g.run()
	if got := g.count("heads"); got != 3 {
		t.Errorf("%d heads passes over polls at 0, 30, 60, 90 and 120 s, want 3", got)
	}
}

// RATE_WAIT 90 s, both budgets spent, with 30 s left pauses 30 s.
func TestBackoffNeverPastTheTimeout(t *testing.T) {
	g := leadwaitTestNew(t)
	g.setting.Timeout = "30000"
	g.write(".swarm/gh-rate", "10 5000 "+strconv.Itoa(leadwaitTestStart+85)+"\ngraphql 10 5000 "+strconv.Itoa(leadwaitTestStart+900)+"\n")
	g.run()
	if len(g.pauses) == 0 || g.pauses[0] != 30*time.Second {
		t.Errorf("pauses = %v, want 30s first", g.pauses)
	}
}

// RATE_TIMES stretches LEAD_POLL.
func TestBackoffTimes(t *testing.T) {
	g := leadwaitTestNew(t)
	g.setting.Timeout = "3600000"
	g.write(".swarm/gh-rate", "100 5000 "+strconv.Itoa(leadwaitTestStart+3000)+"\n")
	g.deps.Queue = func(int64) (string, int) { g.polls++; return "", map[bool]int{true: 2}[g.polls == 2] }
	g.run()
	if !slices.Equal(g.pauses, []time.Duration{4 * 30 * time.Second}) {
		t.Errorf("pauses = %v, want four polls' 2m0s", g.pauses)
	}
}

// wait --lead 0 makes one poll and prints nothing.
func TestZeroTimeout(t *testing.T) {
	g := leadwaitTestNew(t)
	if code := g.run(); code != 1 {
		t.Errorf("code = %d, want 1", code)
	}
	if g.count("queue") != 1 || len(g.pauses) != 0 {
		t.Errorf("calls %q, pauses %v: want one poll", g.calls, g.pauses)
	}
	g.wantOut("")
}

// If the minutes were not rounded up, 1100 ms would read as 0 min.
func TestTimeoutLine(t *testing.T) {
	g := leadwaitTestNew(t)
	g.setting.Timeout = "1100"
	if code := g.run(); code != 1 {
		t.Errorf("code = %d, want 1", code)
	}
	g.wantOut("timeout: nothing new in 1 min, exit: swarm.sh wait --lead\n")
	if !slices.Equal(g.pauses, []time.Duration{2 * time.Second}) {
		t.Errorf("pauses = %v, want the 2 s left", g.pauses)
	}
}

// The timeout is read as decimal: 090000 is 90 s.
func TestTimeoutDecimal(t *testing.T) {
	g := leadwaitTestNew(t)
	g.setting.Timeout = "090000"
	g.run()
	g.wantOut("timeout: nothing new in 2 min, exit: swarm.sh wait --lead\n")
}

// USR1 in a pause gives the replaced: line and 143; a second signal after it prints nothing.
func TestUSR1InPause(t *testing.T) {
	g := leadwaitTestNew(t)
	g.setting.Timeout = "60000"
	g.deps.After = func(time.Duration) <-chan time.Time {
		g.sig <- SigUSR1
		g.sig <- SigHUP
		return nil
	}
	if code := g.run(); code != 143 {
		t.Errorf("code = %d, want 143", code)
	}
	g.wantOut("replaced: a newer wait --lead watches now\n")
	g.has("release")
}

// TERM, INT and HUP give the wait-failed: line with their codes.
func TestSignalCodes(t *testing.T) {
	for sig, code := range map[Signal]int{SigTERM: 143, SigINT: 130, SigHUP: 129} {
		g := leadwaitTestNew(t)
		g.setting.Timeout = "60000"
		g.deps.After = func(time.Duration) <-chan time.Time { g.sig <- sig; return nil }
		if got := g.run(); got != code {
			t.Errorf("signal %d: code = %d, want %d", sig, got, code)
		}
		g.wantOut("wait-failed: exit " + strconv.Itoa(code) + ", exit: swarm.sh wait --lead\n")
	}
}

// If the replaced: line went through the step's output, the run's stdout would lack it.
func TestUSR1InStep(t *testing.T) {
	g := leadwaitTestNew(t)
	var step bytes.Buffer
	g.deps.Bases = func() error {
		g.sig <- SigUSR1
		step.WriteString("bases\n")
		return nil
	}
	if code := g.run(); code != 143 {
		t.Errorf("code = %d, want 143", code)
	}
	g.wantOut("replaced: a newer wait --lead watches now\n")
	if g.count("queue") != 0 {
		t.Errorf("calls %q: no step runs after the signal", g.calls)
	}
}

// A signal after the run said why it ends changes nothing.
func TestSignalAfterLines(t *testing.T) {
	g := leadwaitTestNew(t)
	g.deps.Fold = func(string, bool) bool {
		g.out.WriteString("merge: x\n")
		g.sig <- SigTERM
		return true
	}
	if code := g.run(); code != 0 {
		t.Errorf("code = %d, want 0", code)
	}
	g.wantOut("merge: x\n")
}

// leadwaitTestBroken is a stdout that takes no write.
type leadwaitTestBroken struct{}

func (leadwaitTestBroken) Write([]byte) (int, error) { return 0, errors.New("closed") }

// A failed stdout write keeps the code.
func TestFailedWriteKeepsCode(t *testing.T) {
	g := leadwaitTestNew(t)
	g.deps.Stdout = leadwaitTestBroken{}
	g.deps.Queue = func(int64) (string, int) { return "", 7 }
	if code := g.run(); code != 7 {
		t.Errorf("code = %d, want 7", code)
	}
}

// The resend pass never gets the last poll's process list; the prompt lines share the pass's.
func TestResendGetsThisPollsList(t *testing.T) {
	g := leadwaitTestNew(t)
	g.setting.Timeout = "30000"
	g.deps.Wanted = func() bool { return true }
	reads := 0
	g.deps.PS = func() (string, error) { reads++; return "ps " + strconv.Itoa(reads), nil }
	var got []string
	g.deps.Resend = func(_ Reads, p *Procs) error {
		list, _ := p.List(false)
		got = append(got, list)
		return nil
	}
	g.deps.Prompt = func(_ Reads, p *Procs) string {
		list, _ := p.List(false)
		got = append(got, list)
		return ""
	}
	g.run()
	if want := []string{"ps 1", "ps 1", "ps 2", "ps 2"}; !slices.Equal(got, want) {
		t.Errorf("lists = %q, want %q", got, want)
	}
}

// A fresh read replaces the list for the poll's later readers.
func TestProcsFresh(t *testing.T) {
	n := 0
	p := Procs{read: func() (string, error) { n++; return strconv.Itoa(n), nil }}
	p.List(false)
	if got, _ := p.List(true); got != "2" {
		t.Errorf("fresh = %q, want 2", got)
	}
	if got, _ := p.List(false); got != "2" {
		t.Errorf("after fresh = %q, want 2", got)
	}
	p.read = func() (string, error) { return "", errors.New("ps failed") }
	if _, ok := p.List(true); ok {
		t.Error("a failed read gave a list")
	}
}

// The reads folder is emptied for the poll, the deadline 20 s away, and gone at the poll's end.
func TestReadsFolder(t *testing.T) {
	g := leadwaitTestNew(t)
	if err := os.MkdirAll(g.file(pollReads+"/old"), 0o755); err != nil {
		t.Fatal(err)
	}
	var got Reads
	g.deps.Resend = func(r Reads, _ *Procs) error {
		got = r
		if _, err := os.Stat(g.file(pollReads + "/old")); err == nil {
			t.Error("the last poll's reads were left")
		}
		return nil
	}
	g.run()
	if got.Dir != g.file(pollReads) || !got.Deadline.Equal(time.Unix(leadwaitTestStart+20, 0)) {
		t.Errorf("reads = %+v, want %s and 20 s away", got, g.file(pollReads))
	}
	if _, err := os.Stat(g.file(pollReads)); err == nil {
		t.Error("the reads folder outlived the poll")
	}
}

// The first poll is quiet only with no seen; the prompt lines run when a pane wants them, when seen
// holds a prompt: line, or when herdr's list was not read; the unsent lines only with a marker.
func TestPollConditions(t *testing.T) {
	g := leadwaitTestNew(t)
	g.write(pollSeen, "prompt: x\n")
	if err := os.MkdirAll(g.file(pollBriefs), 0o755); err != nil {
		t.Fatal(err)
	}
	g.write(pollBriefs+"/a.unsent", "")
	g.run()
	g.has("fold quiet=false")
	g.has("prompt")
	g.has("unsent")

	g = leadwaitTestNew(t)
	g.deps.Agents = func() bool { return true }
	g.run()
	if g.count("prompt") != 0 || g.count("unsent") != 0 {
		t.Errorf("calls %q: no prompt lines and no unsent lines", g.calls)
	}

	g = leadwaitTestNew(t)
	g.deps.Agents = func() bool { return false }
	g.run()
	g.has("prompt")
}

// The lines join one to a line, each step's trailing newlines cut, and reach the fold.
func TestLinesReachTheFold(t *testing.T) {
	g := leadwaitTestNew(t)
	g.setting.UsageWarn = "80"
	if err := os.MkdirAll(g.file(pollTells), 0o755); err != nil {
		t.Fatal(err)
	}
	g.deps.Queue = func(int64) (string, int) { return "a", 0 }
	g.deps.Prompt = func(Reads, *Procs) string { return "" }
	g.deps.Strays = func() string { return "b\n\n" }
	g.deps.Usage = func() string { return "usage: c\n" }
	var got string
	g.deps.Fold = func(lines string, _ bool) bool { got = lines; return false }
	g.run()
	if got != "a\nb\nusage: c" {
		t.Errorf("fold got %q", got)
	}
}

// The strays step runs only while .swarm/tells is a folder, the usage step only with usage_warn_percent.
func TestStraysAndUsageGates(t *testing.T) {
	g := leadwaitTestNew(t)
	g.write(pollTells, "a file")
	g.run()
	if g.count("strays") != 0 || g.count("usage") != 0 {
		t.Errorf("calls %q: no strays with tells a file, no usage unset", g.calls)
	}
}

// With the drive on, one tick a poll before the herdr list, given the load hold's word.
func TestDriveTick(t *testing.T) {
	g := leadwaitTestNew(t)
	g.setting.Drive = ""
	g.setting.Timeout = "30000"
	g.deps.LoadHeld = func() bool { return true }
	g.run()
	ticks := 0
	for i, c := range g.calls {
		if strings.HasPrefix(c, "tick") {
			ticks++
			if c != "tick held=true" || g.calls[i+1] != "agents" {
				t.Errorf("calls %q: each tick has --load-held and comes before the herdr list", g.calls)
			}
		}
	}
	if ticks != 2 {
		t.Errorf("%d ticks over two polls, want 2", ticks)
	}

	g = leadwaitTestNew(t)
	g.run()
	if g.count("tick") != 0 {
		t.Errorf("calls %q: no tick with the drive off", g.calls)
	}
}

// If the need check went, a tick that exits 10 would let the queue's failure end the run.
func TestDriveNeed(t *testing.T) {
	g := leadwaitTestNew(t)
	g.setting.Drive = loopDriveOn
	g.deps.Tick = func(bool) int { return DriveNeed }
	g.deps.Queue = func(int64) (string, int) { return "", 7 }
	if code := g.run(); code != 0 {
		t.Errorf("code = %d, want 0", code)
	}
	g.wantOut("")

	g = leadwaitTestNew(t)
	g.setting.Drive = loopDriveOn
	g.deps.Tick = func(bool) int { return DriveNeed }
	if code := g.run(); code != 0 {
		t.Errorf("code = %d with the queue read, want 0", code)
	}
	g.has("fold quiet=true")
}

// A tick that fails warns with its exit, and the poll goes on to the queue.
func TestDriveTickFails(t *testing.T) {
	g := leadwaitTestNew(t)
	g.setting.Drive = loopDriveOn
	g.deps.Tick = func(bool) int { return 3 }
	g.run()
	if got := g.err.String(); got != "warning: wait --lead: the drive's tick failed (exit 3); the wait goes on\n" {
		t.Errorf("stderr = %q", got)
	}
	g.has("queue prsAt=1700000000")
}

// Each bad value dies word for word, before the lock, with one wait-failed: exit 1 line.
func TestBadValuesDie(t *testing.T) {
	for _, c := range []struct {
		s    Settings
		want string
	}{
		{Settings{Drive: "maybe"}, "SWARM_LEAD_DRIVE is on or off, not 'maybe'"},
		{Settings{Timeout: "1.5"}, "wait --lead: the timeout is in milliseconds, not '1.5'"},
		{Settings{Poll: "0"}, "SWARM_LEAD_POLL is whole seconds, at least 1, not '0'"},
		{Settings{HeadsEvery: "x"}, "SWARM_LEAD_HEADS_EVERY is whole seconds, at least 1, not 'x'"},
		{Settings{UsageEvery: "-1"}, "SWARM_USAGE_EVERY is whole seconds, not '-1'"},
	} {
		g := leadwaitTestNew(t)
		g.setting = c.s
		if code := g.run(); code != 1 {
			t.Errorf("%+v: code = %d, want 1", c.s, code)
		}
		if !slices.Equal(g.died, []string{c.want}) {
			t.Errorf("%+v: died %q, want %q", c.s, g.died, c.want)
		}
		g.wantOut("wait-failed: exit 1, exit: swarm.sh wait --lead\n")
		if g.count("lock") != 0 {
			t.Errorf("%+v: the lock was taken", c.s)
		}
	}
}

// A lock that cannot be taken dies with its message.
func TestLockDies(t *testing.T) {
	g := leadwaitTestNew(t)
	g.deps.Lock = func() error { return errors.New("cannot write x") }
	if code := g.run(); code != 1 || !slices.Equal(g.died, []string{"cannot write x"}) {
		t.Errorf("code = %d, died %q", code, g.died)
	}
	if g.count("queue") != 0 {
		t.Error("a poll ran without the lock")
	}
}

// A failed threads or dropped-PR read is followed by the bases and the queue.
func TestThreadsDroppedFail(t *testing.T) {
	g := leadwaitTestNew(t)
	g.deps.Threads = func() error { return errors.New("threads") }
	g.deps.Dropped = func() error { return errors.New("dropped") }
	g.run()
	g.has("bases")
	g.has("queue prsAt=1700000000")
}

// If the lock's die came before its signal, a HUP while the lock waits would give exit 1, and a USR1
// the wait-failed: line.
func TestSignalInLockWins(t *testing.T) {
	for sig, want := range map[Signal]string{
		SigHUP:  "wait-failed: exit 129, exit: swarm.sh wait --lead\n",
		SigUSR1: "replaced: a newer wait --lead watches now\n",
	} {
		g := leadwaitTestNew(t)
		g.deps.Lock = func() error { g.sig <- sig; return errors.New("the earlier run did not stop") }
		if code := g.run(); code != exitsCodes[sig] {
			t.Errorf("signal %d: code = %d, want %d", sig, code, exitsCodes[sig])
		}
		g.wantOut(want)
		if len(g.died) != 0 {
			t.Errorf("signal %d: died %q, want no die", sig, g.died)
		}
	}
}

// If the load check and the tick were one step, a USR1 during the load check would still start a tick.
func TestSignalBeforeTick(t *testing.T) {
	g := leadwaitTestNew(t)
	g.setting.Drive = loopDriveOn
	g.deps.LoadHeld = func() bool { g.sig <- SigUSR1; return false }
	if code := g.run(); code != 143 {
		t.Errorf("code = %d, want 143", code)
	}
	if g.count("tick") != 0 {
		t.Errorf("calls %q: no tick after the signal", g.calls)
	}
	g.wantOut("replaced: a newer wait --lead watches now\n")
}
