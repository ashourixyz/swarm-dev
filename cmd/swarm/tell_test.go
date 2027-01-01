package main

// The tell entry's tests. Most run the Go entry alone, over a stub swarm.sh whose arms log
// their calls; TestTellQueuedGoesPastAHungTask runs swarm.sh's tell, through a copy of the plugin.

import (
	"bytes"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/tell"
	"github.com/redscaresu/swarm-dev/internal/tells"
)

// tellTestHerdr is herdr: it lists b1 (or the name in name) in pane w:9 (or pane) with the status in
// status, or the list in list, or none with nolist; reads the pane from screen; refuses a prompt while
// live reads blocked, as herdr does before sending any input, and logs the rest to keys.log; logs each
// report-agent to reports.log. With moved, every list past the first lists b1 in pane w:8, another
// project's. With hang-list holding N it hangs on every list past the Nth, with
// slow-list holding S it answers each list S seconds late, and with hang-read, hang-report or
// hang-prompt it hangs on each pane read, report or prompt.
const tellTestHerdr = `#!/bin/sh
F="${0%/bin/herdr}"
case "$1 $2" in
  "agent list") echo x >> "$F/lists"
    if [ -f "$F/hang-list" ] && [ "$(wc -l < "$F/lists")" -gt "$(cat "$F/hang-list")" ]; then exec sleep 60; fi
    if [ -f "$F/slow-list" ]; then sleep "$(cat "$F/slow-list")"; fi
    if [ -f "$F/nolist" ]; then echo '{"result":{"agents":[]}}'; exit 0; fi
    if [ -f "$F/list" ]; then cat "$F/list"; exit 0; fi
    if [ -f "$F/moved" ] && [ "$(wc -l < "$F/lists")" -gt 1 ]; then
      printf '{"result":{"agents":[{"name":"b1","agent_status":"idle","pane_id":"w:8"}]}}\n'; exit 0; fi
    printf '{"result":{"agents":[{"name":"%s","agent_status":"%s","pane_id":"%s"}]}}\n' \
      "$(cat "$F/name" 2>/dev/null || echo b1)" "$(cat "$F/status")" "$(cat "$F/pane" 2>/dev/null || echo w:9)" ;;
  "agent get") printf '{"result":{"agent":{"agent_status":"%s"}}}\n' "$(cat "$F/status")" ;;
  "agent read") if [ -f "$F/hang-read" ]; then exec sleep 60; fi; cat "$F/screen" ;;
  "agent prompt") if [ -f "$F/hang-prompt" ]; then exec sleep 60; fi
    if [ "$(cat "$F/live")" = blocked ]; then echo '{"error":{"code":"agent_blocked","message":"agent is blocked"}}' >&2; exit 1; fi
    echo "$*" >> "$F/keys.log"; echo '{"result":{"agent":{"agent_status":"working"}}}' ;;
  "agent send-keys"|"pane send-keys"|"pane send-text"|"pane run") echo "$*" >> "$F/keys.log" ;;
  "pane report-agent") echo "$*" >> "$F/reports.log"; if [ -f "$F/hang-report" ]; then exec sleep 60; fi ;;
  *) exit 1 ;;
esac
`

// tellCase is one tell: what Claude Code (session: its status for b1's session sb, "" for none on
// record, "fail" for a claude that fails) and herdr (status, and live at the prompt) read, the pane's
// screen (a tests/fixtures/panes file), and setup, run on the fixture before the tell.
type tellCase struct {
	session, status, live, screen string
	setup                         func(t *testing.T, f tellFx)
}

// tellTestClaude is claude on PATH: --version prints a version a start accepts, agents --json prints the file
// CLAUDE_STUB_AGENTS names, or [] when it is unset, and fails when there is no such file. Any other call exits
// 1 and names itself. The list's shape is a real claude's: cwd, kind, name, pid, sessionId, startedAt, status.
const tellTestClaude = `#!/bin/sh
case "$*" in
  --version) printf '%s\n' "${CLAUDE_STUB_VERSION:-2.1.296 (Claude Code)}" ;;
  "agents --json") if [ -n "${CLAUDE_STUB_AGENTS:-}" ]; then cat "$CLAUDE_STUB_AGENTS"; else echo '[]'; fi ;;
  *) echo "claude stub: unexpected call: $*" >&2; exit 1 ;;
esac
`

// tellFx is one tell's fixture: root holds the stubs and herdr's files, proj the project.
type tellFx struct {
	root, proj string
}

// tellRepo is this checkout's root, two folders up from cmd/swarm.
func tellRepo(t *testing.T) string {
	t.Helper()
	wd, err := os.Getwd()
	tellMust(t, err)
	return filepath.Dir(filepath.Dir(wd))
}

