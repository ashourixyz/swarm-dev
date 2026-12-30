package main

// wait --lead's own pid file, the locks beside it, and the bounds of its ps reads.

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/leadwait"
)

const movedLeadQueuePid = ".swarm/lead/pid"

// The columns of wait --lead's two ps reads, as the ps stub takes them.
const (
	movedLeadQueuePsCommand = "-A -ww -o command="
	movedLeadQueuePsHolder  = "-A -ww -o pid=,command="
)

// hung runs one poll with ps's read of columns hanging and each read's bound at 2 s, and checks that the poll
// cut the read there. The bounds' own value is 10 s.
func (m *movedLeadQueue) hung(columns string, extra ...string) {
	m.t.Helper()
	m.is("wait --lead's ps reads are bounded at 10 s", [2]time.Duration{leadWaitPsBound, pidLockPsBound}, [2]time.Duration{10 * time.Second, 10 * time.Second})
	defer func(ps, lock time.Duration) { leadWaitPsBound, pidLockPsBound = ps, lock }(leadWaitPsBound, pidLockPsBound)
	leadWaitPsBound, pidLockPsBound = 2*time.Second, 2*time.Second
	m.set("ps.hang", columns)
	start := time.Now()
	m.poll(extra...)
	m.unset("ps.hang")
	m.check("the poll read "+columns+", which hung", m.logged("ps", columns) == 0 && strings.Contains(leadWaitTestLog(m.root, "ps.cut"), columns))
	if took := time.Since(start); took > 40*time.Second { // the stub hangs for 60 s
		m.t.Errorf("FAIL a poll with a hung ps ends once its reads are cut: it took %v", took)
	}
}

// holder starts a wait --lead of its own process, for 15 minutes unless it is stopped, and waits until it
// holds the pid file.
func (m *movedLeadQueue) holder() (*exec.Cmd, func() string) {
	m.t.Helper()
	cmd, out := m.start(m.t, m.env, "--lead", "900000")
	m.waitPid(m.t, cmd.Process.Pid)
	return cmd, out.String
}

// takes is one poll that notes whom the pid file names while it reads the queue.
func (m *movedLeadQueue) takes() (named string) {
	m.t.Helper()
	m.pollsWith(1, func(d *leadwait.Deps) {
		queue := d.Queue
		d.Queue = func(at int64) (string, int) {
			named = strings.TrimSpace(m.read(movedLeadQueuePid))
			return queue(at)
		}
	})
	return named
}

// movedLeadQueueDead is the pid of a process that has ended.
func movedLeadQueueDead(t *testing.T) string {
	t.Helper()
	cmd := exec.Command("/bin/sh", "-c", "exit 0")
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	return strconv.Itoa(cmd.Process.Pid)
}

