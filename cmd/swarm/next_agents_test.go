package main

// These tests cover next's reads of its agents in process (next.go): each agent's pane, status and epic,
// the stop its turn ended on, claude's listing and whether it is between turns, on next_arms_test.go's
// report fixture, whose herdr stub logs its calls. The wire's plugin root holds no swarm.sh, so a read
// that started bash would fail.

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/agentnames"
)

// nextAgentsPidEnv names the file the claude stub writes its pid to, and marks TestNextAgentsSignal's child.
const nextAgentsPidEnv = "NEXT_AGENTS_PID"

// nextAgentsClaude is the claude stub: it logs its call and prints claude.json, sleeping in its place while
// claude.sleep is there, and fails with none.
const nextAgentsClaude = `#!/bin/sh
echo "claude $*" >> "$NEXT_ARMS_ROOT/herdr.log"
[ -z "$NEXT_AGENTS_PID" ] || echo $$ > "$NEXT_AGENTS_PID"
[ ! -e "$NEXT_ARMS_ROOT/claude.sleep" ] || exec sleep "$NEXT_ARMS_GH_SLEEP"
cat "$NEXT_ARMS_ROOT/claude.json" 2>/dev/null
`

// nextAgentsEnded is a session log whose turn ended with no task live, and nextAgentsBad one whose
// ended turn follows a line no reader takes.
const (
	nextAgentsEnded = `{"type":"assistant","message":{"role":"assistant","model":"claude-opus-5-5","stop_reason":"end_turn","content":[{"type":"text","text":"Waiting."}]}}` + "\n"
	nextAgentsBad   = `{"type":"user","message":"taskId"}` + "\n" + nextAgentsEnded
)

// nextAgentsWire is a next run on the report fixture, its deadline seconds away ("" for _step's, which
// has none). What it says on stderr goes to errs.
func nextAgentsWire(t *testing.T, seconds string, errs io.Writer) (nextArmsFx, []string, string, *nextWire) {
	t.Helper()
	fx, names, long, agents := nextArmsReportFx(t)
	nextArmsWrite(t, fx.root+"/bin/claude", nextAgentsClaude)
	if err := os.Chmod(fx.root+"/bin/claude", 0o755); err != nil {
		t.Fatal(err)
	}
	nextArmsAgentsFile(t, fx, agents...)
	nextArmsRun(t, fx, "cp", fx.root+"/held-agents.json", fx.root+"/agents.json")
	for name, v := range map[string]string{"PATH": fx.root + "/bin:" + os.Getenv("PATH"), "NEXT_ARMS_ROOT": fx.root,
		"NEXT_ARMS_GH_SLEEP": strconv.Itoa(nextArmsGhSleep), nextEnvHerdr: nextHerdrOn, nextEnvSeconds: seconds, nextEnvTmp: fx.root} {
		t.Setenv(name, v)
	}
	c := &call{stdin: strings.NewReader(""), stdout: io.Discard, stderr: errs, store: store.Files{},
		frame: frame{home: fx.root + "/no-home", project: fx.proj, board: fx.proj + "/docs", agentNameMax: "32",
			env: statusArmsFrameEnv(fx), agentsLog: fx.proj + "/.swarm/agents.tsv", eventsLog: fx.proj + "/.swarm/events.tsv",
			claudeProjects: fx.root + "/projects"}}
	w, err := newNextWire(c, nextMode{snap: true})
	if err != nil {
		t.Fatal(err)
	}
	if seconds != "" {
		w.startWindow(false)
	}
	t.Cleanup(func() { w.close(false) })
	return fx, names, long, w
}

// nextAgentsSkipped is the names in w's skip file.
func nextAgentsSkipped(t *testing.T, w *nextWire) string {
	t.Helper()
	b, err := os.ReadFile(w.window.SkipFile)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	return string(b)
}