// tellMust stops the test on a setup step's error.
func tellMust(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// tellWrite writes body to path, making its folder.
func tellWrite(t *testing.T, path, body string) {
	t.Helper()
	tellMust(t, os.MkdirAll(filepath.Dir(path), 0o755))
	tellMust(t, os.WriteFile(path, []byte(body), 0o644))
}

// tellFirstRun runs the new stub at path once with no argument, which each of this file's stubs refuses
// before it logs anything. macOS checks a new script on its first run, for seconds on a busy machine: here,
// that is no part of the time a tell takes.
func tellFirstRun(t *testing.T, path string) {
	t.Helper()
	err := exec.Command(path).Run()
	if exit := (*exec.ExitError)(nil); !errors.As(err, &exit) {
		t.Fatalf("%s with no argument did not refuse: its run ended %v", path, err)
	}
}

// tellSetup makes a fresh fixture for tc under root: herdr and claude on PATH, a git project whose tab
// records give b1 pane w:9, b1's agents.tsv line and resume command, and the message.
func tellSetup(t *testing.T, root string, tc tellCase) tellFx {
	t.Helper()
	f := tellFx{root: root, proj: filepath.Join(root, "proj")}
	tellMust(t, os.RemoveAll(f.proj))
	for _, n := range []string{"lists", "keys.log", "reports.log", "nolist", "list", "moved", "name", "pane", "hang-list", "slow-list", "hang-read", "hang-report"} {
		_ = os.Remove(filepath.Join(root, n))
	}
	tellMust(t, os.MkdirAll(filepath.Join(root, "bin"), 0o755))
	writeExecutable(t, filepath.Join(root, "bin", "herdr"), tellTestHerdr)
	writeExecutable(t, filepath.Join(root, "bin", "claude"), tellTestClaude)
	tellFirstRun(t, filepath.Join(root, "bin", "herdr"))
	tellFirstRun(t, filepath.Join(root, "bin", "claude"))
	tellWrite(t, filepath.Join(root, "status"), tc.status+"\n")
	live := tc.live
	if live == "" {
		live = tc.status
	}
	tellWrite(t, filepath.Join(root, "live"), live+"\n")
	screen := tc.screen
	if screen == "" {
		screen = "empty-box.txt"
	}
	text, err := os.ReadFile(filepath.Join(tellRepo(t), "tests", "fixtures", "panes", screen))
	tellMust(t, err)
	tellWrite(t, filepath.Join(root, "screen"), string(text))
	tellWrite(t, filepath.Join(root, "claude.json"), `[{"sessionId": "sb", "status": "`+tc.session+`", "waitingFor": "dialog open"}]`+"\n")
	if tc.session == "fail" {
		_ = os.Remove(filepath.Join(root, "claude.json"))
	}
	tellWrite(t, filepath.Join(f.proj, ".claude", "swarm", "config"), "")
	for _, d := range []string{"docs/epics", "docs/stories", ".swarm/state"} {
		tellMust(t, os.MkdirAll(filepath.Join(f.proj, d), 0o755))
	}
	git := exec.Command("git", "-C", f.proj, "init", "-q")
	if out, err := git.CombinedOutput(); err != nil {
		t.Fatalf("git init: %v: %s", err, out)
	}
	tellWrite(t, filepath.Join(f.proj, ".swarm", "state", "b1"), "w:9 b1\n")
	sid := "sb"
	if tc.session == "" {
		sid = "-"
	}
	tellWrite(t, filepath.Join(f.proj, ".swarm", "agents.tsv"), "2026-10-27\tcode\tb1\tclaude\topus\thigh\t"+sid+"\n")
	// resume_file's shape, which restart.Session reads in process.
	resume := filepath.Join(root, "claude-config", "swarm-dev", "resume")
	tellWrite(t, filepath.Join(resume, "sb.argv"), "python3\n-I\n"+resume+"/sb.py\nclaude\n--resume\nsb\n")
	tellWrite(t, filepath.Join(root, "msg"), "carry on with the brief\n")
	tellMust(t, os.MkdirAll(filepath.Join(root, "home"), 0o755))
	if tc.setup != nil {
		tc.setup(t, f)
	}
	return f
}

// tellEnv is the environment a tell runs in: herdr and claude first on PATH, this test binary as the
// swarm binary, inside a herdr pane, the note's wake a second; none of the pane's SWARM_PROJECT,
// HERDR_PANE_ID, SWARM_TELL_QUEUED or frame. extra comes last.
func tellEnv(root string, extra ...string) []string {
	env := slices.DeleteFunc(os.Environ(), func(kv string) bool {
		name, _, _ := strings.Cut(kv, "=")
		return strings.HasPrefix(name, "SWARMDEV_") && name != "SWARMDEV_BIN" ||
			slices.Contains([]string{"SWARM_PROJECT", "HERDR_PANE_ID", "SWARM_TELL_QUEUED", "PATH", "HOME", "HERDR_ENV"}, name)
	})
	env = append(env, "PATH="+filepath.Join(root, "bin")+string(os.PathListSeparator)+os.Getenv("PATH"),
		"HOME="+filepath.Join(root, "home"), "CLAUDE_CONFIG_DIR="+filepath.Join(root, "claude-config"),
		"CLAUDE_PROJECTS_DIR="+filepath.Join(root, "claude-config", "projects"),
		"CLAUDE_STUB_AGENTS="+filepath.Join(root, "claude.json"), "HERDR_ENV=1",
		"SWARMDEV_BIN="+os.Args[0], runMainEnv+"=1", tellWakeVar+"=1")
	return append(env, extra...)
}

// tellDone is one tell's end: its exit code, what it printed, and its events.tsv line's
// outcome and fields, its version field cut.
type tellDone struct {
	code           int
	stdout, stderr string
	logged         string
}

var tellVersion = regexp.MustCompile(`( ~~)? version=\S+$`)

// tellPlugin is a copy of this checkout's plugin, whose bash files a test may change without touching
// the checkout's.
func tellPlugin(t *testing.T) string {
	t.Helper()
	repo, home := tellRepo(t), t.TempDir()
	for _, d := range []string{"bin", ".claude-plugin"} {
		cp := exec.Command("cp", "-R", filepath.Join(repo, d), home+"/")
		if out, err := cp.CombinedOutput(); err != nil {
			t.Fatalf("cp %s: %v: %s", d, err, out)
		}
	}
	lists, err := os.ReadFile(filepath.Join(repo, "internal", "agentenv", "lists.txt"))
	tellMust(t, err)
	tellWrite(t, filepath.Join(home, "internal", "agentenv", "lists.txt"), string(lists))
	return home
}

// tellTestSwarm is a bin/swarm.sh whose arms log their calls to arms beside the test's herdr, and
// answer as a review in round 2 with no ladder rung.
// With slow-later, the two arms a tell starts detached log their call a second late. Each of those two
// writes its folder and process group to started first.
const tellTestSwarm = `#!/usr/bin/env bash
F="${TELL_TEST_ROOT:?}"
case "$1" in _tell-queue-check|_note-wake) echo "$(pwd -P) $(ps -o pgid= -p $$ | tr -d ' ')" > "$F/started"; if [[ -f "$F/slow-later" ]]; then sleep 1; fi ;; esac
echo "$*" >> "$F/arms"
case "$1" in
  _review-round) echo 2 ;;
  _step-up) exit 1 ;;
  _findings-goal|_tell-queue-check|_note-wake) ;;
  *) exit 9 ;;
esac
`

// tellArms is the arms the stub swarm.sh was asked for, one call a line, once one matching want has
// come (a detached start's), 10 s at most.
func tellArms(t *testing.T, f tellFx, want *regexp.Regexp) string {
	t.Helper()
	var data []byte
	for range 50 {
		data, _ = os.ReadFile(filepath.Join(f.root, "arms"))
		if want == nil || want.Match(data) {
			break
		}
		time.Sleep(200 * time.Millisecond)
	}
	return string(data)
}

// tellConductor makes conduct-e the agent herdr lists idle in pane w:9, a conductor of this project's
// with no session on record, so its state is herdr's.
func tellConductor(t *testing.T, f tellFx) {
	t.Helper()
	tellConductorAs(t, f, "idle")
}

// tellConductorAs is tellConductor with herdr's status for conduct-e: working has its state read its
// pane for an API stop.
func tellConductorAs(t *testing.T, f tellFx, status string) {
	t.Helper()
	tellWrite(t, filepath.Join(f.root, "list"), `{"result":{"agents":[{"name":"conduct-e","agent_status":"`+status+`","pane_id":"w:9"}]}}`+"\n")
	tellWrite(t, filepath.Join(f.proj, ".swarm", "state", "conduct-e"), "w:9 conduct-e\n")
}

// tellLaterBound is how long tellRunMain waits for what a tell started to end: far past a stub arm's
// run on a loaded machine.
const tellLaterBound = time.Minute

// tellRunMain runs this test binary as the command with args in env, and gives its end and how long it
// took. It returns only once every process the run started has ended, its detached _tell-queue-check
// or _note-wake too, which write in the test's temp folder: one still writing as t.TempDir's cleanup
// removes that folder fails the test with "directory not empty". Each of them inherits the pipe's write
// end, so the read ends when the last one does.
func tellRunMain(t *testing.T, env []string, args ...string) (tellDone, time.Duration) {
	t.Helper()
	held, hold, err := os.Pipe()
	tellMust(t, err)
	defer func() { _ = held.Close() }()
	var stdout, stderr bytes.Buffer
	cmd := exec.Command(os.Args[0], args...)
	cmd.Env, cmd.Stdout, cmd.Stderr, cmd.ExtraFiles = env, &stdout, &stderr, []*os.File{hold}
	start := time.Now()
	err = cmd.Run()
	took := time.Since(start)
	_ = hold.Close()
	if exit := (*exec.ExitError)(nil); err != nil && !errors.As(err, &exit) {
		t.Fatalf("running %s: %v", os.Args[0], err)
	}
	tellMust(t, held.SetReadDeadline(time.Now().Add(tellLaterBound)))
	if _, err := io.Copy(io.Discard, held); err != nil {
		t.Errorf("a process %q started still runs %s after it ended: %v", args, tellLaterBound, err)
	}
	return tellDone{code: cmd.ProcessState.ExitCode(), stdout: stdout.String(), stderr: stderr.String()}, took
}

// tellRunGo runs the Go entry with args in a frame of f's project over the stub swarm.sh, settings
// cfg (key=value) and extra variables, and gives its end and how long it
// took. What the tell started detached has ended too (tellRunMain).
func tellRunGo(t *testing.T, f tellFx, cfg, extra []string, args ...string) (tellDone, time.Duration) {
	t.Helper()
	home := bridgeStub(t, tellTestSwarm)
	tellFirstRun(t, filepath.Join(home, "bin", "swarm.sh"))
	s := filepath.Join(f.proj, ".swarm")
	env := append(tellEnv(f.root), "TELL_TEST_ROOT="+f.root, envHome+"="+home, envProject+"="+f.proj,
		envBoard+"="+filepath.Join(f.proj, "docs"), envDispatched+"=1",
		frameEnvAgentsLog+"="+filepath.Join(s, "agents.tsv"), frameEnvEventsLog+"="+filepath.Join(s, "events.tsv"),
		frameEnvClaudeProjects+"="+filepath.Join(f.root, "claude-config", "projects"), frameEnvAgentNameMax+"=32",
		frameEnvStateDir+"="+filepath.Join(s, "state"), frameEnvPaneDir+"="+filepath.Join(s, "panes"),
		frameEnvRetiredLog+"="+filepath.Join(s, "retired.tsv"),
		frameEnvResumeDir+"="+filepath.Join(f.root, "claude-config", "swarm-dev", "resume"),
		frameEnvPromptTimeoutMs+"=60000", frameEnvSettleReads+"=12")
	for _, kv := range cfg {
		env = append(env, envCfgPrefix+kv)
	}
	// tellEnv gives HERDR_ENV=1: the last value wins, so a run is in a pane unless extra blanks it.
	d, took := tellRunMain(t, append(env, extra...), args...)
	log, _ := os.ReadFile(filepath.Join(s, "events.tsv"))
	for l := range strings.Lines(string(log)) {
		if c := strings.Split(strings.TrimSpace(l), "\t"); len(c) == 5 && strings.HasPrefix(c[1], args[0]) {
			d.logged = tellVersion.ReplaceAllString(c[4], "")
		}
	}
	return d, took
}

// tellWaitFixture is a test-only entry, `tell-wait-fixture <secs> <slug> <kind> <file>`: the tell with its
// herdr calls bound to <secs>, as a conductor's note is told (conductorNoteTell).
const tellWaitFixture = "tell-wait-fixture"

func init() {
	register(tellWaitFixture, entry{needsFrame: true, fixture: true, run: func(c *call) int {
		secs, err := strconv.Atoi(c.args[0])
		if err != nil {
			return c.die(exitUsage, err.Error())
		}
		return (&tellWire{c: c, wait: time.Duration(secs) * time.Second}).run(c.args[1:])
	}})
}

// If tell runs with no HERDR_ENV, or refuses with it, this goes red.
func TestTellNeedsHerdrEnv(t *testing.T) {
	t.Parallel()
	f := tellSetup(t, t.TempDir(), tellCase{session: "idle", status: "idle"})
	msg := filepath.Join(f.root, "msg")
	d, _ := tellRunGo(t, f, nil, []string{"HERDR_ENV="}, "tell", "b1", "nudge", msg)
	want := tellDone{code: 1, stderr: "swarm: " + tellNoHerdr + "\n", logged: tellNoHerdr}
	if d != want {
		t.Errorf("tell with no HERDR_ENV ended %+v, want %+v", d, want)
	}
	d, _ = tellRunGo(t, f, nil, nil, "tell", "b1", "nudge", msg)
	if d.code != 0 || d.stdout != "told b1\n" {
		t.Errorf("tell with HERDR_ENV=1 ended %+v, want it told b1", d)
	}
}

// A tell of a name over 32 characters reaches the agent herdr holds under its first 32: if tell stops
// cutting the name, herdr lists no such agent and this goes red.
func TestTellNamePastTheCut(t *testing.T) {
	t.Parallel()
	const name, cut = "a-story-with-a-slug-past-herdrs-cut", "a-story-with-a-slug-past-herdrs-"
	f := tellSetup(t, t.TempDir(), tellCase{session: "idle", status: "idle"})
	tellWrite(t, filepath.Join(f.root, "list"), `{"result":{"agents":[{"name":"`+cut+`","agent_status":"idle","pane_id":"w:9"}]}}`+"\n")
	tellMust(t, os.Remove(filepath.Join(f.proj, ".swarm", "state", "b1")))
	tellWrite(t, filepath.Join(f.proj, ".swarm", "state", name), "w:9 "+name+"\n")
	tellWrite(t, filepath.Join(f.proj, ".swarm", "agents.tsv"), "2026-10-27\tcode\t"+cut+"\tclaude\topus\thigh\tsb\n")
	d, _ := tellRunGo(t, f, nil, nil, "tell", name, "nudge", filepath.Join(f.root, "msg"))
	keys, _ := os.ReadFile(filepath.Join(f.root, "keys.log"))
	if d.code != 0 || !strings.HasPrefix(d.stdout, "told ") || !strings.Contains(string(keys), "agent prompt w:9") {
		t.Errorf("tell %s ended %+v with herdr's keys %q; want it told, prompting w:9", name, d, keys)
	}
}

// If tellWire's wait stops bounding tell's list read, the state read's list or its pane read, or the
// list's bound with no wait is not TELL_LIST_WAIT, a case goes red.
func TestTellWaitCutsTheNote(t *testing.T) {
	// status is herdr's for conduct-e, idle when empty: working has the state read its pane.
	cases := []struct {
		name, hang, slow, wait string // wait "" runs tell itself
		extra                  []string
		want, status           string
		least, most            time.Duration
	}{
		{name: "a list that hangs fails the tell at 1 s", hang: "hang-list=0", wait: "1",
			want: "tell: conduct-e was not told: herdr could not list its agents; tell it again", least: time.Second, most: 4 * time.Second},
		// These two need tell's own list read answered inside the bound first, which a loaded machine may
		// not give in 1 s, so their bound is 2 s.
		{name: "a list for the state that hangs is cut at the bound each time, and the note lands unwoken", hang: "hang-list=1",
			wait: "2", want: "noted conduct-e", least: 4 * time.Second, most: 12 * time.Second},
		{name: "a pane read that hangs is cut at the bound each time, and the note lands unwoken", hang: "hang-read=",
			wait: "2", want: "noted conduct-e", status: "working", least: 4 * time.Second, most: 14 * time.Second},
		{name: "with no wait the list waits TELL_LIST_WAIT, not SWARM_NOTE_HERDR_WAIT", slow: "2",
			extra: []string{"SWARM_NOTE_HERDR_WAIT=1"}, want: "noted conduct-e, and prompted it to read its inbox now",
			least: 2 * time.Second, most: 20 * time.Second},
		{name: "the same list with a wait of 1 fails the tell", slow: "2", wait: "1",
			want: "tell: conduct-e was not told: herdr could not list its agents; tell it again", least: time.Second, most: 4 * time.Second},
		// herdr's own bound on a prompt is 5 s, so a wake prompt past the 2 s here was not cut at it.
		{name: "a wake prompt that hangs is cut at the bound, and the note lands unwoken", hang: "hang-prompt=",
			wait: "2", want: "noted conduct-e\nwarning: conduct-e was not prompted to read its inbox; it reads it after its wait",
			least: 2 * time.Second, most: 4900 * time.Millisecond},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f := tellSetup(t, t.TempDir(), tellCase{session: "idle", status: "idle"})
			tellConductor(t, f)
			if tc.status != "" {
				tellConductorAs(t, f, tc.status)
			}
			if k, v, ok := strings.Cut(tc.hang, "="); ok {
				tellWrite(t, filepath.Join(f.root, k), v+"\n")
			}
			if tc.slow != "" {
				tellWrite(t, filepath.Join(f.root, "slow-list"), tc.slow+"\n")
			}
			tellWrite(t, filepath.Join(f.root, "note"), "a note\n")
			args := []string{"tell"}
			if tc.wait != "" {
				args = []string{tellWaitFixture, tc.wait}
			}
			args = append(args, "conduct-e", "note", filepath.Join(f.root, "note"))
			d, took := tellRunGo(t, f, nil, tc.extra, args...)
			got := strings.TrimSpace(d.stdout + strings.TrimPrefix(d.stderr, "swarm: "))
			if got != tc.want || took < tc.least || took > tc.most {
				t.Errorf("the note ended %q after %s, want %q in %s to %s (%+v)", got, took, tc.want, tc.least, tc.most, d)
			}
			prompts, _ := os.ReadFile(filepath.Join(f.root, "keys.log"))
			if woke := strings.Contains(tc.want, ", and prompted it"); woke != strings.Contains(string(prompts), "agent prompt w:9") {
				t.Errorf("herdr's keys %q, want a wake prompt: %v", prompts, woke)
			}
		})
	}
}

