package main

// The case only wait_signals_test.sh checked, moved from bash: a signal to a running swarm.sh wait.

import (
	"os/exec"
	"path/filepath"
	"slices"
	"syscall"
	"testing"
	"time"
)

// movedWaitSignalsBound is how long after the signal the wait may run on: far under the 39 s its herdr hangs.
const movedWaitSignalsBound = 15 * time.Second

// A TERM, HUP or INT, to the pid of a wait whose herdr agent wait hangs or to its process group, ends the
// wait at once with 143, 129 or 130, and ends the child herdr started. If the wait does not catch one,
// catches it and waits on, or leaves what herdr started, a case goes red. The wait starts with the signals
// at their defaults, as one this process ignores stays ignored in it.
func TestMovedWaitSignals(t *testing.T) {
	t.Parallel()
	stub := movedWaitStubFile(t)
	for _, tc := range []struct {
		name string
		sig  syscall.Signal
		code int
	}{{"TERM", syscall.SIGTERM, 143}, {"HUP", syscall.SIGHUP, 129}, {"INT", syscall.SIGINT, 130}} {
		for _, to := range []string{"pid", "group"} {
			t.Run(tc.name+" to its "+to, func(t *testing.T) {
				t.Parallel()
				f := movedWaitSetup(t, stub, movedWaitBuilder, map[string]string{
					"on/herdr agent wait": `sleep 39 & echo $! > "$R/child.new"; mv "$R/child.new" "$R/child"; wait` + "\n",
				})
				args := slices.Concat(signalsLeadVia, []string{"", "bash", watchTestSwarm(t), "wait", "a", "600000"})
				cmd := exec.Command(args[0], args[1:]...)
				cmd.Dir, cmd.SysProcAttr = f.proj, &syscall.SysProcAttr{Setpgid: true}
				cmd.Env = append(watchTestEnv(watchTestFx{root: f.root}), "HERDR_ENV=1", "HOME="+f.root+"/home", "TMPDIR="+f.root+"/tmp",
					"CLAUDE_PROJECTS_DIR="+f.root+"/projects", mainWorkflowCacheVar+"=")
				tellMust(t, cmd.Start())
				pid, done := cmd.Process.Pid, make(chan struct{})
				go func() { _ = cmd.Wait(); close(done) }()
				t.Cleanup(func() { _ = syscall.Kill(-pid, syscall.SIGKILL); <-done })
				child := watchTestPid(t, filepath.Join(f.root, "child"))
				t.Cleanup(func() { _ = syscall.Kill(child, syscall.SIGKILL) })
				target := pid
				if to == "group" {
					target = -pid
				}
				tellMust(t, syscall.Kill(target, tc.sig))
				select {
				case <-done:
				case <-time.After(movedWaitSignalsBound):
					t.Fatalf("the wait still runs %s after the signal", movedWaitSignalsBound)
				}
				if got := cmd.ProcessState.ExitCode(); got != tc.code {
					t.Errorf("the wait ended %s, want exit %d", cmd.ProcessState, tc.code)
				}
				if !watchTestGone(child) {
					t.Errorf("herdr's child %d still runs after the wait ended", child)
				}
			})
		}
	}
}
