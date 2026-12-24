package leadagents

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// The scene every case starts from: one ready story's builder, idle with an uncommitted edit, its own
// work three hours old and no background task running.
const (
	idlebuilderTestSlug    = "fix-it"
	idlebuilderTestMinutes = 60
	idlebuilderTestNow     = int64(1_800_000_000)
	idlebuilderTestOwn     = idlebuilderTestNow - 3*3600
	idlebuilderTestDue     = idlebuilderTestMinutes * 60
	idlebuilderTestLine    = "idle-builder: fix-it (idle 60 min with uncommitted edits and no background task running), " +
		"exit: swarm.sh tell fix-it nudge <file>"
)

var errIdlebuilderTest = errors.New("read failed")

// idlebuilderFake is one poll's reads, and the calls the due-only checks got.
type idlebuilderFake struct {
	dir                   string
	now                   int64
	agentsOK              bool
	pane                  string
	idle                  bool
	own                   int64
	hasOwn                bool
	running, testRun      bool
	status                string
	named                 []string
	idleErr, ownErr       error
	taskErr, gitErr       error
	gitTimedOut           bool
	gitCode               int
	testRunCalls, gitCall int
}

func idlebuilderNewFake(t *testing.T) *idlebuilderFake {
	t.Helper()
	return &idlebuilderFake{dir: t.TempDir(), now: idlebuilderTestNow, agentsOK: true, pane: "w1-p1", idle: true,
		own: idlebuilderTestOwn, hasOwn: true, status: " M main.go\n"}
}

func (f *idlebuilderFake) record() string {
	return filepath.Join(f.dir, ".swarm", "lead", "idle-builders")
}
func (f *idlebuilderFake) seen() string { return filepath.Join(f.dir, "seen") }

// idlebuilderWrite makes path hold s, its folder too.
func idlebuilderWrite(t *testing.T, path, s string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}

// idlebuilderRead is path's text, "" when it is missing.
func idlebuilderRead(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	return string(b)
}

// idlebuilderRec is a record line for the scene's builder, first seen idle at first.
func idlebuilderRec(own, first int64) string {
	return idlebuilderTestSlug + " " + strconv.FormatInt(own, 10) + " " + strconv.FormatInt(first, 10) + "\n"
}

func (f *idlebuilderFake) poll() []string {
	return IdleBuilderLines(IdleBuilderDeps{
		Store: store.Files{}, Record: f.record(), LeadSeen: f.seen(), Named: f.named,
		QueueMinutes: idlebuilderTestMinutes, Now: f.now, AgentsOK: f.agentsOK,
		Candidates: func() []IdleBuilderCandidate {
			return []IdleBuilderCandidate{{Slug: idlebuilderTestSlug, Name: idlebuilderTestSlug, Worktree: f.dir}}
		},
		Pane:    func(string) string { return f.pane },
		Idle:    func(string) (bool, error) { return f.idle, f.idleErr },
		OwnWork: func(string) (int64, bool, error) { return f.own, f.hasOwn, f.ownErr },
		Tasks:   func(string) (bool, error) { return f.running, f.taskErr },
		TestRun: func(string, time.Duration) bool { f.testRunCalls++; return f.testRun },
		Git: func(c iface.GitCall) (iface.GitResult, error) {
			f.gitCall++
			return iface.GitResult{Stdout: f.status, TimedOut: f.gitTimedOut, Code: f.gitCode}, f.gitErr
		},
	})
}

// TestIdleBuilderLines is Done when (1): the line once the record is queue_minutes old, and none for
// each builder with a reason to sit idle.
func TestIdleBuilderLines(t *testing.T) {
	due := idlebuilderRec(idlebuilderTestOwn, idlebuilderTestNow-idlebuilderTestDue)
	cases := []struct {
		name   string
		record string
		seen   string
		set    func(*idlebuilderFake)
		want   []string
	}{
		{name: "due", record: due, want: []string{idlebuilderTestLine}},
		{name: "minute-short", record: idlebuilderRec(idlebuilderTestOwn, idlebuilderTestNow-idlebuilderTestDue+60)},
		{name: "task-running", record: due, set: func(f *idlebuilderFake) { f.running = true }},
		// The task func's answer is the whole input: bgtasks reports an older live task (a swarm.sh wait,
		// an async agent) beside a newer ended one as running, and its own tests hold that mix.
		{name: "older-live-task", record: due, set: func(f *idlebuilderFake) { f.running = true }},
		{name: "test-run", record: due, set: func(f *idlebuilderFake) { f.testRun = true }},
		{name: "clean-worktree", record: due, set: func(f *idlebuilderFake) { f.status = "" }},
		{name: "working", record: due, set: func(f *idlebuilderFake) { f.idle = false }},
		{name: "not-live", record: due, set: func(f *idlebuilderFake) { f.pane = "" }},
		{name: "newer-own-work", record: idlebuilderRec(idlebuilderTestOwn-60, idlebuilderTestNow-idlebuilderTestDue)},
		{name: "named-stuck", record: due, set: func(f *idlebuilderFake) { f.named = []string{idlebuilderTestSlug} }},
		{name: "prompt", record: due, seen: "prompt: fix-it (prompt), exit: herdr pane read w1-p1\n"},
		{name: "bad-record", record: idlebuilderTestSlug + " " + strconv.FormatInt(idlebuilderTestOwn, 10) + " soon\n"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := idlebuilderNewFake(t)
			idlebuilderWrite(t, f.record(), c.record)
			idlebuilderWrite(t, f.seen(), c.seen)
			if c.set != nil {
				c.set(f)
			}
			if got := f.poll(); !slices.Equal(got, c.want) {
				t.Errorf("lines = %q, want %q", got, c.want)
			}
		})
	}
}