// A note whose write fails, here on a folder at the inbox's path, ends the tell with exit 1, says the
// conductor was not noted and prints no noted line. If tell takes the failed write for a note, this goes red.
func TestTellSaysANoteDidNotLand(t *testing.T) {
	t.Parallel()
	f := tellSetup(t, t.TempDir(), tellCase{session: "idle", status: "idle"})
	tellConductor(t, f)
	tellMust(t, os.MkdirAll(filepath.Join(f.proj, ".swarm", "inbox", "conduct-e.md"), 0o755))
	note := filepath.Join(f.root, "note")
	tellWrite(t, note, "start s2\n")
	d, _ := tellRunGo(t, f, nil, nil, "tell", "conduct-e", "note", note)
	if d.code != 1 || d.stdout != "" || !strings.Contains(d.stderr, "tell: conduct-e was not noted: ") {
		t.Errorf("the note ended %+v, want exit 1, no noted line and why on stderr", d)
	}
}

// tellNoteFile is the path a refusal says the lead has the note's text in.
var tellNoteFile = regexp.MustCompile(`; the lead has the note's text, in (\S+), so do not send it again`)

// A note to a conductor that has retired, that no agent is, whose session ended or that has written its
// report exits 1, and the lead has its whole text at the path the refusal names, and no inbox is made. With
// the inbox's folder not there to write in, the refusal says the sender still has it. If a refusal drops
// its hand-off, its row goes red.
func TestTellHandsARefusedNoteToTheLead(t *testing.T) {
	cases := []struct {
		name, to, why, says string
		setup               func(t *testing.T, f tellFx)
	}{
		{"retired", "conduct-e-done", "it has retired", "conduct-e-done: it has retired, so it reads no more notes", nil},
		{"no agent", "conduct-z", "no agent this project started holds the name", "could not reach conduct-z: no agent this project started holds the name; ", nil},
		{"ended", "conduct-e", "its Claude session has ended (gone)", "could not reach conduct-e: its Claude session has ended (gone); ", func(t *testing.T, f tellFx) {
			tellWrite(t, filepath.Join(f.proj, ".swarm", "agents.tsv"), "2026-10-27\tconduct\tconduct-e\tclaude\topus\thigh\tsc\n")
		}},
		{"reported", "conduct-e", "it has written its report", "so it reads no more notes; read the report, run swarm.sh close conduct-e, then swarm.sh conduct e; ", func(t *testing.T, f tellFx) {
			tellWrite(t, filepath.Join(f.proj, ".swarm", "conduct-e.report.md"), "done\n")
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f := tellSetup(t, t.TempDir(), tellCase{session: "idle", status: "idle"})
			tellConductor(t, f)
			if tc.setup != nil {
				tc.setup(t, f)
			}
			const text = "start s2\n\n  then s3\n\n"
			note, inbox := filepath.Join(f.root, "note"), filepath.Join(f.proj, ".swarm", "inbox")
			tellWrite(t, note, text)
			d, _ := tellRunGo(t, f, nil, nil, "tell", tc.to, "note", note)
			m := tellNoteFile.FindStringSubmatch(d.stderr)
			if d.code != 1 || d.stdout != "" || !strings.Contains(d.stderr, tc.says) || m == nil {
				t.Fatalf("the note ended %+v, want exit 1, %q and the lead's file on stderr", d, tc.says)
			}
			got, err := os.ReadFile(m[1])
			if want := "Note for " + tc.to + " from the lead, not delivered: " + tc.why + "\n\n" + text; string(got) != want {
				t.Errorf("the lead's file holds %q (%v), want %q", got, err, want)
			}
			if left, _ := filepath.Glob(filepath.Join(inbox, "*")); !slices.Equal(left, []string{m[1]}) {
				t.Errorf("the refused note left %q, want the lead's file alone", left)
			}

			tellMust(t, os.RemoveAll(inbox))
			tellWrite(t, inbox, "a file where the folder goes\n")
			d, _ = tellRunGo(t, f, nil, nil, "tell", tc.to, "note", note)
			if want := "; the note could not be handed to the lead ("; d.code != 1 || !strings.Contains(d.stderr, want) ||
				!strings.HasSuffix(d.stderr, "), so only you have its text, in "+note+"\n") {
				t.Errorf("with no folder for it the note ended %+v, want exit 1 and %q", d, want)
			}
		})
	}
}

