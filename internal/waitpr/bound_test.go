package waitpr

import (
	"context"
	"io"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// boundSlack is how long past its bound a cut call may take to return on a loaded machine.
const boundSlack = 2 * time.Second

// boundBlocking gives ChecksDeps whose CIGate blocks until the context it was given ends, then
// signals ended and returns 3, as a mode whose read was cut ends in error.
func boundBlocking() (ChecksDeps, <-chan struct{}) {
	ended := make(chan struct{})
	d, _ := checksFake(newChecksStore(), checksReply{})
	d.CIGate = func(ctx context.Context, _ ChecksGate, _ io.Writer) int {
		<-ctx.Done()
		close(ended)
		return 3
	}
	return d, ended
}

// boundEnded fails t unless ended closes within boundSlack: the context the call ran under ended.
func boundEnded(t *testing.T, what string, ended <-chan struct{}) {
	t.Helper()
	select {
	case <-ended:
	case <-time.After(boundSlack):
		t.Errorf("%s: the call's context did not end at the time left", what)
	}
}

// boundTook fails t unless took is at least want and under want plus boundSlack.
func boundTook(t *testing.T, what string, took, want time.Duration) {
	t.Helper()
	if took < want-50*time.Millisecond || took >= want+boundSlack {
		t.Errorf("%s: returned after %v, want %v", what, took, want)
	}
}

// A CIGate that blocks until its context ends is cut at the time left, 142, for the check read and
// the GraphQL pass alike, and the context it was handed is the one that ends.
func TestBoundCutsAtTheTimeLeft(t *testing.T) {
	const left = 1500 * time.Millisecond
	d, ended := boundBlocking()
	start := time.Now()
	got := d.Checks(ChecksCall{Repo: "o/r", Head: checksTestH, Left: left})
	boundTook(t, "check read", time.Since(start), left)
	if got.Code != BoundCut {
		t.Errorf("check read: exit %d, want %d", got.Code, BoundCut)
	}
	boundEnded(t, "check read", ended)

	d, ended = boundBlocking()
	start = time.Now()
	pass := d.GraphQL(ChecksCall{Repo: "o/r", N: "7", Head: checksTestH, Left: left})
	boundTook(t, "GraphQL pass", time.Since(start), left)
	if pass.Code != BoundCut || pass.Verdict != ChecksNoVerdict {
		t.Errorf("GraphQL pass: %+v, want code %d and no verdict", pass, BoundCut)
	}
	boundEnded(t, "GraphQL pass", ended)
}

// A call at 0.4 s left gets within's floor, a second.
func TestBoundFloor(t *testing.T) {
	d, ended := boundBlocking()
	start := time.Now()
	got := d.Checks(ChecksCall{Repo: "o/r", Head: checksTestH, Left: 400 * time.Millisecond})
	boundTook(t, "0.4 s left", time.Since(start), boundFloor)
	if got.Code != BoundCut {
		t.Errorf("0.4 s left: exit %d, want %d", got.Code, BoundCut)
	}
	boundEnded(t, "0.4 s left", ended)
}

// boundHungHost is a CodeHost whose every run hangs until its context ends, as a gh that never
// answers does, then signals ended and reports the run cut short.
type boundHungHost struct{ ended chan struct{} }

func (h boundHungHost) Run(ctx context.Context, _ ...string) iface.GhResult {
	<-ctx.Done()
	close(h.ended)
	return iface.GhResult{Exit: -1, CutShort: true}
}

// A hung gh run through the wrapped host is cut at the time left too, though the mode ran it under a
// context of its own that never ends, as a ci_gate mode with no Context does.
func TestBoundCutsAHungGhRun(t *testing.T) {
	const left = 1500 * time.Millisecond
	host := boundHungHost{ended: make(chan struct{})}
	d, _ := checksFake(newChecksStore(), checksReply{})
	d.Host = host
	d.CIGate = func(_ context.Context, run ChecksGate, _ io.Writer) int {
		run.Host.Run(context.Background(), "api", "repos/o/r/commits/x/check-runs")
		return 3
	}
	start := time.Now()
	got := d.Checks(ChecksCall{Repo: "o/r", Head: checksTestH, Left: left})
	boundTook(t, "hung gh", time.Since(start), left)
	if got.Code != BoundCut {
		t.Errorf("hung gh: exit %d, want %d", got.Code, BoundCut)
	}
	boundEnded(t, "hung gh", host.ended)
}

// A call that returns in time gives its own exit and output, and the wait's own context ending (a
// stop) cuts it as the time left does.
func TestBoundReturnsInTimeAndOnAStop(t *testing.T) {
	out, code := boundRun(context.Background(), time.Second, func(_ context.Context, w io.Writer) int {
		_, _ = io.WriteString(w, "x\n")
		return 2
	})
	if out != "x\n" || code != 2 {
		t.Errorf("in time: got %q, %d, want \"x\\n\", 2", out, code)
	}
	stop, cancel := context.WithCancel(context.Background())
	cancel()
	d, ended := boundBlocking()
	d.Context = stop
	start := time.Now()
	if got := d.Checks(ChecksCall{Repo: "o/r", Head: checksTestH, Left: time.Hour}); got.Code != BoundCut {
		t.Errorf("stopped: exit %d, want %d", got.Code, BoundCut)
	}
	if took := time.Since(start); took >= boundSlack {
		t.Errorf("stopped: returned after %v, want at once", took)
	}
	boundEnded(t, "stopped", ended)
}