// TestIdleBuilderDueOnly is Done when (3)'s last part: a record younger than queue_minutes makes no
// test-run or git read, and a due one makes one of each.
func TestIdleBuilderDueOnly(t *testing.T) {
	f := idlebuilderNewFake(t)
	f.poll()
	if f.testRunCalls != 0 || f.gitCall != 0 {
		t.Errorf("young record: %d test-run and %d git reads, want none", f.testRunCalls, f.gitCall)
	}
	f.now += idlebuilderTestDue
	f.poll()
	if f.testRunCalls != 1 || f.gitCall != 1 {
		t.Errorf("due record: %d test-run and %d git reads, want one each", f.testRunCalls, f.gitCall)
	}
}

// TestIdleBuilderClockIsLeadSight is Done when (2): a long task that ended just now, with own work
// hours old, gives no line on that poll and the line queue_minutes later.
func TestIdleBuilderClockIsLeadSight(t *testing.T) {
	f := idlebuilderNewFake(t)
	if got := f.poll(); len(got) != 0 {
		t.Errorf("first idle poll: lines = %q, want none", got)
	}
	if got, want := idlebuilderRead(t, f.record()), idlebuilderRec(idlebuilderTestOwn, idlebuilderTestNow); got != want {
		t.Errorf("record = %q, want %q", got, want)
	}
	f.now += idlebuilderTestDue
	if got, want := f.poll(), []string{idlebuilderTestLine}; !slices.Equal(got, want) {
		t.Errorf("poll queue_minutes later: lines = %q, want %q", got, want)
	}
}

// TestIdleBuilderWorkingRestarts is Done when (3): a builder seen working between two idle polls
// starts its clock again.
func TestIdleBuilderWorkingRestarts(t *testing.T) {
	f := idlebuilderNewFake(t)
	f.poll()
	f.now += idlebuilderTestDue / 2
	f.idle = false
	f.poll()
	if got := idlebuilderRead(t, f.record()); got != "" {
		t.Errorf("record after a working poll = %q, want none", got)
	}
	f.now += idlebuilderTestDue / 2
	f.idle = true
	if got := f.poll(); len(got) != 0 {
		t.Errorf("idle again: lines = %q, want none", got)
	}
	if got, want := idlebuilderRead(t, f.record()), idlebuilderRec(idlebuilderTestOwn, f.now); got != want {
		t.Errorf("record = %q, want %q", got, want)
	}
}

// TestIdleBuilderFailedRead is Done when (3): a failed herdr, state, own-work, task or git read keeps
// LEAD_SEEN's line, adds none and leaves the record as it was.
func TestIdleBuilderFailedRead(t *testing.T) {
	cases := map[string]func(*idlebuilderFake){
		"herdr":    func(f *idlebuilderFake) { f.agentsOK = false },
		"state":    func(f *idlebuilderFake) { f.idleErr = errIdlebuilderTest },
		"own-work": func(f *idlebuilderFake) { f.ownErr = errIdlebuilderTest },
		"task":     func(f *idlebuilderFake) { f.taskErr = errIdlebuilderTest },
		"git": func(f *idlebuilderFake) {
			// Own work as the record has it, so the record is due and the git read runs.
			f.own, f.gitErr = idlebuilderTestOwn-60, errIdlebuilderTest
		},
		// A clean status, so a read taken as good would drop the line.
		"git-timed-out": func(f *idlebuilderFake) { f.own, f.gitTimedOut, f.status = idlebuilderTestOwn-60, true, "" },
		"git-exit":      func(f *idlebuilderFake) { f.own, f.gitCode, f.status = idlebuilderTestOwn-60, 128, "" },
	}
	// A record a poll would rewrite: due, with own work older than the builder's.
	record := idlebuilderRec(idlebuilderTestOwn-60, idlebuilderTestNow-2*idlebuilderTestDue)
	for name, set := range cases {
		t.Run(name, func(t *testing.T) {
			f := idlebuilderNewFake(t)
			idlebuilderWrite(t, f.record(), record)
			idlebuilderWrite(t, f.seen(), idlebuilderTestLine+"\n")
			set(f)
			if got, want := f.poll(), []string{idlebuilderTestLine}; !slices.Equal(got, want) {
				t.Errorf("lines = %q, want %q", got, want)
			}
			if got := idlebuilderRead(t, f.record()); got != record {
				t.Errorf("record = %q, want %q as it was", got, record)
			}
		})
	}
}

// TestIdleBuilderLosesRecord: a builder with a task running, a test run in its pane, or a stuck: or
// prompt: line to the lead loses its due record, so its clock starts again once that ends and a task
// that ended a moment ago never counts as long idle.
func TestIdleBuilderLosesRecord(t *testing.T) {
	cases := map[string]func(*idlebuilderFake){
		"task":     func(f *idlebuilderFake) { f.running = true },
		"test-run": func(f *idlebuilderFake) { f.testRun = true },
		"named":    func(f *idlebuilderFake) { f.named = []string{idlebuilderTestSlug} },
		"prompt":   func(f *idlebuilderFake) { idlebuilderWrite(t, f.seen(), "prompt: fix-it (prompt), exit: x\n") },
	}
	for name, set := range cases {
		t.Run(name, func(t *testing.T) {
			f := idlebuilderNewFake(t)
			idlebuilderWrite(t, f.record(), idlebuilderRec(idlebuilderTestOwn, idlebuilderTestNow-idlebuilderTestDue))
			set(f)
			f.poll()
			if got := idlebuilderRead(t, f.record()); got != "" {
				t.Errorf("record = %q, want none", got)
			}
		})
	}
}
