package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// waitAskedStub is herdr and claude on PATH. herdr lists builder s, its status the one in the file
// herdr-status, reads its pane as a prompt, and times out each agent wait after a tenth of a second.
// claude reads the session busy, as Claude Code does while a background shell of the session runs.
const waitAskedStub = `#!/usr/bin/env bash
d="$(dirname "$0")"
case "${0##*/} $1 $2" in
  "herdr agent list") echo '{"result":{"agents":[{"name":"s","agent_status":"'"$(cat "$d/herdr-status")"'","pane_id":"w1:p7"}]}}' ;;
  "herdr agent read") echo '> ' ;;
  "herdr agent wait") sleep 0.1; echo '{"error":{"code":"timeout","message":"timed out"}}' >&2; exit 1 ;;
  "claude agents --json") echo '[{"sessionId":"sess-q","status":"busy"}]' ;;
  *) exit 1 ;;
esac
`

// waitAskedCall is `wait <args>` on builder s, whose session log launches a background make test that
// still runs (this process holds its output file open) and then ends its turn on the message last.
func waitAskedCall(t *testing.T, herdrStatus, last string, args ...string) *call {
	t.Helper()
	bin := t.TempDir()
	write := func(path, text string, mode os.FileMode) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), mode); err != nil {
			t.Fatal(err)
		}
	}
	writeExecutable(t, bin+"/herdr", waitAskedStub)
	writeExecutable(t, bin+"/claude", waitAskedStub)
	write(bin+"/herdr-status", herdrStatus, 0o644)
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))

	c := waitTestCall(t, args...)
	p := c.frame.project
	c.frame.env[waitHerdrEnv], c.frame.env[waitEnvStallPoll] = "1", "100"
	write(p+"/.swarm/state/e", "w1:p7 s\n", 0o644)
	write(p+"/.swarm/agents.tsv", "2026-12-29\tcode\ts\tclaude\topus\txhigh\tsess-q\n", 0o644)
	write(p+"/docs/stories/s.md", "---\nstatus: ready\nkind: code\n---\n\n# s\n", 0o644)
	out := p + "/tasks/b1.output"
	write(out, "", 0o644)
	held, err := os.Open(out)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = held.Close() })
	text, err := json.Marshal(last)
	if err != nil {
		t.Fatal(err)
	}
	write(p+"/projects/x/sess-q.jsonl", strings.Join([]string{
		`{"type":"assistant","message":{"stop_reason":"tool_use","content":[{"type":"tool_use","id":"t1","name":"Bash","input":{"command":"make test","run_in_background":true}}]}}`,
		`{"type":"user","timestamp":"2099-01-01T00:00:00Z","toolUseResult":{"backgroundTaskId":"b1"},"message":{"content":[{"type":"tool_result","tool_use_id":"t1","content":"Command running in background with ID: b1. Output is being written to: ` + out + `"}]}}`,
		`{"type":"assistant","message":{"model":"claude-opus-5-5","stop_reason":"end_turn","content":[{"type":"text","text":` + string(text) + `}]}}`,
	}, "\n")+"\n", 0o644)
	return c
}

