package main

import (
	"bytes"
	"os"
	"reflect"
	"testing"
)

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

// If the wiring handed the modes the call's stdout as their stderr, or no stderr, main's warnings
// would land in its answer or nowhere: this goes red. It also fails when the store or the streams
// are swapped.
func TestCIGateDepsCarryTheCallsStreams(t *testing.T) {
	var stdout, stderr bytes.Buffer
	st := &recordingStore{}
	d := ciGateDeps(&call{stdout: &stdout, stderr: &stderr, store: st})
	if d.Stdout != &stdout || d.Stderr != &stderr || d.Store != st {
		t.Errorf("ciGateDeps gave Stdout %p, Stderr %p, Store %p; want the call's %p, %p, %p",
			d.Stdout, d.Stderr, d.Store, &stdout, &stderr, st)
	}
	if d.Getenv == nil || d.Now == nil || d.Sleep == nil {
		t.Errorf("ciGateDeps left Getenv, Now or Sleep unset: %v, %v, %v", d.Getenv != nil, d.Now != nil, d.Sleep != nil)
	}
	// A poll cache lock holds the pid. With 0, which the store never calls alive, every other reader
	// would release the lock as a dead reader's and read gh for itself.
	if d.Pid != os.Getpid() {
		t.Errorf("ciGateDeps gave Pid %d; want this process's, %d", d.Pid, os.Getpid())
	}
	// queued and stop would get nil, or a stand-in that catches nothing, in place of signals.go's.
	if !sameFunc(d.StopContext, stopContext) || !sameFunc(d.IgnoreStops, ignoreStops) {
		t.Errorf("ciGateDeps gave StopContext %p and IgnoreStops %p; want signals.go's stopContext and ignoreStops",
			d.StopContext, d.IgnoreStops)
	}
}

// sameFunc reports whether got is the top-level function want, as a func value cannot be compared
// with ==. A nil got is never want.
func sameFunc(got, want any) bool {
	g := reflect.ValueOf(got)
	return !g.IsNil() && g.Pointer() == reflect.ValueOf(want).Pointer()
}
