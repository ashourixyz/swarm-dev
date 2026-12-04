package main

import "testing"

// If _ci-gate needed the frame, CI's board-only gate, which runs it with no project, would stop at
// the frame's exit 2 and never reach ci_gate's registry: this goes red. The arguments name no mode,
// so no mode runs, whichever modes are registered.
func TestCIGateRunsWithoutTheFrame(t *testing.T) {
	r := runFixture(t, []string{"PATH=/usr/bin"}, "", "_ci-gate")
	want := "error ci_gate takes <mode> <owner/repo> [<arg>...]\n"
	if r.code != 3 || r.stdout != want || r.stderr != "" || len(r.writes) != 0 {
		t.Errorf("_ci-gate with no frame: code %d, stdout %q, stderr %q, wrote %q; want 3, %q, nothing, no file",
			r.code, r.stdout, r.stderr, r.writes, want)
	}
}
