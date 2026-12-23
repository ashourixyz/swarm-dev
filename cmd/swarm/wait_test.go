package main

import (
	"bytes"
	"context"
	"os"
	"reflect"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/herdr"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/waitagent"
)

// The wait's stall check, over stallReadsDeps: a builder with no sign but the wait's start 46 minutes
// ago stalls, ending the wait on stalled_state's two lines; a start 5 minutes ago, a pane that runs a
// test suite, or a PR updated 2 minutes ago (gh pr view under the 30 s bound) each hold it. If the wait
// read <since> or <target> from another place, dropped the gh bound or read another field for the PRs,
// a row goes red.
func TestWaitAgentStalled(t *testing.T) {
	const pr = "https://github.com/o/r/pull/7"
	const line = "stalled: working 46 min with no commit, edit, own work in the session log or PR update\nbg=0 test=0 sign=0"
	for _, tc := range []struct {
		name, prs, updated, target string
		since                      time.Duration
		ok                         bool
		gh                         []string
	}{
		{"no sign for 46 minutes", "[]", "", "w:2", 46 * time.Minute, true, nil},
		{"the wait began 5 minutes ago", "[]", "", "w:2", 5 * time.Minute, false, nil},
		{"its pane runs a test suite", "[]", "", "w:1", 46 * time.Minute, false, nil},
		{"its PR was updated 2 minutes ago", "[" + pr + "]", stallReadsTestNow.Add(-2 * time.Minute).Format(time.RFC3339), "w:2",
			46 * time.Minute, false, []string{"pr view " + pr + " --json updatedAt -q .updatedAt"}},
	} {
		s := stallReadsTestProject(t, tc.prs, "")
		s.updated = tc.updated
		c, _, errs := s.call()
		st, err := stallReadsDeps(c, s.io())
		if err != nil {
			t.Fatal(err)
		}
		w := &waitWire{c: c, stalled: st}
		w.panes.Fields.Max = 32
		got, ok := w.agentStalled("s", stallReadsTestNow.Add(-tc.since).Unix(), tc.target)
		want := ""
		if tc.ok {
			want = line
		}
		if ok != tc.ok || got != want || errs.Len() != 0 {
			t.Errorf("%s: %q, %v, stderr %q; want %q, %v", tc.name, got, ok, errs, want, tc.ok)
		}
		if !reflect.DeepEqual(s.gh, tc.gh) {
			t.Errorf("%s: gh calls %q, want %q", tc.name, s.gh, tc.gh)
		}
		for _, b := range s.bounds {
			if b <= stallReadsGHBound-5*time.Second || b > stallReadsGHBound {
				t.Errorf("%s: gh ran with %s left, want about %s", tc.name, b, stallReadsGHBound)
			}
		}
		if s.badBound != 0 {
			t.Errorf("%s: %d process-info read(s) without the %s bound", tc.name, s.badBound, stallReadsHerdrBound)
		}
	}
}

// The board's story rows are read at each stall check, as bash read them on each call, not once as the
// wait began: a PR the board gains while the wait runs, updated 2 minutes ago, holds the stall. With the
// rows read once, this goes red.
func TestWaitStallRowsFresh(t *testing.T) {
	const pr = "https://github.com/o/r/pull/7"
	s := stallReadsTestProject(t, "[]", "")
	s.updated = stallReadsTestNow.Add(-2 * time.Minute).Format(time.RFC3339)
	c, _, _ := s.call()
	st, err := stallReadsDeps(c, s.io())
	if err != nil {
		t.Fatal(err)
	}
	w := &waitWire{c: c, stalled: st}
	w.panes.Fields.Max = 32
	stallReadsTestWrite(t, s.proj+"/docs/stories/s.md", "---\nstatus: ready\nkind: code\nprs: ["+pr+"]\n---\n\n# s\n")
	if got, ok := w.agentStalled("s", stallReadsTestNow.Add(-46*time.Minute).Unix(), "w:2"); ok || len(s.gh) != 1 {
		t.Errorf("a PR opened during the wait: %q, %v, gh calls %q; want no stall, and its PR read", got, ok, s.gh)
	}
}

