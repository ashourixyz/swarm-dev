package main

// The tell and _tell entries' tests. TestTellAgainstBash runs bash's tell and the Go's on the same
// fixture, the Go through a copy of the plugin with bin/ported/tell, so main logs both alike, and
// compares what each printed and logged: bash's run is the recorded output the Go's must match. The
// rest run the Go entry alone, over a stub swarm.sh whose arms log their calls.

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/tells"
)

// tellTestHerdr is herdr: it lists b1 (or the name in name) in pane w:9 (or pane) with the status in
// status, or the list in list, or none with nolist; reads the pane from screen; refuses a prompt while
// live reads blocked, as herdr does before sending any input, and logs the rest to keys.log; logs each
// report-agent to reports.log. With moved, every list past the first lists b1 in pane w:8, another
// project's. With hang-list holding N it hangs on every list past the Nth, with
// slow-list holding S it answers each list S seconds late, and with hang-read or hang-report it hangs
// on each pane read or report.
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
  "agent prompt")
    if [ "$(cat "$F/live")" = blocked ]; then echo '{"error":{"code":"agent_blocked","message":"agent is blocked"}}' >&2; exit 1; fi
    echo "$*" >> "$F/keys.log"; echo '{"result":{"agent":{"agent_status":"working"}}}' ;;
  "agent send-keys"|"pane send-keys"|"pane send-text"|"pane run") echo "$*" >> "$F/keys.log" ;;
  "pane report-agent") echo "$*" >> "$F/reports.log"; if [ -f "$F/hang-report" ]; then exec sleep 60; fi ;;
  *) exit 1 ;;