// If a hung ps read as an empty list, a poll would press Enter in a box a tell is typing in, start a second
// fix-main run or stop another wait --lead: this goes red.
func TestMovedLeadQueueHungPs(t *testing.T) {
	t.Run("the resend pass", func(t *testing.T) {
		m := movedLeadQueueLocal(t)
		m.listed("b1:idle")
		m.set("pane.w:p1", movedLeadQueueUnsent)
		m.turns("b1")
		m.event("story", "b1", 2*time.Minute)
		m.promptOff = true
		m.hung(movedLeadQueuePsCommand)
		m.is("with the process list hung, the resend pass reads no pane and sends nothing", m.sent("b1"), [3]int{})
		m.check("and leaves .swarm/lead/resend as it was", !m.there(".swarm/lead/resend"))
		m.poll()
		m.is("with ps answering, it reads the pane and sends the brief", m.sent("b1"), [3]int{1, 1, 1})
		m.check("and writes .swarm/lead/resend", m.read(".swarm/lead/resend") != "")
	})
	t.Run("a fix-main run", func(t *testing.T) {
		m := movedLeadQueueBase(t)
		m.unset("ps")
		m.base("main", movedLeadQueueB1, "test:failure")
		m.fixLocked()
		m.poll(movedLeadQueueLockWait)
		row, pid := m.read(".swarm/lead/fixes"), m.runPid(movedLeadQueueB1)
		m.check("a red head starts a fix-main run", pid > 1 && syscall.Kill(pid, 0) == nil)
		m.hung(movedLeadQueuePsHolder, movedLeadQueueLockWait)
		m.is("with the process list hung, the run's row stays as it was", m.read(".swarm/lead/fixes"), row)
		m.check("and the run lives", pid > 1 && syscall.Kill(pid, 0) == nil && !strings.Contains(m.read(movedLeadQueueLogB1), "stopped run"))
		m.is("and no second run starts", m.runs(movedLeadQueueB1), 1)
	})
	t.Run("the pid file's holder", func(t *testing.T) {
		m := movedLeadQueueLocal(t)
		cmd, said := m.holder()
		m.hung(movedLeadQueuePsHolder)
		m.silent("a run that cannot read who holds the pid file says it stops no one, and polls")
		m.check("and takes the file over, removing it as its own at its end", !m.there(movedLeadQueuePid))
		if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
			t.Fatal(err)
		}
		m.is("the holder lived, and got no USR1: a TERM ends it", strconv.Itoa(leadWaitTestExit(t, cmd))+" "+said(), "143 wait-failed: exit 143, exit: swarm.sh wait --lead\n")
	})
}

// If a newer wait --lead ran beside an older one, waited for ever on one in a slow read or on a dead one's
// file, or gave the file up, two leads would watch the board or none: this goes red.
func TestMovedLeadQueuePidFile(t *testing.T) {
	me := strconv.Itoa(os.Getpid())
	t.Run("a live holder", func(t *testing.T) {
		m := movedLeadQueueLocal(t)
		cmd, said := m.holder()
		m.is("the newer run holds the pid file", m.takes(), me)
		m.says("and says it stopped the older", 1, "swarm: wait --lead: stopping the earlier run (pid "+strconv.Itoa(cmd.Process.Pid)+"); this one watches now")
		m.is("the older says one replaced: line and exits 143", strconv.Itoa(leadWaitTestExit(t, cmd))+" "+said(), "143 replaced: a newer wait --lead watches now\n")
	})
	t.Run("a holder in a slow read", func(t *testing.T) {
		m := movedLeadQueueLocal(t)
		m.set("list.hang", "")
		cmd, said := m.holder()
		for end := time.Now().Add(30 * time.Second); leadWaitTestLog(m.root, "list.hung") == ""; time.Sleep(20 * time.Millisecond) {
			if time.Now().After(end) {
				t.Fatal("the holder never read herdr")
			}
		}
		m.unset("list.hang")
		m.lockQuick = true
		m.is("the newer run holds the pid file", m.takes(), me)
		leadWaitTestExit(t, cmd)
		status, _ := cmd.ProcessState.Sys().(syscall.WaitStatus)
		m.check("the older, which no USR1 ends in its read, is killed", status.Signaled() && status.Signal() == syscall.SIGKILL)
		m.is("and prints nothing", said(), "")
		if pid, err := strconv.Atoi(strings.TrimSpace(leadWaitTestLog(m.root, "list.hung"))); err == nil && pid > 1 {
			_ = syscall.Kill(pid, syscall.SIGKILL)
		}
	})
	t.Run("a dead holder", func(t *testing.T) {
		m := movedLeadQueueLocal(t)
		m.put(movedLeadQueuePid, movedLeadQueueDead(t)+"\n")
		m.is("a dead run's pid file is taken over", m.takes(), me)
		m.silent("stopping no one")
		m.check("and removed at the end", !m.there(movedLeadQueuePid))
	})
	t.Run("a dead holder whose file another run reclaims", func(t *testing.T) {
		m := movedLeadQueueLocal(t)
		dead := movedLeadQueueDead(t) + "\n"
		m.put(movedLeadQueuePid, dead)
		m.put(movedLeadQueuePid+".reclaim/x", "")
		m.lockQuick = true
		m.poll()
		m.is("the run ends 1", m.code, 1)
		m.check("with one wait-failed: line", strings.HasPrefix(m.out, "wait-failed: exit 1, exit: swarm.sh wait --lead\n") && strings.Count(m.out, "wait-failed:") == 1)
		m.check("saying the .reclaim stays", strings.Contains(m.out, "pid.reclaim stays; remove it if nothing holds "+m.path(movedLeadQueuePid)))
		m.is("and leaves the dead run's file", m.read(movedLeadQueuePid), dead)
	})
}

