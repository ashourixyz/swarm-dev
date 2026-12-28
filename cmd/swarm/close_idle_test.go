package main

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/idleclose"
)

// closeIdleStub is herdr, claude and gh on PATH: each logs its call to calls beside it; herdr's agent
// list prints herdr-list, claude's agents --json prints claude-list, and every other call fails.
const closeIdleStub = `#!/usr/bin/env bash
d="$(dirname "$0")"
me="$(basename "$0")"
echo "${me} $*" >> "$d/calls"
case "${me} $1 $2" in
  "herdr agent list") cat "$d/herdr-list" ;;
  "claude agents --json") cat "$d/claude-list" ;;
  *) exit 1 ;;
esac
`

// closeIdleSwarm is a bin/swarm.sh whose `_conduct-epic` reads every conductor as epic e's.
const closeIdleSwarm = `#!/usr/bin/env bash
case "$1" in
  _conduct-epic) echo e ;;
  *) exit 9 ;;
esac
`

// closeIdleDead is a pid no process holds: past every system's pid limit, within kill(2)'s.
const closeIdleDead = "2147483647"

// The Claude Code lists a case gives for agents.tsv's sid-1: idle, busy, or no longer listed.
const (
	closeIdleIdle = `[{"sessionId":"sid-1","status":"idle"}]`
	closeIdleBusy = `[{"sessionId":"sid-1","status":"busy"}]`
	closeIdleGone = `[]`
)

// closeIdleStillBusy is the line for conduct-e left open busy at its limit.
const closeIdleStillBusy = "conduct-e left open: it was still busy 0s after the merge that landed its Finish PR exited; close it with swarm.sh close conduct-e once it is done"

// closeIdleEnded is a session log line whose turn has ended, with no task live.
const closeIdleEnded = `{"type":"assistant","message":{"content":[{"type":"text","text":"x"}],"stop_reason":"end_turn"}}` + "\n"

// closeIdleOldTask is a session log whose turn has ended with a background task live that is no swarm.sh
// wait, launched, as a launch with no timestamp reads, longer than stall_minutes ago.
const closeIdleOldTask = `{"type":"assistant","message":{"content":[{"type":"tool_use","id":"u1","name":"Bash","input":{"command":"make test","run_in_background":true}}]}}` + "\n" +
	`{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"u1","content":"x"}]},"toolUseResult":{"backgroundTaskId":"b1"}}` + "\n" + closeIdleEnded

// closeIdleHerdr is herdr's list with review-a-done at status in w:r and conduct-e idle in w:c.
func closeIdleHerdr(status string) string {
	return `{"result":{"agents":[{"name":"review-a-done","pane_id":"w:r","agent_status":"` + status + `"},` +
		`{"name":"conduct-e","pane_id":"w:c","agent_status":"idle"}]}}`
}

// closeIdleRig is one waiter's project, stubs and fake Closers, which log each call to closed.
type closeIdleRig struct {
	t                  *testing.T
	project, bin, home string
	closed             []string
	stdout, stderr     bytes.Buffer
}