esac
`

// tellCase is one tell: what Claude Code (session: its status for b1's session sb, "" for none on
// record, "fail" for a claude that fails) and herdr (status, and live at the prompt) read, the pane's
// screen (a tests/fixtures/panes file), the tell's kind and file (the fixture's msg for ""), and setup,
// run on the fixture before the tell.
type tellCase struct {
	name, session, status, live, screen string
	kind, file                          string
	setup                               func(t *testing.T, f tellFx)
	env                                 []string
}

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
	stub, err := os.ReadFile(filepath.Join(tellRepo(t), "tests", "claude_stub.sh"))
	tellMust(t, err)
	writeExecutable(t, filepath.Join(root, "bin", "claude"), string(stub))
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
	resume := filepath.Join(root, "claude-config", "swarm-dev", "resume", "sb.argv")
	tellWrite(t, resume, "claude\n--resume\nsb\n")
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

// tellDone is one tell's end: its exit code, what it printed, and its events.tsv line (command,
// target and outcome, its version field cut).
type tellDone struct {
	code           int
	stdout, stderr string
	logged         string
}

var tellVersion = regexp.MustCompile(`( ~~)? version=\S+$`)

// tellRunSwarm runs `bash <home>/bin/swarm.sh tell b1 <kind> <file>` in f's project and gives its end,
// once any queue check it started has gone.
func tellRunSwarm(t *testing.T, f tellFx, home string, tc tellCase) tellDone {
	t.Helper()
	file := tc.file
	if file == "" {
		file = filepath.Join(f.root, "msg")
	}
	cmd := exec.Command("bash", filepath.Join(home, "bin", "swarm.sh"), "tell", "b1", tc.kind, file)
	cmd.Dir, cmd.Env = f.proj, tellEnv(f.root, tc.env...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	var exitErr *exec.ExitError
	d := tellDone{stdout: stdout.String(), stderr: stderr.String()}
	if errors.As(err, &exitErr) {
		d.code = exitErr.ExitCode()
	} else {
		tellMust(t, err)
	}
	data, _ := os.ReadFile(filepath.Join(f.proj, ".swarm", "events.tsv"))
	for l := range strings.SplitSeq(string(data), "\n") {
		if c := strings.Split(l, "\t"); len(c) == 5 && strings.HasPrefix(c[1], "tell") {
			d.logged += c[1] + "|" + c[2] + "|" + tellVersion.ReplaceAllString(c[4], "") + "\n"
		}
	}
	tellQuiet(t, f)
	return d
}

// tellQuiet waits, 20 s at most, for the queue checks and wakes a tell started to see their queue empty
// and go, so the fixture can be made again under them.
func tellQuiet(t *testing.T, f tellFx) {
	t.Helper()
	q := filepath.Join(f.proj, ".swarm", "tells")
	for _, k := range []string{"findings", "nudge", "resume"} {
		_ = os.Remove(filepath.Join(q, "b1."+k))
	}
	for range 100 {
		if _, err := os.Stat(filepath.Join(q, "b1.later")); err != nil {
			return
		}
		time.Sleep(200 * time.Millisecond)
	}
	t.Fatalf("the queue check of %s did not end", f.proj)
}

// tellPlugin is a copy of this checkout's plugin with bin/ported/tell, so its swarm.sh hands tell to the
// binary and logs it as bash's does. Its bash tell_agent fails, saying so, so a run that reached bash's
// tell in place of the binary's never matches.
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
	tellWrite(t, filepath.Join(home, "bin", "ported", "tell"), "")
	agents := filepath.Join(home, "bin", "lib", "agents.sh")
	body, err := os.ReadFile(agents)
	tellMust(t, err)
	tellWrite(t, agents, string(body)+"tell_agent() { echo 'bash ran tell_agent' >&2; exit 97; }\n")
	return home
}

// tellSent writes b1's .sent for kind with a born no tell reads before, so a tell finds a newer one gone.
func tellSent(kind string) func(*testing.T, tellFx) {
	return func(t *testing.T, f tellFx) {
		tellWrite(t, filepath.Join(f.proj, ".swarm", "tells", "b1."+kind+".sent"), "9000000000000000000\n")
	}
}

// If the Go tell says, prints, logs or exits other than bash's for any of these, the case goes red.
func TestTellAgainstBash(t *testing.T) {
	repo, plugin := tellRepo(t), tellPlugin(t)
	cases := []tellCase{
		{name: "an idle agent is told", session: "idle", status: "idle", kind: "nudge"},
		{name: "a busy agent's tell is queued", session: "busy", status: "working", kind: "nudge"},
		{name: "an idle agent's tell older than one sent is replaced", session: "idle", status: "idle", kind: "nudge", setup: tellSent("nudge")},
		{name: "a busy agent's tell older than one sent is replaced", session: "busy", status: "working", kind: "resume", setup: tellSent("resume")},
		{name: "a findings tell counts a round", session: "idle", status: "idle", kind: "findings"},
		{name: "a kind that is none of tell's", session: "idle", status: "idle", kind: "bogus"},
		{name: "a file that is not there", session: "idle", status: "idle", kind: "nudge", file: "/no/such/file"},
		{name: "a note to a builder", session: "idle", status: "idle", kind: "note"},
		{name: "herdr lists no agents", session: "idle", status: "idle", kind: "nudge",
			setup: func(t *testing.T, f tellFx) { tellWrite(t, filepath.Join(f.root, "nolist"), "") }},
		{name: "another project's agent holds the name", session: "idle", status: "idle", kind: "nudge",
			setup: func(t *testing.T, f tellFx) { tellWrite(t, filepath.Join(f.root, "pane"), "w:8\n") }},
		{name: "no agent holds the name", session: "idle", status: "idle", kind: "nudge",
			setup: func(t *testing.T, f tellFx) { tellWrite(t, filepath.Join(f.root, "name"), "b2\n") }},
		{name: "a queued tell for another pane", session: "idle", status: "idle", kind: "nudge", env: []string{tellQueuedVar + "=w:1 conductor 7.7"}},
		{name: "a queued tell a newer one replaced", session: "idle", status: "idle", kind: "nudge", env: []string{tellQueuedVar + "=w:9 conductor 7.7"}},
		{name: "a queued tell while one is on its way", session: "idle", status: "idle", kind: "nudge", env: []string{tellQueuedVar + "=w:9 conductor 7.7"},
			setup: func(t *testing.T, f tellFx) {
				q := filepath.Join(f.proj, ".swarm", "tells")
				tellWrite(t, filepath.Join(q, "b1.nudge.sending.7.7"), "b1 w:9 conductor 1\nx\n")
				tellWrite(t, filepath.Join(q, "b1.nudge.direct."+strconv.Itoa(os.Getpid())), "")
			}},
		{name: "a waiting agent whose pane shows a dialog", session: "waiting", status: "blocked", kind: "nudge", screen: "dialog.txt"},
		{name: "herdr's blocked with its pane not clear", session: "", status: "blocked", kind: "nudge", screen: "prompt.txt"},
		{name: "a session that has ended", session: "gone", status: "idle", kind: "nudge"},
		{name: "Claude Code gives no state", session: "fail", status: "idle", kind: "nudge"},
		{name: "herdr gives no state", session: "", status: "unknown", kind: "nudge"},
		{name: "herdr's status is none of the known", session: "", status: "frobbed", kind: "nudge"},
		{name: "the queue's lock is held", session: "idle", status: "idle", kind: "nudge",
			setup: func(t *testing.T, f tellFx) {
				tellMust(t, os.MkdirAll(filepath.Join(f.proj, ".swarm", "tells", "b1.lock"), 0o755))
			}},
		{name: "the agent leaves its pane before the send", session: "idle", status: "idle", kind: "nudge",
			setup: func(t *testing.T, f tellFx) { tellWrite(t, filepath.Join(f.root, "moved"), "") }},
		{name: "herdr refuses the prompt as blocked, its pane not clear", session: "idle", status: "idle", live: "blocked", kind: "nudge", screen: "dialog.txt"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			root := t.TempDir()
			want := tellRunSwarm(t, tellSetup(t, root, tc), repo, tc)
			got := tellRunSwarm(t, tellSetup(t, root, tc), plugin, tc)
			if got != want {
				t.Errorf("the Go's tell ended\n  %+v\nwhere bash's ended\n  %+v", got, want)
			}
			if want.logged == "" {
				t.Errorf("bash logged no tell line, so the case compares nothing: %+v", want)
			}
		})
	}
}

// tellTestSwarm is a bin/swarm.sh whose arms log their calls to arms beside the test's herdr, and
// answer as an idle conductor of epic e, a review in round 2 with no ladder rung, and a session sb.
// Its _upgrade-state reads the pane first while hang-read is there, and logs the UPGRADE_HERDR it got.
const tellTestSwarm = `#!/usr/bin/env bash
F="${TELL_TEST_ROOT:?}"
echo "$*" >> "$F/arms"
case "$1" in
  _upgrade-state) printf '%s\n' "${UPGRADE_HERDR-unset}" >> "$F/upgrade-herdr"
    if [[ -f "$F/hang-read" ]]; then herdr agent read "$3" > /dev/null; fi
    cat "$F/upgrade" 2>/dev/null || echo idle ;;
  _conduct-epic) echo e ;;
  _review-round) echo 2 ;;
  _restart-session) echo "$2" ;;
  _api-stopped|_top-rung|_ladder-step) exit 1 ;;
  _top-rung-since) echo ;;
  _record-incident|_findings-goal|_tell-queue-check|_note-wake) ;;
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