// The session read's claude agents --json runs in a process group of its own, so the wait's signal
// catch ends a child claude started too, not claude alone: the stub leaves a sleep holding its output.
// With the read outside a group (ClaudeAgents), the sleep outlives the cancel and this goes red.
func TestWaitSessionStateEndsClaudesChild(t *testing.T) {
	dir := t.TempDir()
	pidFile := dir + "/child.pid"
	stub := "#!/bin/sh\nsleep 30 &\necho $! > " + pidFile + "\nwait\n"
	if err := os.WriteFile(dir+"/claude", []byte(stub), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	ctx, cancel := context.WithCancel(context.Background())
	w := &waitWire{c: waitTestCall(t), runner: herdr.Runner{Group: true, Ctx: ctx}}
	go func() {
		for i := 0; i < 100; i++ {
			if _, err := os.Stat(pidFile); err == nil {
				break
			}
			time.Sleep(20 * time.Millisecond)
		}
		cancel()
	}()
	if got := w.sessionState("s"); got != "herdr" {
		t.Errorf("no recorded session: %q, want herdr", got)
	}
	data, err := os.ReadFile(pidFile)
	if err != nil {
		t.Fatal(err)
	}
	pid, _ := strconv.Atoi(strings.TrimSpace(string(data)))
	for i := 0; i < 50 && syscall.Kill(pid, 0) == nil; i++ {
		time.Sleep(20 * time.Millisecond)
	}
	if syscall.Kill(pid, 0) == nil {
		_ = syscall.Kill(pid, syscall.SIGKILL)
		t.Error("claude's child still ran after the catch ended the read")
	}
}

// A slice under waitWakeFloorMs is a pass due at once, as bash's settle never waited one; a longer one
// with no herdr socket leaves herdr agent wait its whole length. With the floor gone, the first row
// goes red.
func TestWaitWakeFloor(t *testing.T) {
	w := &waitWire{c: waitTestCall(t)}
	s := waitagent.AgentSettle{Name: "s", Target: "w:7"}
	if k, ok := w.wake(s, waitWakeFloorMs-1, 0, false); !ok || k != (waitagent.SettleWake{}) {
		t.Errorf("a %d ms slice: %+v, %v; want a pass due with no wait", waitWakeFloorMs-1, k, ok)
	}
	if k, ok := w.wake(s, waitWakeFloorMs, 0, false); ok || k.Wait != waitWakeFloorMs {
		t.Errorf("a %d ms slice with no socket: %+v, %v; want herdr agent wait for it", waitWakeFloorMs, k, ok)
	}
}

// Each variable's default when unset or empty, its value when set, and one that is no whole number
// named in the error. If a default moved or a variable were read under another name, this goes red.
func TestWaitEnvRead(t *testing.T) {
	e, err := waitEnvRead(map[string]string{waitEnvConductorSlice: ""})
	if err != nil || e != (waitEnv{stallPollMs: 60000, poll: 30 * time.Second, sliceMs: 3600000}) {
		t.Errorf("defaults: %+v, %v", e, err)
	}
	e, err = waitEnvRead(map[string]string{
		waitEnvStallPoll: "200", waitEnvConductorPoll: "10", waitEnvConductorSlice: "1000", waitEnvStarted: "1700000000",
	})
	if err != nil || e != (waitEnv{stallPollMs: 200, poll: 10 * time.Second, sliceMs: 1000, started: 1700000000}) {
		t.Errorf("set: %+v, %v", e, err)
	}
	if _, err := waitEnvRead(map[string]string{waitEnvConductorPoll: "soon"}); err == nil || !strings.Contains(err.Error(), "SWARM_CONDUCTOR_POLL is \"soon\"") {
		t.Errorf("a poll that is no number: %v", err)
	}
	if got := waitEnvReads([]string{"bg=0", "test=1", "sign=0"}); got != "SWARM_STALL_READS=bg=0 test=1 sign=0" {
		t.Errorf("the step-up's variable: %q", got)
	}
}

// Outside a herdr pane every form but --lead dies with require_herdr's line and exit 1, before any
// read; --past with --until-report says its own refusal first. With the refusal dropped from the entry,
// the first row goes red.
func TestWaitOutsideHerdr(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"s", "1000"}, "swarm: not running inside a herdr pane (HERDR_ENV != 1)\n"},
		{[]string{"--past", "abc", "s", "--until-report"}, "swarm: wait [--stall] --past <sha> <slug> waits on a builder; it takes no --until-report\n"},
	} {
		c := waitTestCall(t, tc.args...)
		if code := waitRun(c); code != 1 || c.stdout.(*bytes.Buffer).Len() != 0 || c.stderr.(*bytes.Buffer).String() != tc.want {
			t.Errorf("wait %q: exit %d, stdout %q, stderr %q; want 1 and %q", tc.args, code, c.stdout, c.stderr, tc.want)
		}
	}
}

// _wait-conductor takes <name> <ms> [<report>]: other counts, or an <ms> that is no whole number, stop
// in one line with exitUsage before any read.
func TestWaitConductorUsage(t *testing.T) {
	for _, args := range [][]string{{"conduct-e"}, {"conduct-e", "1000", "r.md", "x"}, {"conduct-e", "soon"}} {
		c := waitTestCall(t, args...)
		errs := c.stderr.(*bytes.Buffer).String
		if code := waitConductorRun(c); code != exitUsage || !strings.HasPrefix(errs(), "swarm: _wait-conductor") || strings.Count(errs(), "\n") != 1 {
			t.Errorf("_wait-conductor %q: exit %d, stderr %q; want %d and one line", args, code, errs(), exitUsage)
		}
	}
}

// A gh run under the wait's host ends when the catch's context does, though its own has no deadline:
// so a signal kills the gh in flight. If waitHost dropped the catch, this goes red.
func TestWaitHostEndsWithTheCatch(t *testing.T) {
	stop, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	cancel()
	waitHost{host: waitTestHost{done: done}, stop: stop}.Run(context.Background(), "pr", "list")
	if err := <-done; err == nil {
		t.Error("the run's context was not ended by the catch's")
	}
}

// waitTestHost is gh that waits for its context's end and gives its error.
type waitTestHost struct{ done chan error }

func (h waitTestHost) Run(ctx context.Context, _ ...string) iface.GhResult {
	select {
	case <-ctx.Done():
		h.done <- ctx.Err()
	case <-time.After(5 * time.Second):
		h.done <- nil
	}
	return iface.GhResult{}
}

// waitTestCall is a call of the wait's entries over an empty project's frame, with no HERDR_ENV.
func waitTestCall(t *testing.T, args ...string) *call {
	t.Helper()
	p := t.TempDir()
	return &call{args: args, stdin: strings.NewReader(""), stdout: &bytes.Buffer{}, stderr: &bytes.Buffer{}, store: store.Files{}, frame: frame{
		project: p, board: p + "/docs", eventsLog: p + "/.swarm/events.tsv", agentsLog: p + "/.swarm/agents.tsv",
		claudeProjects: p + "/projects", agentNameMax: "32", builderRoles: "code docs chore",
		settings: []setting{{key: stallMinutesKey, value: "45"}},
		env:      map[string]string{frameEnvPaneDir: p + "/.swarm/panes", frameEnvStateDir: p + "/.swarm/state"},
	}}
}
