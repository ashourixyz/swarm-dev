package codexreview

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// The fake table's pids: init, codex-review (codex's parent), codex, and a sibling of codex under
// codex-review and an unrelated process, neither of which Stop may signal.
const (
	stopInit      = 1
	stopReview    = 50
	stopCodex     = 100
	stopSibling   = 300
	stopUnrelated = 400
)

// stopTestGrace is the grace the Stop cases give: three one-second steps at a scale of 1.
const stopTestGrace = 3 * time.Second

// What a fake process does on TERM.
const (
	stopOnExit = iota // exits, its children moving to init
	stopOnTrap        // traps it and lives on
	stopOnFork        // traps it and starts a child, as a TERM trap's chain does
)

// stopProc is one process of the fake table.
type stopProc struct {
	ppid    int
	onTerm  int
	forks   bool // starts a child behind each read of the table while it is not stopped
	stopped bool
}

// stopFake is a process table that reacts to signals as processes would, and logs each call.
type stopFake struct {
	procs  map[int]*stopProc
	next   int      // the pid the next child takes
	sent   []string // each Signal call, as "TERM 100", whether it reached a process or not
	reads  int
	sleeps []time.Duration
	waited int
	exited bool          // codex has exited and been reaped, as CodexRun.Exited says
	onRead func()        // runs at the start of each read of the table, before its snapshot
	now    time.Duration // the fake clock: how long Stop has run, moved by each sleep and liveness read
	alive  time.Duration // how long each Alive read takes on the fake clock
	killAt time.Duration // the fake clock at the first KILL, -1 before one
}

func stopNewFake() *stopFake {
	return &stopFake{next: 1000, killAt: -1, procs: map[int]*stopProc{
		stopInit:      {ppid: 0},
		stopReview:    {ppid: stopInit},
		stopCodex:     {ppid: stopReview},
		stopSibling:   {ppid: stopReview},
		stopUnrelated: {ppid: stopInit},
	}}
}

func (f *stopFake) add(pid, ppid, onTerm int) *stopProc {
	p := &stopProc{ppid: ppid, onTerm: onTerm}
	f.procs[pid] = p
	return p
}

func (f *stopFake) fork(ppid int) {
	f.add(f.next, ppid, stopOnExit)
	f.next++
}

func (f *stopFake) exit(pid int) {
	delete(f.procs, pid)
	f.exited = f.exited || pid == stopCodex
	for _, p := range f.procs {
		if p.ppid == pid {
			p.ppid = stopInit
		}
	}
}

func (f *stopFake) pids() []int {
	var out []int
	for pid := range f.procs {
		out = append(out, pid)
	}
	slices.Sort(out)
	return out
}

func (f *stopFake) Processes(columns string, bound time.Duration) (string, error) {
	if columns != stopColumns || bound != stopPsBound {
		return "", fmt.Errorf("Processes(%q, %v), want (%q, %v)", columns, bound, stopColumns, stopPsBound)
	}
	f.reads++
	if f.onRead != nil {
		f.onRead()
	}
	var b strings.Builder
	for _, pid := range f.pids() {
		fmt.Fprintf(&b, "%5d %5d\n", pid, f.procs[pid].ppid)
	}
	for _, pid := range f.pids() { // the forks land behind the read
		if p := f.procs[pid]; p.forks && !p.stopped {
			f.fork(pid)
		}
	}
	return b.String(), nil
}

func (f *stopFake) Alive(pid int) bool {
	f.now += f.alive
	_, ok := f.procs[pid]
	return ok
}

func (f *stopFake) Signal(pid int, sig iface.ProcSignal) error {
	name := map[iface.ProcSignal]string{iface.ProcTerm: "TERM", iface.ProcStop: "STOP", iface.ProcKill: "KILL"}[sig]
	f.sent = append(f.sent, fmt.Sprintf("%s %d", name, pid))
	if sig == iface.ProcKill && f.killAt < 0 {
		f.killAt = f.now
	}
	p, ok := f.procs[pid]
	if !ok {
		return errors.New("no such process")
	}
	switch {
	case sig == iface.ProcKill, sig == iface.ProcTerm && p.onTerm == stopOnExit:
		f.exit(pid)
	case sig == iface.ProcTerm && p.onTerm == stopOnFork:
		f.fork(pid)
	case sig == iface.ProcStop:
		p.stopped = true
	}
	return nil
}