// tellConductor makes conduct-e the agent herdr lists in pane w:9, a conductor of this project's.
func tellConductor(t *testing.T, f tellFx) {
	t.Helper()
	tellWrite(t, filepath.Join(f.root, "list"), `{"result":{"agents":[{"name":"conduct-e","agent_status":"idle","pane_id":"w:9"}]}}`+"\n")
	tellWrite(t, filepath.Join(f.proj, ".swarm", "state", "conduct-e"), "w:9 conduct-e\n")
}

// tellRunGo runs the Go entry with args in a frame of f's project over the stub swarm.sh, settings
// cfg (key=value) and extra variables, and gives its end with the die file and fields file in place of
// main's line, and how long it took.
func tellRunGo(t *testing.T, f tellFx, cfg, extra []string, args ...string) (tellDone, time.Duration) {
	t.Helper()
	home := bridgeStub(t, tellTestSwarm)
	die, fields := filepath.Join(f.root, "die"), filepath.Join(f.root, "fields")
	_ = os.Remove(die)
	_ = os.Remove(fields)
	s := filepath.Join(f.proj, ".swarm")
	env := append(tellEnv(f.root), "TELL_TEST_ROOT="+f.root, envHome+"="+home, envProject+"="+f.proj,
		envBoard+"="+filepath.Join(f.proj, "docs"), envDieFile+"="+die, envFieldsFile+"="+fields,
		frameEnvAgentsLog+"="+filepath.Join(s, "agents.tsv"), frameEnvEventsLog+"="+filepath.Join(s, "events.tsv"),
		frameEnvClaudeProjects+"="+filepath.Join(f.root, "claude-config", "projects"), frameEnvAgentNameMax+"=32",
		frameEnvStateDir+"="+filepath.Join(s, "state"), frameEnvPaneDir+"="+filepath.Join(s, "panes"),
		frameEnvRetiredLog+"="+filepath.Join(s, "retired.tsv"),
		frameEnvResumeDir+"="+filepath.Join(f.root, "claude-config", "swarm-dev", "resume"),
		frameEnvPromptTimeoutMs+"=60000", frameEnvSettleReads+"=12")
	for _, kv := range cfg {
		env = append(env, envCfgPrefix+kv)
	}
	// runMain starts from this process's environment, which a herdr pane gives HERDR_ENV=1: the last
	// value wins, so a run is outside a pane unless extra puts it back.
	env = append(env, "HERDR_ENV=")
	start := time.Now()
	code, stdout, stderr := runMain(t, append(env, extra...), "", args...)
	took := time.Since(start)
	d := tellDone{code: code, stdout: stdout, stderr: stderr}
	dieLine, _ := os.ReadFile(die)
	fieldLines, _ := os.ReadFile(fields)
	d.logged = strings.TrimSpace(string(dieLine)) + "|" + strings.Join(strings.Fields(string(fieldLines)), " ")
	return d, took
}

