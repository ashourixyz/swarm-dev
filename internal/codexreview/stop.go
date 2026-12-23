package codexreview

import (
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// stopFreezePasses is how many passes Frozen makes at most, one per level of the tree, so a process
// that forks on cannot hold Stop for good, as bin/swarm.sh's FREEZE_PASSES was.
// ponytail: a tree deeper than this loses what is under its last level; raise it if codex ever nests deeper.
const stopFreezePasses = 20

// stopColumns is the table read's columns, as `ps -A -o` takes them: each pid and its parent's.
const stopColumns = "pid=,ppid="

// stopPsBound is how long one read of the table may take before ps is killed. A read cut short is
// an empty table.
const stopPsBound = 5 * time.Second

// stopPollSeconds is the grace's poll step before the sleep scale, as poll_while's is.
const stopPollSeconds = 1

// errStopExited is stopGuard's refusal of a signal to codex's pid once codex has exited.
var errStopExited = errors.New("codex has exited: its pid is no longer its own")

// StopProcs is what Tree's read, Frozen and Stop go through: the process table and each process's
// state and signals. herdr.Runner is it.
type StopProcs interface {
	iface.Procs
	// Processes is AgentRunner.Processes: ps -A -o columns, killed once bound passes.
	Processes(columns string, bound time.Duration) (string, error)
}

// StopRun is the codex Stop stops: its pid, and the caller's funcs (CodexRun's Exited and Wait) that
// say whether it has exited and wait for it to.
type StopRun struct {
	Pid    int
	Exited func() bool
	Wait   func()
}

// StopClock is the time Stop's grace runs on: Now reads the clock and Sleep sleeps on it. The review
// gives its own (clock.Real and its sleep); a test gives a fake.
type StopClock struct {
	Now   func() time.Time
	Sleep func(time.Duration)
}

// stopRow is one line of the table: a pid and its parent's.
type stopRow struct{ pid, ppid int }

// Tree is pid and every process under it in ps, the text of a `ps -A -o pid=,ppid=` read, children
// first, as tree_pids gave them: each child's own tree, in ps's order, then pid. A line that is not
// two whole numbers is skipped, and a pid met twice, as a cycle would meet it, is given once.
func Tree(ps string, pid int) []int {
	kids := map[int][]int{}
	for _, r := range stopParse(ps) {
		kids[r.ppid] = append(kids[r.ppid], r.pid)
	}
	var out []int
	seen := map[int]bool{}
	var walk func(int)
	walk = func(p int) {
		if seen[p] {
			return
		}
		seen[p] = true
		for _, c := range kids[p] {
			walk(c)
		}
		out = append(out, p)
	}
	walk(pid)
	return out
}

// Frozen STOPs each of pids and everything under them, and gives them all, children first, as
// frozen did. Each pass STOPs the pids it has, then reads the table once for their children: a parent
// is stopped before the read, so one that loops cannot start a child behind it. Passes go on until a
// read finds no new child, one per level of the tree, but at most stopFreezePasses; what the last
// pass found is given unstopped, first. A pid the STOP fails on, one that has died, is dropped, and so
// is the table a read fails on, which ends the passes. Each pass's pids come before the last's, so no
// stopped child is orphaned before its own KILL.
func Frozen(p StopProcs, pids []int) []int {
	var out []int
	have := map[int]bool{}
	next := pids
	for i := 0; i < stopFreezePasses && len(next) > 0; i++ {
		var got []int
		for _, pid := range next {
			if p.Signal(pid, iface.ProcStop) == nil {
				got = append(got, pid)
				have[pid] = true
			}
		}
		out = append(got, out...)
		next = stopNew(p, have)
	}
	return append(next, out...)
}

// Stop TERMs codex and everything under it, gives them grace, then KILLs what Frozen finds of them,
// and waits for codex, as stop_codex did. The tree is read before the TERM, since a child whose parent
// dies leaves it. The grace is grace of elapsed time on c, polled every scaled second (one unscaled
// second on a bad scale), and lasts while codex has not exited or any other pid of the tree is alive:
// a slow liveness read uses up the grace, where poll_while's count of polls let it stretch it. Only codex's pid and the processes under it are signalled, and
// codex's pid gets nothing once codex has exited (run.Exited), as it is no longer codex's.
// A codex that has exited by the end of the read signals nothing: its children left its tree as it
// exited, and the read may have found another process on its pid. Exited is asked after the read, as
// it turns true only once codex is reaped, before which its pid is no other process's.
// ponytail: another tree pid that dies in the grace and is reused by then is signalled as bash's was.
func Stop(p StopProcs, run StopRun, grace time.Duration, c StopClock) {
	g := stopGuard{StopProcs: p, run: run}
	ps, _ := p.Processes(stopColumns, stopPsBound) // a failed read is codex alone
	if run.Exited() {
		run.Wait()
		return
	}
	pids := Tree(ps, run.Pid)
	for _, pid := range pids {
		_ = g.Signal(pid, iface.ProcTerm)
	}
	stopGrace(p, run, pids, grace, c)
	for _, pid := range Frozen(g, pids) {
		_ = g.Signal(pid, iface.ProcKill)
	}
	run.Wait()
}

// stopGrace sleeps a step at a time while less than grace has passed on c and stopLives says codex's
// tree has a process left. It checks before each step, so a tree already gone sleeps none, and each
// step is cut to what is left of the grace once stopLives has read.
func stopGrace(p iface.Procs, run StopRun, pids []int, grace time.Duration, c StopClock) {
	step, err := clock.Scaled(stopPollSeconds)
	if err != nil {
		step = stopPollSeconds * time.Second
	}
	end := c.Now().Add(grace)
	for end.After(c.Now()) && stopLives(p, run, pids) {
		if left := end.Sub(c.Now()); left > 0 { // the read may have used the rest
			c.Sleep(min(step, left))
		}
	}
}

// stopLives reports whether codex has not exited or another of pids is alive.
func stopLives(p iface.Procs, run StopRun, pids []int) bool {
	if !run.Exited() {
		return true
	}
	for _, pid := range pids {
		if pid != run.Pid && p.Alive(pid) {
			return true
		}
	}
	return false
}

// stopGuard is the StopProcs Stop signals through: it refuses any signal to codex's pid once codex
// has exited, and passes every other on.
type stopGuard struct {
	StopProcs
	run StopRun
}

func (g stopGuard) Signal(pid int, sig iface.ProcSignal) error {
	if pid == g.run.Pid && g.run.Exited() {
		return errStopExited
	}
	return g.StopProcs.Signal(pid, sig)
}

// stopNew reads the table once and gives each pid whose parent is in have and that is not in have
// itself, in ps's order. A read that fails gives none.
func stopNew(p StopProcs, have map[int]bool) []int {
	ps, err := p.Processes(stopColumns, stopPsBound)
	if err != nil {
		return nil
	}
	var out []int
	for _, r := range stopParse(ps) {
		if have[r.ppid] && !have[r.pid] {
			out = append(out, r.pid)
		}
	}
	return out
}

// stopParse is ps's lines as rows, in its order. A line that is not two whole numbers is skipped.
func stopParse(ps string) []stopRow {
	var rows []stopRow
	for line := range strings.SplitSeq(ps, "\n") {
		f := strings.Fields(line)
		if len(f) != 2 {
			continue
		}
		pid, err1 := strconv.Atoi(f[0])
		ppid, err2 := strconv.Atoi(f[1])
		if err1 != nil || err2 != nil || pid < 0 || ppid < 0 {
			continue
		}
		rows = append(rows, stopRow{pid, ppid})
	}
	return rows
}
