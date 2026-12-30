package herdr

import (
	"syscall"
	"testing"
)

// codex runs in its caller's process group, so a harness that KILLs codex-review's group, which runs no
// clean-up, takes codex with it. A codex given a group of its own would review on alone.
func TestStartCodexStaysInTheCallersGroup(t *testing.T) {
	stub(t, "codex", "exec sleep "+sleepSecs)
	run, _, _ := codexTestStart(t, holdBound)
	t.Cleanup(func() {
		_ = syscall.Kill(run.Pid(), syscall.SIGKILL)
		run.Wait()
	})
	got, err := syscall.Getpgid(run.Pid())
	if err != nil {
		t.Fatal(err)
	}
	if want := syscall.Getpgrp(); got != want {
		t.Errorf("codex is in process group %d, want the caller's, %d", got, want)
	}
}