// A note to a live conductor lands in its inbox and makes no file for the lead. If it makes one, this goes
// red.
func TestTellNoteToALiveConductorMakesNoLeadFile(t *testing.T) {
	t.Parallel()
	f := tellSetup(t, t.TempDir(), tellCase{session: "idle", status: "idle"})
	tellConductor(t, f)
	d, _ := tellRunGo(t, f, nil, nil, "tell", "conduct-e", "note", filepath.Join(f.root, "msg"))
	inbox := filepath.Join(f.proj, ".swarm", "inbox")
	got, _ := os.ReadFile(filepath.Join(inbox, "conduct-e.md"))
	if d.code != 0 || !strings.Contains(string(got), "carry on with the brief") {
		t.Errorf("the note ended %+v and the inbox holds %q, want it noted", d, got)
	}
	if lead, _ := filepath.Glob(filepath.Join(inbox, "to-lead-*")); len(lead) != 0 {
		t.Errorf("a landed note left the lead %q", lead)
	}
}

// If a tell that queued its text logs ok, or the queue check is not given --herdr-wait, this goes red.
func TestTellLogsTheQueuedLine(t *testing.T) {
	t.Parallel()
	f := tellSetup(t, t.TempDir(), tellCase{session: "busy", status: "working"})
	// Nothing here hangs, so the wait is long enough for a loaded machine to list the agents in.
	d, _ := tellRunGo(t, f, nil, nil, tellWaitFixture, "30", "b1", "nudge", filepath.Join(f.root, "msg"))
	line := "queued: b1 (busy); delivered when its turn ends, so do not tell it again"
	if d.code != 0 || d.stdout != line+"\n" {
		t.Errorf("a tell with a wait of 30 s ended %+v, want %q on stdout", d, line)
	}
	check := regexp.MustCompile(`(?m)^_tell-queue-check --herdr-wait 30 b1 \S+$`)
	if arms := tellArms(t, f, check); !check.MatchString(arms) {
		t.Errorf("the arms ran %q, want a _tell-queue-check given --herdr-wait 30", arms)
	}
	d, _ = tellRunGo(t, f, nil, nil, "tell", "b1", "nudge", filepath.Join(f.root, "msg"))
	if d.code != 0 || d.stdout != line+"\n" || d.logged != line {
		t.Errorf("tell of a busy b1 ended %+v, want %q on stdout and logged", d, line)
	}
}

