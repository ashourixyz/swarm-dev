package herdr

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// runnerStopGrace is the Grace the tests set: under procsReapBound, as upgrade's UPGRADE_KILL_SECONDS is.
const runnerStopGrace = time.Second

// runnerStopCase is one method upgrade calls through the runner. bounded says its bound is the one
// the test passes, so a test can cut it short; AgentStart's and AgentPrompt's add shellsMargin.
type runnerStopCase struct {
	name    string
	call    func(Runner, time.Duration)
	bounded bool
}

func runnerStopCases() []runnerStopCase {
	return []runnerStopCase{
		{"AgentStart", func(r Runner, b time.Duration) {
			r.AgentStart(iface.AgentStartArgs{Name: "build-x", Kind: "claude", Pane: "w1-2", Timeout: b})
		}, false},
		{"AgentPrompt", func(r Runner, b time.Duration) { r.AgentPrompt("w1-2", "go on", b) }, false},
		{"AgentWait", func(r Runner, b time.Duration) { r.AgentWait("w1-2", 60000, b) }, true},
		{"SendKeys", func(r Runner, b time.Duration) { r.SendKeys("w1-2", "y", b) }, true},
		{"AgentWaitIdle", func(r Runner, b time.Duration) { r.AgentWaitIdle("w1-2", 60000, b) }, true},
		{"SendKeysEach", func(r Runner, b time.Duration) { r.SendKeysEach("w1-2", []string{"ctrl+c", "ctrl+c"}, b) }, true},
		{"ProcessInfo", func(r Runner, b time.Duration) { r.ProcessInfo("w1-2", b) }, true},
		{"Agents", func(r Runner, b time.Duration) { _, _ = r.Agents(b) }, true},
		{"ReadPane", func(r Runner, b time.Duration) { _, _, _ = r.ReadPane("w1-2", b) }, true},
		{"Version", func(r Runner, b time.Duration) { _, _ = r.Version(b) }, true},
	}
}

// runnerStopStub puts a herdr first on PATH that logs its pid and process group, then "ready", then
// sleeps on. It logs each TERM it gets, and exits on one when obey is set; otherwise only a KILL ends
// it. It gives the log's path.
func runnerStopStub(t *testing.T, obey bool) string {
	t.Helper()
	log := filepath.Join(t.TempDir(), "log")
	onTerm := "echo TERM >> '" + log + "'"
	if obey {
		onTerm += "; exit 143"
	}
	stub(t, "herdr", "trap \""+onTerm+"\" TERM\n"+
		"echo \"pid $$\" >> '"+log+"'\n"+
		"echo \"pgid $(ps -o pgid= -p $$ | tr -d ' ')\" >> '"+log+"'\n"+
		"echo ready >> '"+log+"'\n"+
		"while :; do sleep 0.2 & wait $!; done")
	return log
}

// runnerStopLog reads the stub's log once it says ready, failing the test past startBound.
func runnerStopLog(t *testing.T, log string) string {
	t.Helper()
	for start := time.Now(); time.Since(start) < startBound; time.Sleep(pollEvery) {
		b, _ := os.ReadFile(log)
		if strings.Contains(string(b), "ready\n") {
			return string(b)
		}
	}
	t.Fatalf("the stub herdr never logged ready in %s", log)
	return ""
}

// runnerStopField gives the number the log's "<key> <n>" line holds.
func runnerStopField(t *testing.T, log, key string) int {
	t.Helper()
	for _, line := range strings.Split(log, "\n") {
		if v, ok := strings.CutPrefix(line, key+" "); ok {
			n, err := strconv.Atoi(v)
			if err != nil {
				t.Fatalf("log line %q: %v", line, err)
			}
			return n
		}
	}
	t.Fatalf("the stub's log has no %s line:\n%s", key, log)
	return 0
}

// runnerStopCancel runs c under r with Ctx set and a long bound, cancels Ctx once the stub is ready,
// and gives how long the call took from the cancel and the stub's log then.
func runnerStopCancel(t *testing.T, c runnerStopCase, r Runner, log string) (time.Duration, string) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	r.Ctx = ctx
	done := make(chan struct{})
	go func() {
		c.call(r, time.Minute)
		close(done)
	}()
	runnerStopLog(t, log)
	// start is read before the cancel: exec's WaitDelay timer starts in exec's own goroutine once Ctx
	// is done, which can run before a read taken after cancel returns, so a KILL at Grace would read
	// as a hair under it.
	start := time.Now()
	cancel()
	select {
	case <-done:
	case <-time.After(killBound):
		t.Fatalf("%s ran on %s past its Ctx's cancel", c.name, killBound)
	}
	took := time.Since(start)
	b, _ := os.ReadFile(log)
	return took, string(b)
}