// A builder that ended its turn on a question ends its conductor's wait --stall at once and is named,
// though a background shell of its own keeps its session busy, and whatever herdr reads it as. One
// whose last message says it waits on that shell holds the wait to its timeout. With turnAsked off the
// wait, the questions hold it too; with every ended turn read as a question, the waiting ones end it.
func TestWaitStallEndsOnAQuestion(t *testing.T) {
	const asked = "swarm: s: its turn ended on a question, though its session still reads busy; read its last message\n"
	const question = "Two questions before I push:\n\n1. Should I fix `tests/a.sh` in this PR?\n2. May the story's touches name it?\n\nThe tests still run in the background."
	const waiting = "The tests run in the background. I'll push once `select-tests.sh --run` ends."
	for _, tc := range []struct {
		name, herdr, last string
		args              []string
		code              int
		out, err          string
	}{
		{"a question, herdr idle", "idle", question, []string{"--stall", "s", "700"}, 0, "idle\n", asked},
		{"a question, herdr working", "working", question, []string{"--stall", "s", "700"}, 0, "idle\n", asked},
		{"waiting on the shell, herdr idle", "idle", waiting, []string{"--stall", "s", "700"}, 1, "busy\n", ""},
		{"waiting on the shell, herdr working", "working", waiting, []string{"--stall", "s", "700"}, 1, "busy\n", ""},
		{"a question, on a plain wait", "idle", question, []string{"s", "700"}, 1, "busy\n", ""},
		{"a question, on the nudge's wait", "idle", question, []string{"--stall", "--idle", "s", "700"}, 0, "idle\n", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := waitAskedCall(t, tc.herdr, tc.last, tc.args...)
			code := waitOther(c, func(int) {})
			out, errs := c.stdout.(*bytes.Buffer).String(), c.stderr.(*bytes.Buffer).String()
			if code != tc.code || out != tc.out || errs != tc.err {
				t.Errorf("wait %q: exit %d, stdout %q, stderr %q; want %d, %q, %q", tc.args, code, out, errs, tc.code, tc.out, tc.err)
			}
		})
	}
}

// The quiet slices of a wait --stall read the session's log for a question, those of a wait --idle for
// any ended turn, and those of a plain wait not at all. With the log left off a wait --stall, a builder
// that asks while herdr gives no word is found only once its age reaches stall_minutes.
func TestWaitStallPollReadsTheLog(t *testing.T) {
	c := waitAskedCall(t, "working", "Should I?")
	for _, tc := range []struct {
		since         string
		idle          bool
		log, question bool
	}{
		{"1", false, true, true},
		{"1", true, true, false},
		{"", true, true, false},
		{"", false, false, false},
	} {
		w := pollLoopWatch(c, pollLoopAsk{name: "s", log: c.frame.agentsLog, projects: c.frame.claudeProjects, since: tc.since, idle: tc.idle})
		if (w.Log != nil) != tc.log || tc.log && w.Question != tc.question {
			t.Errorf("since %q, idle %v: a log %v, a question %v; want %v, %v", tc.since, tc.idle, w.Log != nil, w.Question, tc.log, tc.question)
			continue
		}
		if tc.log && w.Log() != c.frame.claudeProjects+"/x/sess-q.jsonl" {
			t.Errorf("since %q, idle %v: the log is %q", tc.since, tc.idle, w.Log())
		}
	}
}

// waitAskedOver rewrites waitAskedCall's session log to one ended turn with no background task.
func waitAskedOver(t *testing.T, c *call) string {
	t.Helper()
	log := c.frame.project + "/projects/x/sess-q.jsonl"
	over := `{"type":"assistant","message":{"model":"claude-opus-5-5","stop_reason":"end_turn","content":[{"type":"text","text":"All done."}]}}` + "\n"
	if err := os.WriteFile(log, []byte(over), 0o644); err != nil {
		t.Fatal(err)
	}
	return log
}

// A builder whose turn is over with nothing live ends a plain wait at its first read with herdr's word,
// though its session still reads busy. One herdr reads working holds the wait to its timeout.
func TestWaitPlainEndsOnAFinishedBuilder(t *testing.T) {
	for _, tc := range []struct {
		herdr, out string
		code       int
	}{
		{"done", "done\n", 0},
		{"idle", "idle\n", 0},
		{"working", "busy\n", 1},
	} {
		t.Run(tc.herdr, func(t *testing.T) {
			c := waitAskedCall(t, tc.herdr, "", "s", "700")
			waitAskedOver(t, c)
			code := waitOther(c, func(int) {})
			out, errs := c.stdout.(*bytes.Buffer).String(), c.stderr.(*bytes.Buffer).String()
			if code != tc.code || out != tc.out || errs != "" {
				t.Errorf("exit %d, stdout %q, stderr %q; want %d, %q and no stderr", code, out, errs, tc.code, tc.out)
			}
		})
	}
}