// Findings for an idle b1 told before the last that went are dropped: tell prints and logs that a newer one
// replaced them, exits 0 and prompts nobody. If tell drops the line, or sends them, this goes red.
func TestTellOlderThanTheLastSent(t *testing.T) {
	t.Parallel()
	f := tellSetup(t, t.TempDir(), tellCase{session: "idle", status: "idle"})
	tellWrite(t, filepath.Join(f.proj, ".swarm", "tells", "b1.findings.sent"), strconv.FormatInt(time.Now().Add(time.Hour).UnixNano(), 10)+"\n")
	d, _ := tellRunGo(t, f, nil, []string{"HERDR_ENV=1"}, "tell", "b1", "findings", filepath.Join(f.root, "msg"))
	want := tellDone{logged: "replaced: b1's findings tell, by a newer one sent or queued meanwhile; not sent"}
	want.stdout = want.logged + "\n"
	if keys, _ := os.ReadFile(filepath.Join(f.root, "keys.log")); d != want || strings.Contains(string(keys), "agent prompt") {
		t.Errorf("the tell ended %+v, herdr's calls %q; want %+v and no prompt", d, keys, want)
	}
}

// Findings for a busy b1 whose queue lock is held die naming the lock, which stays, are logged as that line
// and queue nothing; a lock over a minute old, a killed tell's, is cleared and they are queued with the time
// they were told, which orders them against a newer tell. If tell queues without the lock, drops the die's line
// from the log, leaves an old lock standing or queues another time, this goes red.
func TestTellHeldQueueLock(t *testing.T) {
	for name, age := range map[string]time.Duration{"held": 0, "over a minute old": 2 * time.Minute} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := tellSetup(t, t.TempDir(), tellCase{session: "busy", status: "working"})
			queue := filepath.Join(f.proj, ".swarm", "tells")
			lock := filepath.Join(queue, "b1.lock")
			tellMust(t, os.MkdirAll(lock, 0o755))
			at := time.Now().Add(-age)
			tellMust(t, os.Chtimes(lock, at, at))
			began := time.Now().UnixNano()
			d, _ := tellRunGo(t, f, nil, []string{"HERDR_ENV=1"}, "tell", "b1", "findings", filepath.Join(f.root, "msg"))
			_, lockErr := os.Stat(lock)
			entry, entryErr := os.ReadFile(filepath.Join(queue, "b1.findings"))
			want := tellDone{code: 1, logged: "tell: b1 is busy, and its queue's lock (" + lock + ") is held; tell it again"}
			want.stderr = "swarm: " + want.logged + "\n"
			if age > 0 {
				want = tellDone{logged: "queued: b1 (busy); delivered when its turn ends, so do not tell it again"}
				want.stdout = want.logged + "\n"
			}
			if d != want || os.IsNotExist(lockErr) != (age > 0) || os.IsNotExist(entryErr) != (age == 0) {
				t.Errorf("the tell ended %+v, the lock %v, the queued findings %v; want %+v", d, lockErr, entryErr, want)
			}
			if age > 0 && entryErr == nil { // <slug> <pane> <from> <born>, then the text
				top := strings.Fields(strings.SplitN(string(entry), "\n", 2)[0])
				born, err := strconv.ParseInt(top[len(top)-1], 10, 64)
				if err != nil || born < began || born > time.Now().UnixNano() {
					t.Errorf("the entry starts %q, want a born since the tell began, %d", top, began)
				}
			}
		})
	}
}