// If next loses an agent's pane or status, gives another project's agent a pane, reads its status as no
// agent holding the name, or maps a conductor's name (an epic's, the backlog's or a cut one) to the wrong
// epic, reads herdr's list more than once, or reads any of it when herdr gave no list, this goes red.
func TestNextAgentsFields(t *testing.T) {
	fx, names, long, w := nextAgentsWire(t, "120", io.Discard)
	for i, want := range [][4]string{{"w:p1", "idle", "idle", "e1"}, {"w:p2", "done", "done", "e2"}, {"w:p3", "working", "working", nextFrontBacklog},
		{"w:p4", "idle", "idle", long}, {"", "", "working", "other"}, {"", "", "", "none"}} {
		n := names[i]
		got := [4]string{w.agentField(n, agentnames.FieldPane, false), w.agentField(n, agentnames.FieldStatus, false),
			w.agentField(n, agentnames.FieldStatus, true), w.conductEpic(n)}
		if got != want {
			t.Errorf("%s: pane, status, any status and epic %q; want %q", n, got, want)
		}
	}
	if got := w.conductEpic(""); got != "" {
		t.Errorf("no name's epic %q; want none", got)
	}
	if calls := nextArmsHerdrCalls(t, fx); !slices.Equal(calls, []string{"agent list"}) {
		t.Errorf("herdr calls %q; want one agent list", calls)
	}
	w = &nextWire{c: w.c, base: w.base, agentsDone: true}
	if got := w.agentField(names[0], agentnames.FieldStatus, true); got != "" {
		t.Errorf("with no list, a status %q; want none", got)
	}
}

// If next loses a stop kind, reads a stop on a working agent, reads a pane twice, reads claude before
// the pane, loses a line of its listing or takes a failed claude read for a listing, with a report's
// deadline or without one, this goes red.
func TestNextAgentsStop(t *testing.T) {
	for _, seconds := range []string{"120", ""} {
		fx, names, _, w := nextAgentsWire(t, seconds, io.Discard)
		listing := "[\n\n{\"sessionId\":\"s\"}]"
		nextArmsWrite(t, fx.root+"/claude.json", listing+"\n\n")
		var got []string
		for i, pane := range []string{"w:p1", "w:p2", "w:p3"} {
			got = append(got, w.stop(names[i], pane))
			if l, err := w.claudeAgents(); err != nil || l != listing {
				t.Errorf("seconds %q: claude's listing %q, %v; want %q", seconds, l, err, listing)
			}
		}
		if want := []string{"api-error", "model-error", ""}; !slices.Equal(got, want) {
			t.Errorf("seconds %q: stops %q; want %q", seconds, got, want)
		}
		read := func(p string) string { return "agent read " + p + " --source recent-unwrapped" }
		want := []string{"agent list", read("w:p1"), "claude agents --json", read("w:p2"), "claude agents --json", read("w:p3"), "claude agents --json"}
		if calls := nextArmsHerdrCalls(t, fx); !slices.Equal(calls, want) {
			t.Errorf("seconds %q: calls %q; want %q", seconds, calls, want)
		}
		if err := os.Remove(fx.root + "/claude.json"); err != nil {
			t.Fatal(err)
		}
		w.stop(names[0], "w:p1")
		if _, err := w.claudeAgents(); err == nil {
			t.Errorf("seconds %q: a failed claude read gave no error", seconds)
		}
		if n, err := w.cuts(); err != nil || n != 0 {
			t.Errorf("seconds %q: cuts %d, %v; want 0, as no read was cut", seconds, n, err)
		}
	}
}

// If a claude read is not cut at the report's deadline, or a pane, claude or between read due past it
// still runs, or one of them is not named in the skip file, so conduct_ready's cut check reads no change
// and starts a conductor beside one whose stop it never saw, this goes red. A between read of a working
// agent asks nothing, and is not named.
func TestNextAgentsDeadline(t *testing.T) {
	fx, names, _, w := nextAgentsWire(t, "120", io.Discard)
	nextArmsWrite(t, fx.root+"/claude.sleep", "")
	w.agentList() // read before the deadline moves up, so a slow machine does not cut it
	w.window.End = strconv.FormatFloat(float64(time.Now().Add(3*time.Second).UnixMilli())/1000, 'f', 3, 64)
	began := time.Now()
	w.stop(names[0], "w:p1")
	if took := time.Since(began); took >= nextArmsGhSleep*time.Second {
		t.Errorf("the stop read took %v, past claude's sleep: it was not cut", took)
	}
	if n, err := w.cuts(); err != nil || n == 0 || !strings.HasSuffix(nextAgentsSkipped(t, w), "claude agents\n") {
		t.Errorf("cuts %d, %v, skip file %q; want claude agents named", n, err, nextAgentsSkipped(t, w))
	}
	if err := os.Remove(w.window.SkipFile); err != nil {
		t.Fatal(err)
	}
	calls := len(nextArmsHerdrCalls(t, fx))
	if k := w.stop(names[0], "w:p1"); k != "" {
		t.Errorf("a stop read past the deadline gave %q", k)
	}
	if w.between(names[1]) || w.between(names[2]) {
		t.Error("a between read past the deadline was true")
	}
	if got, want := nextAgentsSkipped(t, w), "herdr agent read\nclaude agents\nbetween_turns conduct-e2\n"; got != want {
		t.Errorf("skip file %q; want %q", got, want)
	}
	if n, err := w.cuts(); err != nil || n != 3 {
		t.Errorf("cuts %d, %v; want 3", n, err)
	}
	if got := nextArmsHerdrCalls(t, fx); len(got) != calls {
		t.Errorf("past the deadline, the reads ran %q; want none", got[calls:])
	}
}