// waitAskedNudgeStub is waitAskedStub where the session reads idle until herdr takes a prompt, then
// busy; the prompt reaches the session log ($WAIT_ASKED_LOG) only during the next agent wait. gh lists
// no PR.
const waitAskedNudgeStub = `#!/usr/bin/env bash
d="$(dirname "$0")"
case "${0##*/} $1 $2" in
  "herdr agent list") echo '{"result":{"agents":[{"name":"s","agent_status":"idle","pane_id":"w1:p7"}]}}' ;;
  "herdr agent read") echo '> ' ;;
  "herdr agent prompt") echo busy > "$d/session"; echo '{"result":{"agent":{"agent_status":"working"}}}' ;;
  "herdr agent wait") sleep 0.1; echo '{"type":"user","message":{"content":"carry on"}}' >> "$WAIT_ASKED_LOG"
    echo '{"error":{"code":"timeout","message":"timed out"}}' >&2; exit 1 ;;
  "claude agents --json") echo '[{"sessionId":"sess-q","status":"'"$(cat "$d/session")"'"}]' ;;
  "gh pr list") echo 0 ;;
  *) exit 1 ;;
esac
`

// Just after a plain wait's own nudge the session reads busy while its log still ends on the old turn.
// The wait must not end on that turn: it waits on the new one, here to its timeout.
func TestWaitPlainHoldsAfterItsNudge(t *testing.T) {
	c := waitAskedCall(t, "idle", "", "s", "900")
	t.Setenv("WAIT_ASKED_LOG", waitAskedOver(t, c))
	bin, _, _ := strings.Cut(os.Getenv("PATH"), ":")
	for name, text := range map[string]string{"herdr": waitAskedNudgeStub, "claude": waitAskedNudgeStub, "gh": waitAskedNudgeStub, "session": "idle"} {
		writeExecutable(t, filepath.Join(bin, name), text)
	}
	for _, args := range [][]string{{"init", "-q"}, {"remote", "add", "origin", "https://github.com/o/r"}} {
		if out, err := exec.Command("git", append([]string{"-C", c.frame.project}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	c.frame.settings = append(c.frame.settings, setting{key: "goal", value: "off"})
	code := waitOther(c, func(int) {})
	out, errs := c.stdout.(*bytes.Buffer).String(), c.stderr.(*bytes.Buffer).String()
	const nudged = "swarm: s: you are idle and story/s has no PR; told it to carry on (1/3)\n"
	if code != 1 || out != "busy\n" || errs != nudged {
		t.Errorf("exit %d, stdout %q, stderr %q; want 1, busy and %q", code, out, errs, nudged)
	}
}

// waitAskedClaimStub is herdr and claude as waitAskedStub, where herdr lists what the file list holds. Each
// agent wait first copies the claim ($WAIT_ASKED_CLAIM) to the file claimed, then puts list.next, when there
// is one, in list's place, and takes $WAIT_ASKED_STORY off the board. Claude reads the session busy, and with
// list.idle puts that in list's place first and reads the session idle.
const waitAskedClaimStub = `#!/usr/bin/env bash
d="$(dirname "$0")"
case "${0##*/} $1 $2" in
  "herdr agent list") cat "$d/list" ;;
  "herdr agent read") echo '> ' ;;
  "herdr agent wait") cp "$WAIT_ASKED_CLAIM" "$d/claimed"; [ ! -e "$d/list.next" ] || mv "$d/list.next" "$d/list"
    [ -z "$WAIT_ASKED_STORY" ] || rm -f "$WAIT_ASKED_STORY"
    sleep 0.1; echo '{"error":{"code":"timeout","message":"timed out"}}' >&2; exit 1 ;;
  "claude agents --json") if [ -e "$d/list.idle" ]; then mv "$d/list.idle" "$d/list"; echo idle > "$d/session"; fi
    echo '[{"sessionId":"sess-q","status":"'"$(cat "$d/session")"'"}]' ;;
  *) exit 1 ;;
esac
`

// A wait --stall holds .swarm/stall-waits/<agent>@<pane> with its pid while it runs, and drops it as it ends.
// One that finds another's there exits 7 naming that pid, asks herdr for no wait and leaves the claim. One
// whose builder is retired, closed or off the board exits 6 on its next look, saying so, and one whose
// builder's turn is over exits 0. If the entry skips
// the claim, or names it for another agent or pane, or loses an end, a row goes red.
func TestWaitStallClaimAndEnds(t *testing.T) {
	list := func(name, status string) string {
		return `{"result":{"agents":[{"name":"` + name + `","agent_status":"` + status + `","pane_id":"w1:p7"}]}}`
	}
	other := strconv.Itoa(os.Getppid())
	for _, tc := range []struct {
		name, held string // held: the pid in the claim as the wait starts
		next, idle string // herdr's list after the first wait, and once the session reads idle
		offBoard   bool
		code       int
		out        string
	}{
		{name: "it runs to its timeout", code: 1, out: "busy\n"},
		{name: "another holds the claim", held: other, code: 7,
			out: "already waiting: a wait --stall on s from this pane already runs as pid " + other + "; act on its line when it ends\n"},
		{name: "its builder retired", next: list("s-done", "working"), code: 6, out: "ended: s was retired as s-done\n"},
		{name: "its builder's pane closed", next: `{"result":{"agents":[]}}`, code: 6, out: "ended: s was closed (herdr lists no agent in its pane w1:p7)\n"},
		{name: "its builder retired as its session went idle", idle: list("s-done", "idle"), code: 6, out: "ended: s was retired as s-done\n"},
		{name: "its turn is over with nothing live", next: list("s", "done"), out: "done\n"},
		{name: "its story left the board", offBoard: true, code: 6, out: "ended: its story s has left the board\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			timeout := "20000"
			if tc.code == 1 {
				timeout = "500"
			}
			c := waitAskedCall(t, "working", "The tests run in the background.", "--stall", "s", timeout)
			c.frame.env[waitPaneEnv] = "w1:p1"
			bin, _, _ := strings.Cut(os.Getenv("PATH"), ":")
			writeExecutable(t, bin+"/herdr", waitAskedClaimStub)
			writeExecutable(t, bin+"/claude", waitAskedClaimStub)
			tellWrite(t, bin+"/list", list("s", "working"))
			tellWrite(t, bin+"/session", "busy\n")
			for file, text := range map[string]string{"/list.next": tc.next, "/list.idle": tc.idle} {
				if text != "" {
					tellWrite(t, bin+file, text)
				}
			}
			if tc.code == 0 {
				waitAskedOver(t, c)
			}
			claim := c.frame.project + "/.swarm/stall-waits/s@w1_p1"
			t.Setenv("WAIT_ASKED_CLAIM", claim)
			t.Setenv("WAIT_ASKED_STORY", "")
			if tc.offBoard {
				t.Setenv("WAIT_ASKED_STORY", c.frame.board+"/stories/s.md")
			}
			during, after := strconv.Itoa(os.Getpid())+"\n", ""
			if tc.held != "" {
				during, after = "", tc.held+"\n"
				tellWrite(t, claim, after)
			}
			if tc.idle != "" {
				during = "" // it ends before herdr waits
			}
			code := waitOther(c, func(int) {})
			out, errs := c.stdout.(*bytes.Buffer).String(), c.stderr.(*bytes.Buffer).String()
			if code != tc.code || out != tc.out || errs != "" {
				t.Errorf("exit %d, stdout %q, stderr %q; want %d, %q and no stderr", code, out, errs, tc.code, tc.out)
			}
			if got, _ := os.ReadFile(bin + "/claimed"); string(got) != during {
				t.Errorf("the claim held %q while herdr waited, want %q", got, during)
			}
			if got, _ := os.ReadFile(claim); string(got) != after {
				t.Errorf("the claim holds %q once the wait ended, want %q", got, after)
			}
		})
	}
}