// If tellRunGo returns while a check or wake the tell started detached still runs, that one can write in
// the temp folder as the test's cleanup removes it, and this goes red.
func TestTellRunGoWaitsForTheDetachedStart(t *testing.T) {
	for arm, args := range map[string][]string{"_tell-queue-check": {"b1", "nudge"}, "_note-wake": {"conduct-e", "note"}} {
		t.Run(arm, func(t *testing.T) {
			t.Parallel()
			f := tellSetup(t, t.TempDir(), tellCase{session: "busy", status: "working"})
			if arm == "_note-wake" {
				tellConductor(t, f)
			}
			tellWrite(t, filepath.Join(f.root, "slow-later"), "")
			d, _ := tellRunGo(t, f, nil, nil, append(append([]string{"tell"}, args...), filepath.Join(f.root, "msg"))...)
			if arms := tellArms(t, f, nil); d.code != 0 || !strings.Contains(arms, arm+" ") {
				t.Errorf("the tell ended %+v with arms %q, want %s logged by the time tellRunGo returned", d, arms, arm)
			}
		})
	}
}

// If the check a tell starts for a note or for its queue runs in the tell's folder, which a merge may have
// removed, or in the tell's process group, which ends with its pane, this goes red.
func TestTellStartsItsChecksApart(t *testing.T) {
	for arm, args := range map[string][]string{"_tell-queue-check": {"b1", "nudge"}, "_note-wake": {"conduct-e", "note"}} {
		t.Run(arm, func(t *testing.T) {
			t.Parallel()
			f := tellSetup(t, t.TempDir(), tellCase{session: "busy", status: "working"})
			if arm == "_note-wake" {
				tellConductor(t, f)
			}
			tellRunGo(t, f, nil, nil, append(append([]string{"tell"}, args...), filepath.Join(f.root, "msg"))...)
			started, err := os.ReadFile(filepath.Join(f.root, "started"))
			tellMust(t, err)
			dir, group, _ := strings.Cut(strings.TrimSpace(string(started)), " ")
			proj, err := filepath.EvalSymlinks(f.proj)
			tellMust(t, err)
			// The tell runs in this test's own group.
			if dir != proj || group == "" || group == strconv.Itoa(syscall.Getpgrp()) {
				t.Errorf("%s ran in %q, group %q; want %q and not the tell's group %d", arm, dir, group, proj, syscall.Getpgrp())
			}
		})
	}
}