// runnerStopGone fails the test unless the stub, pid, has ended.
func runnerStopGone(t *testing.T, name string, pid int) {
	t.Helper()
	if err := syscall.Kill(pid, 0); !errors.Is(err, syscall.ESRCH) {
		t.Errorf("%s: the stub herdr (pid %d) still runs after the call returned: %v", name, pid, err)
	}
}

// runnerStopGroup starts a sleep that leads a process group of its own, as upgrade's guard does, and
// gives its pid, the group's id. The test's end KILLs the whole group.
func runnerStopGroup(t *testing.T) int {
	t.Helper()
	cmd := exec.Command("sleep", sleepSecs)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		_ = cmd.Wait()
	})
	return cmd.Process.Pid
}

// If a method made its context from context.Background in place of Ctx, or its Grace sent KILL in
// place of TERM, upgrade's stop could not end a herdr call in flight, or would end it with no chance
// to clean up: each must return within Grace plus a second of Ctx's cancel, the stub having logged TERM.
func TestRunnerStopCtxTermsInFlight(t *testing.T) {
	for _, c := range runnerStopCases() {
		t.Run(c.name, func(t *testing.T) {
			log := runnerStopStub(t, true)
			took, got := runnerStopCancel(t, c, Runner{Grace: runnerStopGrace}, log)
			if took > runnerStopGrace+time.Second {
				t.Errorf("%s took %s after Ctx's cancel; want within %s", c.name, took, runnerStopGrace+time.Second)
			}
			if !strings.Contains(got, "TERM\n") {
				t.Errorf("%s: the stub got no TERM at Ctx's cancel; log:\n%s", c.name, got)
			}
			runnerStopGone(t, c.name, runnerStopField(t, got, "pid"))
		})
	}
}

// If Pgid were dropped from a start, or Grace's KILL never came, a herdr that ignores TERM would run
// on outside upgrade's guard group: with Ctx, Grace and Pgid set, the stub must be in Pgid's group,
// get TERM, and be KILLed once Grace has passed.
func TestRunnerStopPgidGraceKills(t *testing.T) {
	for _, c := range runnerStopCases() {
		t.Run(c.name, func(t *testing.T) {
			pgid := runnerStopGroup(t)
			log := runnerStopStub(t, false)
			took, got := runnerStopCancel(t, c, Runner{Pgid: pgid, Grace: runnerStopGrace}, log)
			if g := runnerStopField(t, got, "pgid"); g != pgid {
				t.Errorf("%s: the stub's process group is %d; want Pgid %d", c.name, g, pgid)
			}
			if !strings.Contains(got, "TERM\n") {
				t.Errorf("%s: the stub got no TERM at Ctx's cancel; log:\n%s", c.name, got)
			}
			if took < runnerStopGrace || took > runnerStopGrace+time.Second {
				t.Errorf("%s took %s after Ctx's cancel; want a KILL after the %s Grace, within a second of it", c.name, took, runnerStopGrace)
			}
			runnerStopGone(t, c.name, runnerStopField(t, got, "pid"))
		})
	}
}

// If a Runner with no new field set sent TERM, or one with Group lost its group of its own or let
// Grace swap the group's KILL for exec's KILL of herdr alone, the callers that set no Pgid (status,
// wait, next) would change: herdr must get no TERM, be KILLed at its bound, and under Group lead a
// group of its own.
func TestRunnerStopUnsetKillsAtBound(t *testing.T) {
	runners := map[string]Runner{"none": {}, "Group": {Group: true}, "Group+Grace": {Group: true, Grace: runnerStopGrace}}
	for name, r := range runners {
		group := r.Group
		for _, c := range runnerStopCases() {
			if !c.bounded {
				continue
			}
			t.Run(c.name+"/"+name, func(t *testing.T) {
				log := runnerStopStub(t, false)
				timed(t, c.name, func() { c.call(r, holdBound) })
				got := runnerStopLog(t, log)
				if strings.Contains(got, "TERM\n") {
					t.Errorf("%s: the stub got TERM at its bound; want a KILL alone; log:\n%s", c.name, got)
				}
				pid := runnerStopField(t, got, "pid")
				runnerStopGone(t, c.name, pid)
				if own := runnerStopField(t, got, "pgid") == pid; own != group {
					t.Errorf("%s with Group %v: the stub leads its own group = %v", c.name, group, own)
				}
			})
		}
	}
}
