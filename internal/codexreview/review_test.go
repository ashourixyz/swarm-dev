package codexreview

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// reviewTestCodex is a codex that has already exited when StartCodex returns: it writes log as its output,
// or with unreadable makes its log a folder, which no read can take, and exits with code.
type reviewTestCodex struct {
	t          *testing.T
	log        string
	unreadable bool
	code       int
	args       [][]string
}

func (f *reviewTestCodex) StartCodex(s iface.CodexStart) (iface.CodexRun, error) {
	f.args = append(f.args, s.Args)
	var err error
	if f.unreadable {
		err = os.Mkdir(s.Log, 0o700)
	} else {
		err = os.WriteFile(s.Log, []byte(f.log), 0o600)
	}
	if err != nil {
		f.t.Fatal(err)
	}
	return reviewTestExited{code: f.code}, nil
}

// reviewTestExited is a run that has exited and been reaped.
type reviewTestExited struct{ code int }

func (r reviewTestExited) Pid() int     { return 1 }
func (r reviewTestExited) Exited() bool { return true }
func (r reviewTestExited) Wait() int    { return r.code }

// reviewTestRun runs Review for base main with no story, codex's log as f writes it, and gives its end
// and the events it logged.
func reviewTestRun(t *testing.T, f *reviewTestCodex) (ReviewEnd, []string) {
	t.Helper()
	var events []string
	d := ReviewDeps{Store: store.Files{}, Codex: f,
		Fields: func(agent, story string) string { return "slug=b1 role=code" },
		Event: func(command, target, outcome string, _ ...string) {
			events = append(events, command+" "+target+" "+outcome)
		},
		Now: time.Now, Sleep: func(context.Context, time.Duration) {}, Out: io.Discard, Err: io.Discard}
	in := ReviewInput{Base: "main", Agent: "b1", Minutes: 10, Tmp: t.TempDir(), Project: t.TempDir()}
	return Review(context.Background(), d, in), events
}

// TestReviewFindings checks codex-review's own event fields for a run codex reviewed: findings= counts
// the finding lines its log holds, 0 for a clean round, and is empty (event_fields writes it as -, not
// counted and never clean) for a log it cannot read. With no SWARM_STORY the agent's slug= is left out.
// codex gets exec review, the safe settings and --base origin/main.
func TestReviewFindings(t *testing.T) {
	two := "Review comment:\n- [P1] the retry never runs — bin/a.sh:12\n  why it matters\n  - [P2] a stale comment — bin/a.sh:3\n"
	for _, c := range []struct {
		name     string
		fake     reviewTestCodex
		findings string
	}{
		{"two findings", reviewTestCodex{log: two}, "findings=2"},
		{"none", reviewTestCodex{log: "Review comment:\nNo findings.\n"}, "findings=0"},
		{"unreadable log", reviewTestCodex{unreadable: true}, "findings="},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := c.fake
			f.t = t
			end, events := reviewTestRun(t, &f)
			want := ReviewEnd{Fields: []string{"role=code", "codex=reviewed", c.findings}}
			if !slices.Equal(end.Fields, want.Fields) || end.Message != "" || end.Die || end.Exit != 0 {
				t.Errorf("Review ended %+v, want %+v", end, want)
			}
			if len(events) != 0 {
				t.Errorf("Review logged %q, want no line", events)
			}
			args := []string{"exec", "review", "-c", `approval_policy="never"`, "-c", `sandbox_mode="read-only"`, "-c",
				`web_search="disabled"`, "--base", "origin/main"}
			if len(f.args) != 1 || !slices.Equal(f.args[0], args) {
				t.Errorf("codex ran with %q, want once with %q", f.args, args)
			}
		})
	}
}

// TestReviewRemovesItsFolder checks that the run's folder, which holds codex's log, is gone once Review
// returns, as codex_cleanup removed it.
func TestReviewRemovesItsFolder(t *testing.T) {
	f := &reviewTestCodex{t: t, log: "No findings.\n"}
	var events []string
	tmp := t.TempDir()
	d := ReviewDeps{Store: store.Files{}, Codex: f, Fields: func(string, string) string { return "" },
		Event: func(command, target, outcome string, _ ...string) { events = append(events, command) },
		Now:   time.Now, Sleep: func(context.Context, time.Duration) {}, Out: io.Discard, Err: io.Discard}
	Review(context.Background(), d, ReviewInput{Base: "main", Minutes: 10, Tmp: tmp, Project: t.TempDir()})
	if left, _ := filepath.Glob(filepath.Join(tmp, "*")); len(left) != 0 {
		t.Errorf("Review left %q in its TMPDIR, want nothing", left)
	}
}