// If the idle report after herdr's stale blocked is given any bound but TELL_HERDR_WAIT, this goes red.
func TestTellIdleReportGetsTellHerdrWait(t *testing.T) {
	t.Parallel()
	f := tellSetup(t, t.TempDir(), tellCase{session: "idle", status: "idle", live: "blocked"})
	tellWrite(t, filepath.Join(f.root, "hang-report"), "")
	d, took := tellRunGo(t, f, nil, nil, "tell", "b1", "nudge", filepath.Join(f.root, "msg"))
	reports, _ := os.ReadFile(filepath.Join(f.root, "reports.log"))
	if d.code != 1 || !strings.Contains(d.logged, "herdr did not take the idle report") || !strings.Contains(string(reports), "--state idle") ||
		took < tells.HerdrWait || took > tells.HerdrWait+10*time.Second {
		t.Errorf("the tell ended %+v after %s, with reports %q; want it refused on the idle report, cut at %s", d, took, reports, tells.HerdrWait)
	}
}

// If the ladder's arms run with escalate_ladder empty, or not once it is set, this goes red. The top
// rung, its since and the ladder step are Go, so the step-up the ladder step starts, `swarm.sh _step-up`,
// is the arm that shows the ladder ran: under opus,fable b1's builder on opus has a rung above it, so
// with step_up_findings=1 a step-up is due on the first findings tell, and the stub's exit 1 (a refusal)
// lets the tell go on.
func TestTellLadderArmsOnlyWithALadder(t *testing.T) {
	t.Parallel()
	ladder := regexp.MustCompile(`(?m)^_(top-rung-hold|step-up) `)
	for _, set := range []string{"", "opus,fable"} {
		f := tellSetup(t, t.TempDir(), tellCase{session: "idle", status: "idle"})
		cfg := []string{"escalate_ladder=" + set, "step_up_findings=1", "top_rung_rounds=2", "goal=off"}
		d, _ := tellRunGo(t, f, cfg, []string{frameEnvStepUpBusy + "=5"}, "tell", "b1", "findings", filepath.Join(f.root, "msg"))
		arms := tellArms(t, f, nil)
		if d.stdout != "told b1\n" || d.logged != "ok ~~ round=2 verdict=findings" || !strings.Contains(arms, "_review-round b1\n") {
			t.Errorf("escalate_ladder=%q: the findings tell ended %+v with arms %q, want it told with round=2", set, d, arms)
		}
		if ran := ladder.MatchString(arms); ran != (set != "") {
			t.Errorf("escalate_ladder=%q: the arms ran %q; a ladder arm ran: %v, want %v", set, arms, ran, set != "")
		}
	}
}

// If a tell stops reading a busy b1 whose turn ended on an API error as idle, or reads a turn that ended
// on nothing so, a case goes red.
func TestTellReadsAnAPIStop(t *testing.T) {
	for _, tc := range []struct{ name, screen, want string }{
		{"a turn ended on an API error: told", "⏺ API Error: 529 Overloaded\n", "told b1\n"},
		{"no stop: queued", "⏺ Running the tests.\n", "queued: b1 (busy); delivered when its turn ends, so do not tell it again\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f := tellSetup(t, t.TempDir(), tellCase{session: "busy", status: "idle"})
			tellWrite(t, filepath.Join(f.root, "screen"), tc.screen)
			d, _ := tellRunGo(t, f, []string{"goal=off"}, nil, "tell", "b1", "nudge", filepath.Join(f.root, "msg"))
			if d.code != 0 || d.stdout != tc.want {
				t.Errorf("the tell ended %+v, want %q", d, tc.want)
			}
		})
	}
}

// If a prompt herdr refuses over a clear pane logs no incident, or one without b1's slug= and role=, this
// goes red. The stub's live stays blocked, so the second try is refused too.
func TestTellLogsTheStaleBlockedIncident(t *testing.T) {
	t.Parallel()
	f := tellSetup(t, t.TempDir(), tellCase{session: "idle", status: "idle", live: "blocked"})
	d, _ := tellRunGo(t, f, []string{"goal=off"}, []string{frameEnvBuilderRoles + "=code"}, "tell", "b1", "nudge", filepath.Join(f.root, "msg"))
	log, _ := os.ReadFile(filepath.Join(f.proj, ".swarm", "events.tsv"))
	if want := "\tincident\tb1\t-\tstale-blocked: "; d.code != 1 || strings.Count(string(log), want) != 1 || !strings.Contains(string(log), " ~~ slug=b1 role=code") {
		t.Errorf("the tell ended %+v with events %q, want one line with %q and b1's slug and role", d, log, want)
	}
}

// tellTestHungLog is b1's session log as its turn ends on a background shell launched at launched (a
// log timestamp), with a check-in on that shell after it: so the log shows no ended turn (sessiontail's
// Ended) and only the live task keeps between_turns busy.
func tellTestHungLog(launched string) string {
	return `{"type":"assistant","timestamp":"` + launched + `","message":{"content":[{"type":"tool_use","id":"m","name":"Bash","input":{"command":"gh pr checks --watch","run_in_background":true}}]}}
{"type":"user","timestamp":"` + launched + `","message":{"content":[{"type":"tool_result","tool_use_id":"m","content":"Command running in background with ID: bm"}]},"toolUseResult":{"backgroundTaskId":"bm"}}
{"type":"assistant","message":{"content":[{"type":"text","text":"waiting on the checks"}],"stop_reason":"end_turn"}}
{"type":"user","message":{"content":"<task-notification>\n<task-id>bm</task-id>\n</task-notification>"}}
`
}

// If tell stops delivering to an agent whose turn is over while a shell of its runs past stall_minutes
// (2026-12-17: hung shells held two tells till the lead typed them), or delivers while the shell is
// younger, a case goes red.
func TestTellPastAHungTask(t *testing.T) {
	cases := []struct {
		name, launched, want string
	}{
		{"a shell launched past stall_minutes ago: told", "2020-01-01T00:00:00.000Z", "told b1\n"},
		{"a shell launched just now: queued", time.Now().UTC().Format("2006-01-02T15:04:05.000Z"),
			"queued: b1 (busy); delivered when its turn ends, so do not tell it again\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f := tellSetup(t, t.TempDir(), tellCase{session: "busy", status: "idle"})
			tellWrite(t, filepath.Join(f.root, "claude-config", "projects", "p", "sb.jsonl"), tellTestHungLog(tc.launched))
			d, _ := tellRunGo(t, f, []string{"stall_minutes=105", "goal=off"}, nil, "tell", "b1", "nudge", filepath.Join(f.root, "msg"))
			if d.code != 0 || d.stdout != tc.want {
				t.Errorf("the tell ended %+v, want %q", d, tc.want)
			}
		})
	}
}