// If between reads a turn as over while herdr has the agent working or its log shows none ended, misses
// the session herdr names for the pane or agents.tsv's when it names none, or drops the line on stderr
// for a log it cannot read, this goes red.
func TestNextAgentsBetween(t *testing.T) {
	for _, c := range []struct {
		name, log, stderr string
		agent             int
		want              bool
	}{
		{"an ended turn", nextAgentsEnded, "", 0, true},
		{"herdr working", nextAgentsEnded, "", 2, false},
		{"no turn ended", "{}\n", "", 0, false},
		{"a line it cannot read", nextAgentsBad, "swarm: _bg-running --between: ", 0, false},
	} {
		var errs bytes.Buffer
		fx, names, _, w := nextAgentsWire(t, "120", &errs)
		nextArmsWrite(t, fx.proj+"/.swarm/agents.tsv", "2026-12-01\tconduct\t"+names[c.agent]+"\tclaude\topus\thigh\tsess-c\n")
		nextArmsWrite(t, fx.root+"/projects/p/sess-c.jsonl", c.log)
		if got := w.between(names[c.agent]); got != c.want {
			t.Errorf("%s: between %v; want %v", c.name, got, c.want)
		}
		if got := errs.String(); (c.stderr == "") != (got == "") || !strings.HasPrefix(got, c.stderr) {
			t.Errorf("%s: stderr %q; want %q first", c.name, got, c.stderr)
		}
		nextArmsWrite(t, fx.root+"/agents.json",
			`{"result":{"agents":[{"name":"`+names[c.agent]+`","agent_status":"idle","pane_id":"w:p1","agent_session":{"value":"sess-h"}}]}}`)
		w = &nextWire{c: w.c, base: w.base, herdrEnv: true}
		if w.between(names[0]) {
			t.Errorf("%s: with herdr naming a session with no log, between is true", c.name)
		}
		w.close(false)
	}
}

// If a stop read of a run with no signal catch of its own ran outside one's context, or a call that has
// one (status) read outside it, a herdr in a process group of its own would outlive the signal: this goes
// red. A context that has ended lets no read start.
func TestNextAgentsStopUnderItsContext(t *testing.T) {
	fx, names, _, w := nextAgentsWire(t, "120", io.Discard)
	w.agentList()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	w.c.ctx = ctx
	if k := w.stop(names[0], "w:p1"); k != "" {
		t.Errorf("a stop read under an ended context gave %q", k)
	}
	if calls := nextArmsHerdrCalls(t, fx); !slices.Equal(calls, []string{"agent list"}) {
		t.Errorf("calls %q; want no read under an ended context", calls)
	}
}

// If a TERM to a next that waits on a stop's read left that read running, as its process group never gets
// the signal, or next did not exit 143, this goes red: this test is its own child, which waits on a claude
// that sleeps.
func TestNextAgentsSignal(t *testing.T) {
	if os.Getenv(nextAgentsPidEnv) != "" {
		fx, names, _, w := nextAgentsWire(t, "", io.Discard)
		nextArmsWrite(t, fx.root+"/claude.sleep", "")
		w.stop(names[0], "w:p1")
		t.Fatal("the stop read ended with no signal")
	}
	pid := t.TempDir() + "/claude.pid"
	child := exec.Command(os.Args[0], "-test.run=^TestNextAgentsSignal$")
	child.Env = append(os.Environ(), nextAgentsPidEnv+"="+pid, "TMPDIR="+t.TempDir())
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}
	for end := time.Now().Add(60 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		if b, err := os.ReadFile(pid); err == nil && len(b) > 0 {
			break
		}
	}
	_ = child.Process.Signal(syscall.SIGTERM)
	_ = child.Wait()
	if code := child.ProcessState.ExitCode(); code != 143 {
		t.Errorf("the run exited %d on a TERM; want 143", code)
	}
	leadRenameTestGone(t, pid)
}