// SignalGroup is never Stop's: a call lands in sent, where every case's want would miss it.
func (f *stopFake) SignalGroup(pgid int, sig iface.ProcSignal) error {
	f.sent = append(f.sent, fmt.Sprintf("group %d %d", sig, pgid))
	return errors.New("Stop sends to no group")
}

func (f *stopFake) run() StopRun {
	return StopRun{
		Pid:    stopCodex,
		Exited: func() bool { return f.exited },
		Wait:   func() { f.waited++ },
	}
}

// clock is the fake clock Stop's grace runs on: each sleep is logged and moves it on.
func (f *stopFake) clock() StopClock {
	return StopClock{
		Now:   func() time.Time { return time.Unix(0, 0).Add(f.now) },
		Sleep: func(d time.Duration) { f.sleeps = append(f.sleeps, d); f.now += d },
	}
}

// stop runs Stop on the fake at a scale of 1, and checks it waited for codex once and signalled none
// of init, codex-review, codex's sibling and the unrelated process.
func (f *stopFake) stop(t *testing.T) {
	t.Helper()
	t.Setenv("SWARM_SLEEP_SCALE", "1")
	Stop(f, f.run(), stopTestGrace, f.clock())
	if f.waited != 1 {
		t.Errorf("Stop waited for codex %d time(s), want once", f.waited)
	}
	for _, s := range f.sent {
		for _, pid := range []int{stopInit, stopReview, stopSibling, stopUnrelated} {
			if strings.HasSuffix(s, fmt.Sprintf(" %d", pid)) {
				t.Errorf("Stop sent %q, to a pid that is not codex's or under it: %v", s, f.sent)
			}
		}
	}
}

func stopEqual(t *testing.T, got, want any, why string) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s:\n got %v\nwant %v", why, got, want)
	}
}

func stopSeconds(n int) []time.Duration {
	return slices.Repeat([]time.Duration{time.Second}, n)
}

func TestTreeOrder(t *testing.T) {
	ps := "    1     0\n   50     1\n  100    50\n  101   100\n  102   100\n  103   101\n  300    50\n" +
		"  400     1\n  104   103\n  not a line\n  105   102 extra\n  106   106\n"
	stopEqual(t, Tree(ps, 100), []int{104, 103, 101, 102, 100}, "each child's tree, in ps's order, then the pid")
	stopEqual(t, Tree(ps, 106), []int{106}, "a process listed as its own parent is given once")
	stopEqual(t, Tree("", 100), []int{100}, "an empty table is the pid alone")
}

func TestFrozenStopsBeforeEachRead(t *testing.T) {
	f := stopNewFake()
	f.add(101, stopCodex, stopOnTrap).forks = true
	stopEqual(t, Frozen(f, []int{101, stopCodex}), []int{101, stopCodex}, "Frozen's pids")
	stopEqual(t, f.sent, []string{"STOP 101", "STOP 100"}, "the signals sent")
	stopEqual(t, f.reads, 1, "the reads, the one finding no new child")
	stopEqual(t, f.pids(), []int{stopInit, stopReview, stopCodex, 101, stopSibling, stopUnrelated},
		"the table after: a process that forks while it runs is stopped before the read, so it starts no child behind it")
}

func TestFrozenDeeperThanPasses(t *testing.T) {
	f := stopNewFake()
	for i := 1; i <= stopFreezePasses+5; i++ {
		f.add(stopCodex+i, stopCodex+i-1, stopOnTrap)
	}
	var want []int
	var stops []string
	for i := stopFreezePasses; i >= 0; i-- {
		want = append(want, stopCodex+i)
	}
	for i := range stopFreezePasses {
		stops = append(stops, fmt.Sprintf("STOP %d", stopCodex+i))
	}
	stopEqual(t, Frozen(f, []int{stopCodex}), want,
		"Frozen's pids: the last pass's find unstopped, first, then each pass's, the deepest first")
	stopEqual(t, f.sent, stops, "the signals sent: one level stopped a pass, for stopFreezePasses passes")
	stopEqual(t, f.reads, stopFreezePasses, "the reads")
}