// If a tell queued for a busy agent is no longer sent once its turn ends on a shell that has run past
// stall_minutes (2026-12-17: two tells queued this way were never sent), this goes red. The plugin's own
// swarm.sh tell queues it and starts the check, and the check sends it through swarm.sh tell: nothing
// here runs the check or the delivery.
func TestTellQueuedGoesPastAHungTask(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	f := tellSetup(t, root, tellCase{session: "busy", status: "idle"})
	log := filepath.Join(root, "claude-config", "projects", "p", "sb.jsonl")
	hung := tellTestHungLog("2020-01-01T00:00:00.000Z")
	// The shell's launch and its result alone are a turn under way, so the tell is queued.
	tellWrite(t, log, strings.Join(strings.SplitAfter(hung, "\n")[:2], ""))
	cmd := exec.Command("bash", filepath.Join(tellPlugin(t), "bin", "swarm.sh"), "tell", "b1", "nudge", filepath.Join(root, "msg"))
	cmd.Dir, cmd.Env = f.proj, tellEnv(root)
	out, err := cmd.CombinedOutput()
	if want := "queued: b1 (busy); delivered when its turn ends, so do not tell it again\n"; err != nil || string(out) != want {
		t.Fatalf("the tell ended %v with %q, want %q", err, out, want)
	}
	later := filepath.Join(f.proj, ".swarm", "tells", "b1.later")
	t.Cleanup(func() { _ = os.Remove(later) }) // a check still looking ends once its .later is gone
	line, err := os.ReadFile(later)
	tellMust(t, err)
	check, err := strconv.Atoi(strings.TrimSpace(string(line[bytes.LastIndexByte(line, ' ')+1:])))
	if err != nil {
		t.Fatalf("the check's .later is %q, want its pid last", line)
	}
	tellWrite(t, log, hung) // the turn ends, the shell still live
	for until := time.Now().Add(tellCheckTestBound); bridgeAlive(check) && time.Now().Before(until); {
		time.Sleep(200 * time.Millisecond)
	}
	keys, _ := os.ReadFile(filepath.Join(root, "keys.log"))
	if !strings.Contains(string(keys), "agent prompt w:9") {
		t.Errorf("herdr's prompts are %q, want the queued nudge sent to w:9 by the check tell started", keys)
	}
}

// tellTestStateHerdr lists conduct-e working with no session, and hangs on a pane read, so the state
// read reads the pane for an API stop and waits there.
const tellTestStateHerdr = `#!/bin/sh
case "$1 $2" in
  "agent list") echo '{"result":{"agents":[{"name":"conduct-e","agent_status":"working","pane_id":"w:9"}]}}' ;;
  "agent read") exec sleep 60 ;;
  *) exit 1 ;;
esac
`

// tellTestStateClaude answers claude agents --json with no session a second late.
const tellTestStateClaude = "#!/bin/sh\nsleep 1\necho '[]'\n"

// If tellWire's wait bounds each of the state read's reads in place of the whole read, the slow claude
// list and the hung pane read take 4 s past a 3 s wait, and this goes red; it goes red too if that cut
// is not cut, or the read is not busy.
func TestTellStateWaitBoundsTheWholeRead(t *testing.T) {
	bin := t.TempDir()
	writeExecutable(t, filepath.Join(bin, "herdr"), tellTestStateHerdr)
	writeExecutable(t, filepath.Join(bin, "claude"), tellTestStateClaude)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	c := bridgeCall(stubHome(t), io.Discard)
	c.store = &recordingStore{}
	c.frame.agentsLog = filepath.Join(bin, "agents.tsv")
	start := time.Now()
	state, cut := tellState(c, nil, 3*time.Second, "conduct-e", "w:9")
	if took := time.Since(start); took > 3600*time.Millisecond || !cut || state != "busy" {
		t.Errorf("the state read gave %q, cut %v, after %s; want busy, cut, within the 3 s wait", state, cut, took)
	}
}

// reconcile tells a stacked story's builder under its lock. If the read of Claude Code's sessions around the prompt
// had no bound of its own, a claude that hangs would hold the lock, and every other reconcile with it: this goes
// red. The prompt still goes, as with any failed read.
func TestTellPromptBoundsAHungClaude(t *testing.T) {
	f := reconcileTestSetup(t, "")
	root := f.c.frame.home
	writeExecutable(t, root+"/bin/herdr", reconcileArmsHerdr)
	writeExecutable(t, root+"/bin/claude", "#!/bin/sh\n: > \"${0%/*}/asked\"\nexec sleep 60\n")
	tellWrite(t, root+"/status", "idle")
	tellWrite(t, root+"/hold", "")
	f.c.frame.agentsLog = f.proj + "/.swarm/agents.tsv"
	tellWrite(t, f.c.frame.agentsLog, "2026-12-01\tbuild\tc\tclaude\tsonnet\thigh\t11111111-1111-1111-1111-111111111111\n")
	f.c.frame.env[frameEnvPromptTimeoutMs], f.c.frame.env[frameEnvSettleReads] = "5000", "1"
	start := time.Now()
	err := (&tellWire{c: f.c, wait: time.Second}).prompt(tell.Delivery{Name: "c", Kind: tell.KindNudge, Msg: []byte("merge main in\n")}, "w:1")
	if took := time.Since(start); err != nil || took > 30*time.Second {
		t.Errorf("the prompt gave %v after %s; want it sent, the claude read cut at its 1 s", err, took)
	}
	if _, err := os.Stat(root + "/bin/asked"); err != nil {
		t.Errorf("claude was never asked, so nothing was bounded: %v", err)
	}
	if calls, _ := os.ReadFile(root + "/calls"); !strings.Contains(string(calls), "agent prompt\n") {
		t.Errorf("herdr was asked %q; want the prompt sent", calls)
	}
}