// If tell runs with no HERDR_ENV, or _tell checks it, this goes red.
func TestTellNeedsHerdrEnvAndInnerDoesNot(t *testing.T) {
	t.Parallel()
	f := tellSetup(t, t.TempDir(), tellCase{session: "idle", status: "idle"})
	msg := filepath.Join(f.root, "msg")
	d, _ := tellRunGo(t, f, nil, nil, "tell", "b1", "nudge", msg)
	want := tellDone{code: 1, stderr: "swarm: " + tellNoHerdr + "\n", logged: tellNoHerdr + "|"}
	if d != want {
		t.Errorf("tell with no HERDR_ENV ended %+v, want %+v", d, want)
	}
	d, _ = tellRunGo(t, f, nil, nil, "_tell", "b1", "nudge", msg)
	if d.code != 0 || d.stdout != "told b1\n" {
		t.Errorf("_tell with no HERDR_ENV ended %+v, want it told b1", d)
	}
	d, _ = tellRunGo(t, f, nil, []string{"HERDR_ENV=1"}, "tell", "b1", "nudge", msg)
	if d.code != 0 || d.stdout != "told b1\n" {
		t.Errorf("tell with HERDR_ENV=1 ended %+v, want it told b1", d)
	}
}

// If --herdr-wait stops bounding tell's list read, the _upgrade-state list or the arm itself, or the
// list's bound with no --herdr-wait is not TELL_LIST_WAIT, a case goes red.
func TestTellHerdrWaitCutsTheNote(t *testing.T) {
	// upgrade is what each _upgrade-state run got as UPGRADE_HERDR: list for the Go's list, unset for none.
	cases := []struct {
		name, hang, slow string
		args             []string
		extra            []string
		want, upgrade    string
		least, most      time.Duration
	}{
		{name: "a list that hangs fails the tell at 1 s", hang: "hang-list=0", args: []string{"--herdr-wait", "1"},
			want: "tell: conduct-e was not told: herdr could not list its agents; tell it again", least: time.Second, most: 4 * time.Second},
		// These two need tell's own list read answered inside the bound first, which a loaded machine may
		// not give in 1 s, so their bound is 2 s.
		{name: "a list for the state that hangs is cut at the bound each time, and the note lands unwoken", hang: "hang-list=1",
			args: []string{"--herdr-wait", "2"}, want: "noted conduct-e", least: 4 * time.Second, most: 12 * time.Second},
		{name: "a pane read that hangs is cut at the bound each time, and the note lands unwoken", hang: "hang-read=",
			args: []string{"--herdr-wait", "2"}, want: "noted conduct-e", upgrade: "list list", least: 4 * time.Second, most: 14 * time.Second},
		{name: "with no --herdr-wait the list waits TELL_LIST_WAIT, not SWARM_NOTE_HERDR_WAIT", slow: "2",
			extra: []string{"SWARM_NOTE_HERDR_WAIT=1"}, want: "noted conduct-e, and prompted it to read its inbox now", upgrade: "unset unset",
			least: 2 * time.Second, most: 20 * time.Second},
		{name: "the same list with --herdr-wait 1 fails the tell", slow: "2", args: []string{"--herdr-wait", "1"},
			want: "tell: conduct-e was not told: herdr could not list its agents; tell it again", least: time.Second, most: 4 * time.Second},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f := tellSetup(t, t.TempDir(), tellCase{session: "idle", status: "idle"})
			tellConductor(t, f)
			if k, v, ok := strings.Cut(tc.hang, "="); ok {
				tellWrite(t, filepath.Join(f.root, k), v+"\n")
			}
			if tc.slow != "" {
				tellWrite(t, filepath.Join(f.root, "slow-list"), tc.slow+"\n")
			}
			tellWrite(t, filepath.Join(f.root, "note"), "a note\n")
			args := append(append([]string{"_tell"}, tc.args...), "conduct-e", "note", filepath.Join(f.root, "note"))
			d, took := tellRunGo(t, f, nil, tc.extra, args...)
			got := strings.TrimSpace(d.stdout + strings.TrimPrefix(d.stderr, "swarm: "))
			if got != tc.want || took < tc.least || took > tc.most {
				t.Errorf("the note ended %q after %s, want %q in %s to %s (%+v)", got, took, tc.want, tc.least, tc.most, d)
			}
			handed, _ := os.ReadFile(filepath.Join(f.root, "upgrade-herdr"))
			var upgrade []string
			for _, l := range strings.Fields(strings.ReplaceAll(string(handed), "conduct-e", " list ")) {
				if l == "list" || l == "unset" {
					upgrade = append(upgrade, l)
				}
			}
			if got := strings.Join(upgrade, " "); got != tc.upgrade {
				t.Errorf("_upgrade-state got UPGRADE_HERDR %q, want %q", handed, tc.upgrade)
			}
			prompts, _ := os.ReadFile(filepath.Join(f.root, "keys.log"))
			if woke := strings.Contains(tc.want, "prompted"); woke != strings.Contains(string(prompts), "agent prompt w:9") {
				t.Errorf("herdr's keys %q, want a wake prompt: %v", prompts, woke)
			}
		})
	}
}