// If a poll restarted a review agent while another poll holds that agent's restart lock, one PR would get
// two: this goes red.
func TestMovedLeadQueueReviewRestartLock(t *testing.T) {
	m := movedLeadQueueLocal(t)
	m.item("s", "kind: code", "status: ready")
	m.put(".swarm/briefs/review-s.md", "Review "+leadWaitTestURL+", the PR of story s, at its head x, in this worktree.\n")
	m.event("story", "s", 3*time.Hour)
	m.event("review-agent:try", "s", 2*time.Hour, "(try 1 of 3) started")
	m.event("review-agent", "s", 2*time.Hour, "review-agent: review-s did not start; it ran nothing: pane not found (try 1 of 3)")
	m.listed("s:working")
	m.set("proj/.swarm/lead/review-s.restart.lock/x", "")
	m.poll()
	m.is("with the restart lock held, a poll whose restart is due starts no review agent", m.events("review-agent:restart", "s"), 0)
	m.check("and writes no pid", !m.there(".swarm/lead/review-s.restart.pid"))
	m.unset("proj/.swarm/lead/review-s.restart.lock")
	m.poll()
	m.is("with it free, the same poll starts one", m.events("review-agent:restart", "s"), 1)
	leadWaitTestLogged(m.root, "restart-env ")
	m.is("for that PR", strings.Count(leadWaitTestLog(m.root, "swarm.log"), "review-agent s "+leadWaitTestURL+"\n"), 1)
}

// If upgrade read a pid file it cannot take as one an upgrade holds, it would exit 0 with nothing upgraded:
// this goes red.
func TestMovedLeadQueueUpgradePidFile(t *testing.T) {
	t.Parallel() // the second case waits out 5 s of pauses
	upgrade := func(m *movedLeadQueue) {
		m.t.Helper()
		m.commands()
		m.set("home/.claude-plugin/plugin.json", `{"version":"0.0.1"}`)
		cmd := exec.Command("/bin/bash", filepath.Join(m.home, "bin", "swarm.sh"), "upgrade", "--foreground")
		cmd.Env = append(append(append(os.Environ(), m.leadWaitTestFix.env...), m.env...), envSwarmProject+"="+m.proj)
		out, _ := cmd.CombinedOutput()
		m.out, m.code = string(out), cmd.ProcessState.ExitCode()
	}
	t.Run("an unwritable .swarm", func(t *testing.T) {
		if os.Getuid() == 0 {
			t.Skip("root writes into a folder whatever its mode")
		}
		m := movedLeadQueueLocal(t)
		if err := os.Chmod(m.path(".swarm"), 0o555); err != nil {
			t.Fatal(err)
		}
		upgrade(m)
		if err := os.Chmod(m.path(".swarm"), 0o755); err != nil { // so the test's folder can be removed
			t.Fatal(err)
		}
		m.check("upgrade exits 1, saying once that it cannot write", m.code == 1 && strings.Count(m.out, "cannot write") == 1)
	})
	t.Run("a dead upgrade whose file another run reclaims", func(t *testing.T) {
		m := movedLeadQueueLocal(t)
		m.put(".swarm/upgrade.pid", movedLeadQueueDead(t)+" - "+m.path(".swarm/upgrade-x.log")+"\n")
		m.put(".swarm/upgrade.pid.reclaim/x", "")
		upgrade(m)
		m.check("upgrade exits 1, saying once that the .reclaim stays",
			m.code == 1 && strings.Count(m.out, "upgrade.pid.reclaim stays; remove it if nothing holds") == 1)
	})
}
