package leadwait

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"
)

// notifyTestEnds are the ways a poll ends, each with the run's exit code and stdout.
var notifyTestEnds = []struct {
	name string
	set  func(*leadwaitTestRig)
	code int
	out  string
}{
	{"nothing new", func(*leadwaitTestRig) {}, 1, "timeout: nothing new in 1 min, exit: swarm.sh wait --lead\n"},
	{"a line", func(g *leadwaitTestRig) {
		g.deps.Fold = func(string, bool) bool {
			g.calls = append(g.calls, "fold")
			g.out.WriteString("merge: x\n")
			return true
		}
	}, 0, "merge: x\n"},
	{"a failed queue", func(g *leadwaitTestRig) {
		g.deps.Queue = func(int64) (string, int) { g.calls = append(g.calls, "queue"); return "", 3 }
	}, 3, "wait-failed: exit 3, exit: swarm.sh wait --lead\n"},
	{"a need: line", func(g *leadwaitTestRig) {
		g.setting.Drive = ""
		g.deps.Tick = func(bool) int { g.out.WriteString("need: x\n"); return DriveNeed }
	}, 0, "need: x\n"},
}

// If poll ran Notify before the fold, twice, or behind the poll's line or its failed queue, which end the run, the
// last news of a run would never be shown: this goes red.
func TestNotifyOncePerPoll(t *testing.T) {
	for _, c := range notifyTestEnds {
		t.Run(c.name, func(t *testing.T) {
			g := leadwaitTestNew(t)
			g.setting.Timeout = "40000" // polls at 0 and 30 s, and a last one with no time left
			c.set(g)
			if code := g.run(); code != c.code {
				t.Errorf("code = %d, want %d", code, c.code)
			}
			g.wantOut(c.out)
			var steps []string
			for _, call := range g.calls {
				for _, name := range []string{"queue", "fold", "notify"} {
					if strings.HasPrefix(call, name) {
						steps = append(steps, name)
					}
				}
			}
			want := map[string][]string{
				"nothing new":    {"queue", "fold", "notify", "queue", "fold", "notify", "queue", "fold"},
				"a failed queue": {"queue", "notify"},
			}[c.name]
			if want == nil {
				want = []string{"queue", "fold", "notify"}
			}
			if !slices.Equal(steps, want) {
				t.Errorf("steps %q, want %q", steps, want)
			}
		})
	}
}

// A notification that is slow and fails changes no line and no exit, and its word is one warning. If its error ended
// the run or reached stdout, this goes red.
func TestNotifyFailureChangesNothing(t *testing.T) {
	for _, c := range notifyTestEnds {
		t.Run(c.name, func(t *testing.T) {
			g := leadwaitTestNew(t)
			g.setting.Timeout = "20000"
			c.set(g)
			g.deps.Notify = func(context.Context, time.Duration) error {
				g.now = g.now.Add(25 * time.Second) // its reads' bound and its post's
				return errors.New("not shown")
			}
			if code := g.run(); code != c.code {
				t.Errorf("code = %d, want %d", code, c.code)
			}
			g.wantOut(c.out)
			if got := g.err.String(); got != "warning: wait --lead: not shown\n" {
				t.Errorf("stderr %q, want one warning", got)
			}
		})
	}
}

// Its reads get 20 s, less when the timeout is nearer, and no step runs with no time left. If the bound were always
// 20 s, a short wait would end long after its timeout: this goes red.
func TestNotifyBound(t *testing.T) {
	for timeout, want := range map[string][]time.Duration{
		"0":     nil,
		"5000":  {5 * time.Second},
		"45000": {20 * time.Second, 15 * time.Second},
	} {
		g := leadwaitTestNew(t)
		g.setting.Timeout = timeout
		var got []time.Duration
		g.deps.Notify = func(_ context.Context, bound time.Duration) error { got = append(got, bound); return nil }
		g.run()
		if !slices.Equal(got, want) {
			t.Errorf("timeout %s ms: bounds %v, want %v", timeout, got, want)
		}
	}
}

// A signal while the notification runs ends it, and the run exits as ever once it has ended, with no warning. If the
// signal waited for the step, as do lets a step end, this hangs on ctx: red.
func TestNotifySignal(t *testing.T) {
	for _, c := range notifyTestEnds {
		t.Run(c.name, func(t *testing.T) {
			g := leadwaitTestNew(t)
			g.setting.Timeout = "60000"
			c.set(g)
			ended := false
			g.deps.Notify = func(ctx context.Context, _ time.Duration) error {
				g.sig <- SigTERM
				select {
				case <-ctx.Done():
				case <-time.After(10 * time.Second):
					t.Error("the signal did not end the notification")
				}
				ended = true
				return ctx.Err()
			}
			code, out := 143, "wait-failed: exit 143, exit: swarm.sh wait --lead\n"
			if c.name == "a line" || c.name == "a need: line" { // the run has said why it ends
				code, out = c.code, c.out
			}
			if got := g.run(); got != code {
				t.Errorf("code = %d, want %d", got, code)
			}
			g.wantOut(out)
			if !ended || g.err.Len() > 0 {
				t.Errorf("the notification ended before the run: %v; stderr %q, want nothing", ended, g.err.String())
			}
		})
	}
}

// If a signal before the notification did not skip it, a run told to end would read on: this goes red.
func TestNotifySkippedBySignal(t *testing.T) {
	for _, c := range notifyTestEnds {
		g := leadwaitTestNew(t)
		g.setting.Timeout = "60000"
		c.set(g)
		fold, queue := g.deps.Fold, g.deps.Queue
		g.deps.Fold = func(l string, q bool) bool { g.sig <- SigTERM; return fold(l, q) }
		if c.name == "a failed queue" {
			g.deps.Queue = func(at int64) (string, int) { g.sig <- SigTERM; return queue(at) }
		}
		g.run()
		if g.count("notify") != 0 {
			t.Errorf("%s: calls %q, want no notify after the signal", c.name, g.calls)
		}
	}
}