// If --outcome-file stops taking the queued: line, or the queue check is not given --herdr-wait, this
// goes red.
func TestTellOutcomeFileTakesTheQueuedLine(t *testing.T) {
	t.Parallel()
	f := tellSetup(t, t.TempDir(), tellCase{session: "busy", status: "working"})
	out := filepath.Join(f.root, "caller-die")
	d, _ := tellRunGo(t, f, nil, nil, "_tell", "--outcome-file", out, "--herdr-wait", "1", "b1", "nudge", filepath.Join(f.root, "msg"))
	line := "queued: b1 (busy); delivered when its turn ends, so do not tell it again"
	got, _ := os.ReadFile(out)
	if d.code != 0 || d.stdout != line+"\n" || d.logged != line+"|" || string(got) != line+"\n" {
		t.Errorf("_tell --outcome-file ended %+v with %q in the file, want %q on stdout, in the die file and in the file", d, got, line)
	}
	check := regexp.MustCompile(`(?m)^_tell-queue-check --herdr-wait 1 b1 \S+$`)
	if arms := tellArms(t, f, check); !check.MatchString(arms) {
		t.Errorf("the arms ran %q, want a _tell-queue-check given --herdr-wait 1", arms)
	}
}

// If the idle report after herdr's stale blocked is given any bound but TELL_HERDR_WAIT, this goes red.
func TestTellIdleReportGetsTellHerdrWait(t *testing.T) {
	t.Parallel()
	f := tellSetup(t, t.TempDir(), tellCase{session: "idle", status: "idle", live: "blocked"})
	tellWrite(t, filepath.Join(f.root, "hang-report"), "")
	d, took := tellRunGo(t, f, nil, nil, "_tell", "b1", "nudge", filepath.Join(f.root, "msg"))
	reports, _ := os.ReadFile(filepath.Join(f.root, "reports.log"))
	if d.code != 1 || !strings.Contains(d.logged, "herdr did not take the idle report") || !strings.Contains(string(reports), "--state idle") ||
		took < tells.HerdrWait || took > tells.HerdrWait+10*time.Second {
		t.Errorf("the tell ended %+v after %s, with reports %q; want it refused on the idle report, cut at %s", d, took, reports, tells.HerdrWait)
	}
}