func newCloseIdleRig(t *testing.T, claude string) *closeIdleRig {
	t.Helper()
	r := &closeIdleRig{t: t, project: t.TempDir(), bin: t.TempDir(), home: bridgeStub(t, closeIdleSwarm)}
	r.write(".swarm/agents.tsv", "2026-11-01T00:00:00Z\treview\treview-a\tclaude\tm\ta\tsid-1\n"+
		"2026-11-01T00:00:00Z\tconduct\tconduct-e\tclaude\tm\te\tsid-1\n")
	r.write(".swarm/state/a", "w:r review-a-done\nw:c conductor\n")
	for _, name := range []string{"herdr", "claude", "gh"} {
		closeIdleMust(t, os.WriteFile(filepath.Join(r.bin, name), []byte(closeIdleStub), 0o755))
	}
	closeIdleMust(t, os.WriteFile(filepath.Join(r.bin, "herdr-list"), []byte(closeIdleHerdr("idle")), 0o644))
	closeIdleMust(t, os.WriteFile(filepath.Join(r.bin, "claude-list"), []byte(claude), 0o644))
	t.Setenv("PATH", r.bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	return r
}

// closeIdleMust stops the test on a setup step's error.
func closeIdleMust(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func (r *closeIdleRig) write(rel, text string) {
	r.t.Helper()
	p := filepath.Join(r.project, rel)
	closeIdleMust(r.t, os.MkdirAll(filepath.Dir(p), 0o755))
	closeIdleMust(r.t, os.WriteFile(p, []byte(text), 0o644))
}

// env is the frame binary_run hands over for this project, in a herdr pane when herdr is set, with
// the waiter's limits at 0 so one poll decides.
func (r *closeIdleRig) env(herdr bool) []string {
	swarm := filepath.Join(r.project, ".swarm")
	env := slices.DeleteFunc(handoff(), func(kv string) bool {
		return strings.HasPrefix(kv, "SWARMDEV_HOME=") || strings.HasPrefix(kv, "SWARMDEV_PROJECT=") ||
			strings.HasPrefix(kv, "SWARMDEV_STATE_DIR=") || strings.HasPrefix(kv, "SWARMDEV_AGENTS_LOG=") ||
			strings.HasPrefix(kv, "SWARMDEV_EVENTS_LOG=") || strings.HasPrefix(kv, "SWARMDEV_CLAUDE_PROJECTS=")
	})
	env = append(env, "SWARMDEV_HOME="+r.home, "SWARMDEV_PROJECT="+r.project,
		"SWARMDEV_STATE_DIR="+filepath.Join(swarm, "state"), "SWARMDEV_AGENTS_LOG="+filepath.Join(swarm, "agents.tsv"),
		"SWARMDEV_EVENTS_LOG="+filepath.Join(swarm, "events.tsv"), "SWARMDEV_CLAUDE_PROJECTS="+filepath.Join(r.project, "claude"),
		"SWARMDEV_CLOSE_IDLE_SECONDS=0", "SWARMDEV_CLOSE_CMD_SECONDS=0", "SWARMDEV_CLOSE_IDLE_POLL=0",
		"SWARMDEV_CLOSING_DIR="+filepath.Join(swarm, "closing"))
	if herdr {
		env = append(env, "HERDR_ENV=1")
	}
	return env
}

// run waits on args with the fake Closers, and fails the test on a gh call: the waiter makes none.
func (r *closeIdleRig) run(herdr bool, args ...string) int {
	r.t.Helper()
	c := &call{stdin: strings.NewReader(""), stdout: &r.stdout, stderr: &r.stderr, frame: readFrame(r.env(herdr)), store: store.Files{}}
	code := runCloseWhenIdle(c, args, idleclose.Closers{
		Shut: func(name string) bool { r.closed = append(r.closed, "shut "+name); return true },
		ClosePane: func(pane, who string) (idleclose.PaneEnd, error) {
			r.closed = append(r.closed, "close-pane "+pane+" "+who)
			return idleclose.PaneClosed, nil
		},
	})
	if strings.Contains(r.calls(), "gh ") {
		r.t.Errorf("the waiter ran gh: %q", r.calls())
	}
	return code
}

func (r *closeIdleRig) calls() string {
	got, _ := os.ReadFile(filepath.Join(r.bin, "calls"))
	return string(got)
}

// events is the outcome of each close-when-idle line in events.tsv.
func (r *closeIdleRig) events() []string {
	got, _ := os.ReadFile(filepath.Join(r.project, ".swarm", "events.tsv"))
	var out []string
	for line := range strings.SplitSeq(strings.TrimSuffix(string(got), "\n"), "\n") {
		if f := strings.Split(line, "\t"); len(f) == 5 && f[1] == closeIdleEvent {
			out = append(out, f[2]+" "+strings.SplitN(f[4], " ~~ ", 2)[0])
		}
	}
	return out
}

func (r *closeIdleRig) pidFile(name string) bool {
	_, err := os.Stat(filepath.Join(r.project, ".swarm", "closing", name+".pid"))
	return err == nil
}

// A retired review pane whose session reads idle is closed, and the waiter's pid file goes only when
// it holds the waiter's own (idleclose's Start wrote the pid of the swarm.sh that execs into it): if the
// waiter compares it with its parent's pid, or closes nothing, this goes red.
func TestCloseIdleClosesRetiredPane(t *testing.T) {
	for _, c := range []struct {
		pid  int
		gone bool
	}{{os.Getpid(), true}, {os.Getppid(), false}, {1, false}} {
		r := newCloseIdleRig(t, closeIdleIdle)
		r.write(".swarm/closing/review-a.pid", strconv.Itoa(c.pid)+"\n")
		if code := r.run(true, "review-a", "w:r", closeIdleDead); code != 0 {
			t.Fatalf("pid file %d: exit %d, stderr %q", c.pid, code, r.stderr.String())
		}
		if !slices.Equal(r.closed, []string{"close-pane w:r review-a-done"}) {
			t.Errorf("pid file %d: closed %q, want w:r as review-a-done", c.pid, r.closed)
		}
		if got := r.events(); !slices.Equal(got, []string{"review-a closed (pane w:r)"}) {
			t.Errorf("pid file %d: events %q", c.pid, got)
		}
		if r.pidFile("review-a") == c.gone {
			t.Errorf("pid file holding %d (its own %d): removed %v, want %v", c.pid, os.Getpid(), !r.pidFile("review-a"), c.gone)
		}
		if r.stdout.String() != "read idle\n" {
			t.Errorf("pid file %d: the log says %q", c.pid, r.stdout.String())
		}
	}
}

// An idle conductor closes only once ReportCollected finds a close of it at or after its report,
// which boardstate's ConductorReport puts at .swarm/conduct-<the _conduct-epic arm's epic>.report.md:
// if the collected read is false, or looks elsewhere, this goes red.
func TestCloseIdleConductorWaitsForCollect(t *testing.T) {
	reported := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		events string
		closed []string
		want   string
	}{
		{"", nil, "conduct-e left open: its report was still not collected 0s after the merge that landed its Finish PR exited; collect it, and its close closes it"},
		{"2026-11-30T09:00:00Z\tclose\tconduct-e\t-\tok\n", nil, "conduct-e left open: its report was still not collected 0s after the merge that landed its Finish PR exited; collect it, and its close closes it"},
		{"2026-12-01T09:00:00Z\tclose\tconduct-e\t-\trefused\n", []string{"shut conduct-e"}, "conduct-e closed (pane w:c)"},
	} {
		r := newCloseIdleRig(t, closeIdleIdle)
		r.write(".swarm/conduct-e.report.md", "the report\n")
		closeIdleMust(t, os.Chtimes(filepath.Join(r.project, ".swarm", "conduct-e.report.md"), reported, reported))
		r.write(".swarm/events.tsv", c.events)
		if code := r.run(true, "conduct-e", "w:c", closeIdleDead); code != 0 {
			t.Fatalf("events %q: exit %d, stderr %q", c.events, code, r.stderr.String())
		}
		if !slices.Equal(r.closed, c.closed) {
			t.Errorf("events %q: closed %q, want %q", c.events, r.closed, c.closed)
		}
		if got := r.events(); !slices.Equal(got, []string{c.want}) {
			t.Errorf("events %q: close-when-idle lines %q, want %q", c.events, got, c.want)
		}
	}
}

// A session Claude Code reads busy keeps the pane open whatever herdr says, herdr idle here: if the
// waiter reads herdr first, or closes a busy agent, this goes red.
func TestCloseIdleBusySessionClosesNothing(t *testing.T) {
	r := newCloseIdleRig(t, closeIdleBusy)
	r.write(".swarm/closing/review-a.pid", strconv.Itoa(os.Getpid())+"\n")
	if code := r.run(true, "review-a", "w:r", closeIdleDead); code != 0 {
		t.Fatalf("exit %d, stderr %q", code, r.stderr.String())
	}
	if len(r.closed) != 0 {
		t.Errorf("closed %q for a busy session", r.closed)
	}
	want := "review-a left open: it was still busy 0s after the command that retired it exited; close its pane w:r with swarm.sh tidy --yes once it is done"
	if got := r.events(); !slices.Equal(got, []string{want}) {
		t.Errorf("events %q, want %q", got, want)
	}
	if strings.Contains(r.calls(), "herdr ") {
		t.Errorf("herdr was read for a session Claude Code answers for: %q", r.calls())
	}
}

// A session Claude Code no longer lists leaves herdr to answer under the retired name in this
// project's pane: idle closes, working is left open. If herdr's status read gives no agent, or reads
// another agent's, this goes red.
func TestCloseIdleHerdrAnswersForAGoneSession(t *testing.T) {
	for _, c := range []struct {
		status string
		closed []string
		want   string
	}{
		{"idle", []string{"close-pane w:r review-a-done"}, "review-a closed (pane w:r)"},
		{"working", nil, "review-a left open: it was still working 0s after the command that retired it exited; close its pane w:r with swarm.sh tidy --yes once it is done"},
	} {
		r := newCloseIdleRig(t, closeIdleGone)
		closeIdleMust(t, os.WriteFile(filepath.Join(r.bin, "herdr-list"), []byte(closeIdleHerdr(c.status)), 0o644))
		if code := r.run(true, "review-a", "w:r", closeIdleDead); code != 0 {
			t.Fatalf("herdr %s: exit %d, stderr %q", c.status, code, r.stderr.String())
		}
		if !slices.Equal(r.closed, c.closed) || !slices.Equal(r.events(), []string{c.want}) {
			t.Errorf("herdr %s: closed %q, events %q; want %q, %q", c.status, r.closed, r.events(), c.closed, c.want)
		}
		if r.stdout.String() != "read herdr:"+c.status+"\n" {
			t.Errorf("herdr %s: the log says %q", c.status, r.stdout.String())
		}
	}
}

// A collected conductor whose session reads busy closes once herdr reads it idle in its pane and its
// session's log shows its turn ended (between_turns); with no log, or a background task live however old,
// which a close would kill, it stays busy. If the between read takes the wrong status or pane, or no log,
// or lets an old task through as a tell's does, this goes red.
func TestCloseIdleConductorBetweenTurns(t *testing.T) {
	for _, c := range []struct {
		log    string
		closed []string
		want   string
	}{
		{closeIdleEnded, []string{"shut conduct-e"}, "conduct-e closed (pane w:c)"},
		{closeIdleOldTask, nil, closeIdleStillBusy},
		{"", nil, closeIdleStillBusy},
	} {
		r := newCloseIdleRig(t, closeIdleBusy)
		r.write(".swarm/conduct-e.report.md", "the report\n")
		r.write(".swarm/events.tsv", "2099-01-01T00:00:00Z\tclose\tconduct-e\t-\tok\n")
		if c.log != "" {
			r.write("claude/proj/sid-1.jsonl", c.log)
		}
		if code := r.run(true, "conduct-e", "w:c", closeIdleDead); code != 0 {
			t.Fatalf("log %q: exit %d, stderr %q", c.log, code, r.stderr.String())
		}
		if !slices.Equal(r.closed, c.closed) || !slices.Equal(r.events(), []string{c.want}) {
			t.Errorf("log %q: closed %q, events %q; want %q, %q", c.log, r.closed, r.events(), c.closed, c.want)
		}
	}
}

// Outside a herdr pane it dies as require_herdr does, and with no pid on the usage line,
// each reading nothing and leaving the pid file: if either check goes, this goes red.
func TestCloseIdleRefusals(t *testing.T) {
	for _, c := range []struct {
		herdr bool
		args  []string
		want  string
	}{
		{false, []string{"review-a", "w:r", closeIdleDead}, "swarm: not running inside a herdr pane (HERDR_ENV != 1)\n"},
		{true, []string{"review-a", "w:r"}, "swarm: usage: swarm.sh _close-when-idle <name> <pane> <pid>\n"},
	} {
		r := newCloseIdleRig(t, closeIdleIdle)
		r.write(".swarm/closing/review-a.pid", strconv.Itoa(os.Getpid())+"\n")
		if code := r.run(c.herdr, c.args...); code != 1 || r.stderr.String() != c.want {
			t.Errorf("%q in herdr %v: exit %d, stderr %q; want 1, %q", c.args, c.herdr, code, r.stderr.String(), c.want)
		}
		if r.calls() != "" || len(r.closed) != 0 || !r.pidFile("review-a") {
			t.Errorf("%q in herdr %v: ran %q, closed %q, or removed the pid file", c.args, c.herdr, r.calls(), r.closed)
		}
	}
}