func TestStopCodexExitsOnTerm(t *testing.T) {
	f := stopNewFake()
	f.add(101, stopCodex, stopOnExit)
	f.stop(t)
	stopEqual(t, f.sent, []string{"TERM 101", "TERM 100", "STOP 101"},
		"the signals sent: no KILL, and nothing to codex's pid once it has exited; the STOP to its gone child fails")
	stopEqual(t, f.sleeps, []time.Duration(nil), "the grace's sleeps: a tree gone at once waits none")
}

func TestStopCodexTrapsTerm(t *testing.T) {
	f := stopNewFake()
	f.procs[stopCodex].onTerm = stopOnFork
	f.stop(t)
	stopEqual(t, f.sent, []string{"TERM 100", "STOP 100", "STOP 1000", "KILL 1000", "KILL 100"},
		"the signals sent: KILLed after the grace, with the child its TERM trap started, the child first")
	stopEqual(t, f.sleeps, stopSeconds(3), "the grace's sleeps: all of it, 3 s in 1 s steps")
}

func TestStopLingeringChild(t *testing.T) {
	f := stopNewFake()
	f.add(101, stopCodex, stopOnTrap)
	f.stop(t)
	stopEqual(t, f.sent, []string{"TERM 101", "TERM 100", "STOP 101", "KILL 101"},
		"the signals sent: the child read before the TERM is KILLed after the grace, and codex's pid gets nothing once it has exited")
	stopEqual(t, f.sleeps, stopSeconds(3), "the grace's sleeps: it lasts while the child lives, though codex has exited")
}

func TestStopScaledGrace(t *testing.T) {
	f := stopNewFake()
	f.procs[stopCodex].onTerm = stopOnTrap
	t.Setenv("SWARM_SLEEP_SCALE", "0.25")
	Stop(f, f.run(), stopTestGrace, f.clock())
	stopEqual(t, f.sleeps, slices.Repeat([]time.Duration{250 * time.Millisecond}, 12),
		"the grace's sleeps: the scale quickens the polls, never the grace")
}

// A child that traps the TERM, with a liveness read that takes 2 s: the grace is 3 s of elapsed time,
// so the KILL comes at 3 s, after one read and one step, where three polls of a read and a step each
// (poll_while's count) would KILL it at 9 s.
func TestStopSlowLivenessRead(t *testing.T) {
	f := stopNewFake()
	f.add(101, stopCodex, stopOnTrap)
	f.alive = 2 * time.Second
	f.stop(t)
	stopEqual(t, f.sent, []string{"TERM 101", "TERM 100", "STOP 101", "KILL 101"},
		"the signals sent: the child is KILLed after the grace")
	stopEqual(t, f.killAt, stopTestGrace, "the fake clock at the KILL: the grace in seconds, not in polls")
	stopEqual(t, f.sleeps, stopSeconds(1), "the grace's sleeps: one step, the read having used 2 s of it")
}

// A codex that exits, is reaped and has its pid taken by another process, with a child, while Stop
// reads the table: the read finds that process on codex's pid, and Stop signals neither it nor its
// child.
func TestStopCodexPidReusedInTheRead(t *testing.T) {
	f := stopNewFake()
	f.onRead = func() {
		f.onRead = nil
		f.exit(stopCodex)
		f.add(stopCodex, stopUnrelated, stopOnTrap)
		f.add(101, stopCodex, stopOnTrap)
	}
	f.stop(t)
	stopEqual(t, f.sent, []string(nil), "the signals sent: none, as the pid read is no longer codex's")
	stopEqual(t, f.reads, 1, "the reads")
}