// If the ladder's arms run with escalate_ladder empty, or not once it is set, this goes red.
func TestTellLadderArmsOnlyWithALadder(t *testing.T) {
	t.Parallel()
	ladder := regexp.MustCompile(`(?m)^_(top-rung|top-rung-since|top-rung-hold|ladder-step) `)
	for _, set := range []string{"", "sonnet,opus"} {
		f := tellSetup(t, t.TempDir(), tellCase{session: "idle", status: "idle"})
		cfg := []string{"escalate_ladder=" + set, "step_up_findings=3", "top_rung_rounds=2", "goal=off"}
		d, _ := tellRunGo(t, f, cfg, nil, "_tell", "b1", "findings", filepath.Join(f.root, "msg"))
		arms := tellArms(t, f, nil)
		if d.stdout != "told b1\n" || d.logged != "|round=2 verdict=findings" || !strings.Contains(arms, "_review-round b1\n") {
			t.Errorf("escalate_ladder=%q: the findings tell ended %+v with arms %q, want it told with round=2", set, d, arms)
		}
		if ran := ladder.MatchString(arms); ran != (set != "") {
			t.Errorf("escalate_ladder=%q: the arms ran %q; a ladder arm ran: %v, want %v", set, arms, ran, set != "")
		}
	}
}

// tests/tell_blocked_test.sh's go_check: main logs an arm's EV_FIELDS and then the Go tell's own fields
// on its line, and nothing a bridged arm's nested event_fields wrote (upgrade_state, here made to write
// one and read gone).
func TestTellEventLineKeepsNoNestedField(t *testing.T) {
	t.Parallel()
	plugin := tellPlugin(t)
	sh := filepath.Join(plugin, "bin", "swarm.sh")
	body, err := os.ReadFile(sh)
	tellMust(t, err)
	arm := regexp.MustCompile(`(?m)^(\s+tell\) )EV_TARGET=`)
	if !arm.Match(body) {
		t.Fatal("the copy's tell arm was not found")
	}
	tellWrite(t, sh, arm.ReplaceAllString(string(body), `${1}EV_FIELDS="arm=set"; EV_TARGET=`))
	life := filepath.Join(plugin, "bin", "lib", "lifecycle.sh")
	body, err = os.ReadFile(life)
	tellMust(t, err)
	tellWrite(t, life, string(body)+"upgrade_state() { event_fields nested=yes; echo gone; }\n")
	tc := tellCase{session: "idle", status: "idle", kind: "note", setup: func(t *testing.T, f tellFx) { tellConductor(t, f) }}
	root := t.TempDir()
	f := tellSetup(t, root, tc)
	cmd := exec.Command("bash", sh, "tell", "conduct-e", "note", filepath.Join(root, "msg"))
	cmd.Dir, cmd.Env = f.proj, tellEnv(root)
	if out, err := cmd.CombinedOutput(); err == nil {
		t.Fatalf("the note to a gone conductor went: %s", out)
	}
	data, _ := os.ReadFile(filepath.Join(f.proj, ".swarm", "events.tsv"))
	var got []string
	for l := range strings.SplitSeq(string(data), "\n") {
		if c := strings.Split(l, "\t"); len(c) == 5 && c[1] == "tell:note" {
			_, fields, _ := strings.Cut(c[4], " ~~ ")
			got = append(got, tellVersion.ReplaceAllString(" "+fields, ""))
		}
	}
	if want := []string{" arm=set state=gone"}; !slices.Equal(got, want) {
		t.Errorf("the logged tell:note lines' fields are %q, want %q", got, want)
	}
}
