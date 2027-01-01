package main

// The cases of the bash tests of tell's queue, notes and wakes that no other Go test holds. Each runs this
// checkout's bin/swarm.sh over stubs of herdr, claude and gh, with this test binary as the swarm binary, so
// the checks a tell leaves behind and the tells they send are the real ones.

import (
	"errors"
	"fmt"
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
)

// movedTellHerdr is herdr over the files beside its bin/. It lists agents' lines, `<name> <pane> <status>
// [<session>]`, a _ in a status read as a space, and logs each call to calls, each prompt to keys.log,
// each idle report to reports.log and each pane wait --lead reads to lead-reads. A report makes live, which refuses each prompt while it reads blocked,
// idle. A file turns on each failure:
//   - listfail: no agent list; childreplace: none for a queued tell's own run either, whose tell on its way
//     goes, as when a newer one replaces it
//   - stamp-at holding `<n> <path>`: the nth list writes a time to path, as another note's wake does, a minute
//     ahead so that no slow run outlives the case's one second
//   - promptfail: a prompt fails; nosend: a prompt is taken with no status given, and with takes too, its
//     text is appended to the session log takes names
//   - goalwait: a prompt taken leaves the session waiting
//   - childstate: a queued tell's own run finds Claude Code's sessions as this file lists them
const movedTellHerdr = `#!/bin/sh
F="${0%/bin/herdr}"
echo "$*" >> "$F/calls"
case "$1 $2" in
  "agent list")
    if [ -f "$F/stamp-at" ]; then read -r n path < "$F/stamp-at"
      [ "$(grep -c '^agent list' "$F/calls")" != "$n" ] || echo $(($(date +%s) + 60)) > "$path"; fi
    [ ! -f "$F/listfail" ] || exit 1
    if [ -f "$F/childreplace" ] && [ -n "$SWARM_TELL_QUEUED" ]; then rm -f "$F"/proj/.swarm/tells/*.sending.*; exit 1; fi
    if [ -f "$F/childstate" ] && [ -n "$SWARM_TELL_QUEUED" ]; then mv "$F/childstate" "$F/claude.json"; fi
    awk 'BEGIN { printf "{\"result\":{\"agents\":[" }
      { gsub("_", " ", $3); printf "%s{\"name\":\"%s\",\"pane_id\":\"%s\",\"agent_status\":\"%s\"", (NR > 1 ? "," : ""), $1, $2, $3
        if (NF > 3) printf ",\"agent_session\":{\"value\":\"%s\"}", $4; printf "}" }
      END { print "]}}" }' "$F/agents" ;;
  "agent get") printf '{"result":{"agent":{"agent_status":"%s"}}}\n' "$(awk -v p="$3" '$2 == p { print $3 }' "$F/agents")" ;;
  "agent read") [ -z "$MOVED_TELL_LEAD" ] || echo "$3" >> "$F/lead-reads"
    cat "$F/screen" ;;
  "agent wait") echo '{"result":{"agent":{"agent_status":"done"}}}' ;;
  "agent prompt") [ ! -f "$F/promptfail" ] || exit 1
    if [ "$(cat "$F/live" 2>/dev/null)" = blocked ]; then echo '{"error":{"code":"agent_blocked","message":"agent is blocked"}}' >&2; exit 1; fi
    echo "$*" >> "$F/keys.log"
    if [ -f "$F/takes" ]; then cat "$F/took" >> "$(cat "$F/takes")"; fi
    [ -f "$F/nosend" ] || echo '{"result":{"agent":{"agent_status":"working"}}}'
    [ ! -f "$F/goalwait" ] || echo '[{"sessionId":"sb","status":"waiting","waitingFor":"permission prompt"}]' > "$F/claude.json" ;;
  "agent send-keys"|"pane send-keys"|"pane send-text"|"pane run") echo "$*" >> "$F/keys.log" ;;
  "pane report-agent") echo "$*" >> "$F/reports.log"; echo idle > "$F/live" ;;
esac
`

// movedTellClaude goes before tellTestClaude: Claude Code 2.1 exits 1 from a folder that was removed.
const movedTellClaude = "#!/usr/bin/env bash\n[ -d \"$(/bin/pwd -P 2>/dev/null)\" ] || exit 1\n"

// movedTellPs is ps, a process list of every process keeping only this fixture's, by its folder or by the
// token its tell's check runs with: another test's tell to its own b1 would make this b1 look busy to wait --lead.
const movedTellPs = `#!/bin/sh
F="${0%/bin/ps}" PATH="${PATH#*:}"
case " $* " in *" -A "*|*" -ax"*) own=$(awk '{ print $2 }' "$F"/proj/.swarm/tells/*.later 2>/dev/null)
  ps "$@" | grep -F -e "$F" -e "${own:-$F}"; exit 0 ;; esac
exec ps "$@"
`

const (
	movedTellQueued = "queued: b1 (busy); delivered when its turn ends, so do not tell it again"
	movedTellBound  = 60 * time.Second
	// movedTellTurnEnded is a session log's last entry once its turn ended.
	movedTellTurnEnded = `{"type":"assistant","message":{"model":"claude-opus-5-5","stop_reason":"end_turn","content":[{"type":"text","text":"x"}]}}` + "\n"
	movedTellToolCall  = `{"type":"assistant","message":{"stop_reason":"tool_use","content":[{"type":"tool_use","id":"t2","name":"Bash","input":{"command":"make test"}}]}}` + "\n"
)

// movedTellFx is one case's project under root, with the stubs' files beside it.
type movedTellFx struct {
	t                         *testing.T
	root, proj, queue, events string
	held, hold                *os.File // a pipe, whose write end hold every process of the case inherits
}

// movedTellSetup makes a project whose agents.tsv and tab record hold b1, a Claude builder of session sb in
// pane w:9, busy. The case ends once every process it started has, as in tellRunMain.
func movedTellSetup(t *testing.T) *movedTellFx {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	tellMust(t, err)
	f := &movedTellFx{t: t, root: root, proj: filepath.Join(root, "proj")}
	f.queue, f.events = filepath.Join(f.proj, ".swarm", "tells"), filepath.Join(f.proj, ".swarm", "events.tsv")
	for _, d := range []string{"bin", "home", "tmp", "repos", "proj/docs/epics", "proj/docs/stories", "proj/.swarm/state"} {
		tellMust(t, os.MkdirAll(filepath.Join(root, d), 0o755))
	}
	for name, text := range map[string]string{"herdr": movedTellHerdr, "ps": movedTellPs, "claude": movedTellClaude + tellTestClaude, "gh": "#!/bin/sh\nexit 1\n",
		"swarm.sh": "#!/bin/sh\nexec bash '" + watchTestSwarm(t) + "' \"$@\"\n"} {
		writeExecutable(t, filepath.Join(root, "bin", name), text)
	}
	if out, err := exec.Command("git", "-C", f.proj, "init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("git init: %v: %s", err, out)
	}
	f.write("proj/.claude/swarm/config", "")
	f.write("proj/docs/epics/e.md", "---\nstatus: active\n---\n")
	f.write("proj/.swarm/state/b1", "w:9 b1\n")
	f.write("proj/.swarm/agents.tsv", movedTellAgent("code", "b1", "claude", "sb"))
	f.screen("empty-box.txt")
	f.busy()
	f.pipe()
	t.Cleanup(func() {
		later, _ := filepath.Glob(f.queue + "/*.later")
		for _, l := range later {
			_ = os.Remove(l) // a check still looking ends once its .later is gone
		}
		f.ended()
	})
	return f
}

// pipe gives the processes the case starts from here on a new pipe to inherit.
func (f *movedTellFx) pipe() {
	f.t.Helper()
	var err error
	f.held, f.hold, err = os.Pipe()
	tellMust(f.t, err)
}

// ended waits for every process the case started to end, as the pipe reads to its end only then.
func (f *movedTellFx) ended() {
	f.t.Helper()
	_ = f.hold.Close()
	_ = f.held.SetReadDeadline(time.Now().Add(movedTellBound))
	if _, err := io.Copy(io.Discard, f.held); err != nil {
		f.t.Errorf("a process this case started still runs %s on: %v", movedTellBound, err)
	}
	_ = f.held.Close()
}

// movedTellAgent is an agents.tsv line.
func movedTellAgent(role, name, kind, session string) string {
	return "2026-10-27\t" + role + "\t" + name + "\t" + kind + "\topus\thigh\t" + session + "\n"
}

// write puts text in rel whole: it writes a file beside the case's stubs and renames it over rel, as a
// write in place is empty for a moment, and a check that reads herdr's agents then sees no b1 and hands
// its tell to the lead as no longer in its pane.
func (f *movedTellFx) write(rel, text string) {
	f.t.Helper()
	path := filepath.Join(f.root, rel)
	tellMust(f.t, os.MkdirAll(filepath.Dir(path), 0o755))
	tmp, err := os.CreateTemp(f.root, "write")
	tellMust(f.t, err)
	_, err = tmp.WriteString(text)
	tellMust(f.t, errors.Join(err, tmp.Chmod(0o644), tmp.Close()))
	tellMust(f.t, os.Rename(tmp.Name(), path))
}

// read is rel's text, "" when it is missing.
func (f *movedTellFx) read(rel string) string {
	data, _ := os.ReadFile(filepath.Join(f.root, rel))
	return string(data)
}

func (f *movedTellFx) remove(rel string) { _ = os.RemoveAll(filepath.Join(f.root, rel)) }

// screen makes the pane read one of tests/fixtures/panes.
func (f *movedTellFx) screen(name string) {
	f.t.Helper()
	text, err := os.ReadFile(filepath.Join(tellRepo(f.t), "tests", "fixtures", "panes", name))
	tellMust(f.t, err)
	f.write("screen", string(text))
}

// status makes Claude Code list session sid with status, and herdr's list the lines agents.
func (f *movedTellFx) status(sid, status, agents string) {
	f.write("agents", agents+"\n")
	// The rename keeps a check's read of it whole.
	f.write("claude.new", `[{"sessionId":"`+sid+`","status":"`+status+`","waitingFor":"dialog open"}]`)
	tellMust(f.t, os.Rename(filepath.Join(f.root, "claude.new"), filepath.Join(f.root, "claude.json")))
}

func (f *movedTellFx) busy() { f.status("sb", "busy", "b1 w:9 working") }
func (f *movedTellFx) idle() { f.status("sb", "idle", "b1 w:9 idle") }

// command is name with args in dir, over the case's stubs: a queued tell's check looks every 50 ms (a note
// takes whole seconds, so its cases give 1), and swarm.sh's own naps run at a hundredth.
func (f *movedTellFx) command(dir string, extra []string, name string, args ...string) *exec.Cmd {
	cmd := exec.Command(name, args...)
	env := slices.DeleteFunc(tellEnv(f.root), func(kv string) bool {
		return strings.HasPrefix(kv, "SWARM_STORY=") || strings.HasPrefix(kv, "SWARM_SLEEP_SCALE=") || strings.HasPrefix(kv, "HERDR_SOCKET_PATH=")
	})
	cmd.Env = append(env, "CLAUDE_CODE_USE_BEDROCK=", "SWARM_SLEEP_SCALE=0.01", tellWakeVar+"=0.05", "TMPDIR="+filepath.Join(f.root, "tmp"))
	cmd.Env = append(cmd.Env, extra...)
	cmd.Dir, cmd.ExtraFiles = dir, []*os.File{f.hold}
	return cmd
}

// swarm runs `swarm.sh args` in the project with extra variables, and gives what it printed on stdout and
// stderr, less the last newline, and its exit code.
func (f *movedTellFx) swarm(extra []string, args ...string) (string, int) {
	f.t.Helper()
	return f.run(f.command(f.proj, extra, "bash", append([]string{watchTestSwarm(f.t)}, args...)...))
}

func (f *movedTellFx) run(cmd *exec.Cmd) (string, int) {
	f.t.Helper()
	// A file, not a pipe: a check left behind would hold a pipe open.
	out, err := os.CreateTemp(f.root, "out")
	tellMust(f.t, err)
	defer func() { _ = out.Close() }()
	cmd.Stdout, cmd.Stderr = out, out
	if exit := (*exec.ExitError)(nil); !errors.As(cmd.Run(), &exit) && cmd.ProcessState == nil {
		f.t.Fatalf("%q did not start", cmd.Args)
	}
	text, err := os.ReadFile(out.Name())
	tellMust(f.t, err)
	return strings.TrimSuffix(string(text), "\n"), cmd.ProcessState.ExitCode()
}

// tell tells name text as kind.
func (f *movedTellFx) tell(name, kind, text string) (string, int) {
	f.t.Helper()
	f.write("msg", text+"\n")
	return f.swarm(nil, "tell", name, kind, filepath.Join(f.root, "msg"))
}

// queued tells b1 text as findings while it is busy, and fails unless the tell was queued.
func (f *movedTellFx) queued(text string) {
	f.t.Helper()
	if out, code := f.tell("b1", "findings", text); code != 0 || out != movedTellQueued {
		f.t.Fatalf("a tell to a busy b1 ended %d with %q, want it queued", code, out)
	}
}

// until waits for ok, and fails the case with what when it does not come.
func (f *movedTellFx) until(what string, ok func() bool) {
	f.t.Helper()
	for end := time.Now().Add(movedTellBound); !ok(); time.Sleep(20 * time.Millisecond) {
		if time.Now().After(end) {
			f.t.Fatalf("not in %s: %s; events:\n%s", movedTellBound, what, f.read("proj/.swarm/events.tsv"))
		}
	}
}

// settle waits for the check a tell left to end. Its .later goes before it lets go of its lock, so only the
// end of its process says it holds none; a lock it leaves behind stays for the case to see.
func (f *movedTellFx) settle() {
	f.t.Helper()
	f.ended()
	f.pipe()
}

// prompts is how many prompts went to pane.
func (f *movedTellFx) prompts(pane string) int {
	return strings.Count("\n"+f.read("keys.log"), "\nagent prompt "+pane+" ")
}

// logged is each events.tsv outcome of command for target, its version field cut.
func (f *movedTellFx) logged(command, target string) []string {
	var got []string
	for l := range strings.Lines(f.read("proj/.swarm/events.tsv")) {
		if c := strings.Split(strings.TrimSpace(l), "\t"); len(c) == 5 && c[1] == command && c[2] == target {
			got = append(got, tellVersion.ReplaceAllString(c[4], ""))
		}
	}
	return got
}

// left is the names in the queue that match pattern.
func (f *movedTellFx) left(pattern string) string {
	paths, _ := filepath.Glob(filepath.Join(f.queue, pattern))
	for i, p := range paths {
		paths[i] = filepath.Base(p)
	}
	return strings.Join(paths, " ")
}

// lead is the lines on a tell that one poll of wait --lead printed on stdout.
func (f *movedTellFx) lead() string {
	f.t.Helper()
	out, err := f.command(f.proj, []string{"MOVED_TELL_LEAD=1"}, "bash", watchTestSwarm(f.t), "wait", "--lead", "0").Output()
	if exit := (*exec.ExitError)(nil); err != nil && !errors.As(err, &exit) {
		f.t.Fatal(err)
	}
	return strings.Join(regexp.MustCompile(`(?m)^tell .*\n`).FindAllString(string(out), -1), "")
}

// undelivered is the line wait --lead prints for b1's findings, its time cut: why, then the way out for one
// never sent, or, with arrived, for one that may have arrived.
func (f *movedTellFx) undelivered(why string, arrived bool) string {
	u := filepath.Join(f.queue, "b1.findings.undelivered")
	exit := "if it still applies, swarm.sh tell b1 findings " + u + ".md"
	if arrived {
		exit = "it may have arrived, so do as that says and never send it again as findings"
	}
	return "tell undelivered: b1 findings (" + why + "), exit: " + exit + "; then rm " + u + " " + u + ".md\n"
}

var (
	movedTellAt  = regexp.MustCompile(`(findings) at [0-9TZ:-]+ \(`)
	movedTellKey = regexp.MustCompile(`(?m)^(agent|pane) (prompt|send-keys|send-text|run) `) // a logged prompt goes on for lines
)

// expect fails the case unless got is want.
func (f *movedTellFx) expect(what string, got, want any) {
	f.t.Helper()
	if fmt.Sprint(got) != fmt.Sprint(want) {
		f.t.Errorf("%s:\n got %v\nwant %v", what, got, want)
	}
}

// If tell reads an agent's state or its pane otherwise, sends keys over a pane that is not clear, reports
// idle to herdr an agent herdr answers for, drops a refusal's reason or its state= field, refuses a tell to an
// agent waiting on a prompt or with no state in place of queueing it, or leaves a temp
// file, a row goes red. Each line of want is the tell's whole output.
func TestMovedTellByStateAndPane(t *testing.T) {
	const (
		dialog  = "queued: b1 (waiting on dialog open); its pane "
		waits   = "queued: b1 (waiting on a prompt); its pane "
		answer  = "; answer it (herdr agent read b1), and the tell is delivered when its turn ends, so do not tell it again"
		refused = "b1: herdr did not send it the brief: it is blocked on a question (agent_blocked); answer it, see herdr agent read b1"
		clear   = "b1: herdr listed it blocked, but its pane reads clear, so it was reported idle to herdr; sending again\n"
		look    = "; look at it (herdr agent read b1); delivered once it reads idle, so do not tell it again"
		final   = "; this refusal is final, so do not tell it again: "
		other   = "it is no story's builder, review agent or conductor, so no swarm.sh line names its exit: start it again with the command that started it, or tell the user"
	)
	none := movedTellAgent("code", "b1", "claude", "-")
	for _, c := range []struct {
		name, session, status, live, screen string
		agents, list                        string // agents.tsv and herdr's list, when not b1's
		die, state                          string // the refusal, and its state= field
		held                                string // a queued tell's line
		out                                 string // what a tell that is sent prints
		prompts, reports                    int
	}{
		{name: "waiting, an empty box", session: "waiting", status: "blocked", live: "blocked", out: clear + "told b1", prompts: 1, reports: 1},
		{name: "waiting, a no-break space in the box", session: "waiting", status: "blocked", live: "blocked", screen: "nbsp", out: clear + "told b1", prompts: 1, reports: 1},
		{name: "waiting, a permission prompt", session: "waiting", status: "blocked", live: "blocked", screen: "prompt.txt", held: dialog + "shows a prompt or dialog" + answer},
		{name: "waiting, typed text", session: "waiting", status: "blocked", live: "blocked", screen: "typed-box.txt", held: dialog + "shows text in the input box" + answer},
		{name: "waiting, a command", session: "waiting", status: "blocked", live: "blocked", screen: "mid-command-manual.txt", held: dialog + "shows a running command" + answer},
		{name: "waiting, manual mode", session: "waiting", status: "blocked", live: "blocked", screen: "manual.txt", held: dialog + "shows manual mode" + answer},
		{name: "waiting, the usage menu", session: "waiting", status: "blocked", live: "blocked", screen: "usage-dialog.txt", held: dialog + "shows no input box" + answer},
		{name: "waiting, no text", session: "waiting", status: "blocked", live: "blocked", screen: "none", held: dialog + "could not be read" + answer},
		{name: "waiting, a permission prompt herdr has not heard of", session: "waiting", status: "idle", screen: "prompt.txt", held: dialog + "shows a prompt or dialog" + answer},
		{name: "herdr's blocked, still so at the send", agents: none, status: "blocked", live: "blocked",
			die: refused + "; its pane reads clear, but herdr answers for it (no Claude session with a resume command on record), so no idle report was sent"},
		{name: "herdr's blocked, gone by the send", agents: none, status: "blocked", out: "told b1", prompts: 1},
		{name: "herdr's blocked, a permission prompt", agents: none, status: "blocked", screen: "prompt.txt", held: waits + "shows a prompt or dialog" + answer},
		{name: "a codex agent took the name", agents: movedTellAgent("code", "b1", "claude", "sb") + movedTellAgent("code", "b1", "codex", "-"), session: "idle", status: "blocked", live: "blocked",
			die: refused + "; its pane reads clear, but herdr answers for it (no Claude session with a resume command on record), so no idle report was sent"},
		{name: "idle, herdr still blocked", session: "idle", status: "blocked", live: "blocked", out: clear + "told b1", prompts: 1, reports: 1},
		{name: "idle, herdr blocked on a permission prompt", session: "idle", status: "blocked", live: "blocked", screen: "prompt.txt", die: refused + "; its pane shows a prompt or dialog"},
		{name: "gone", session: "none", status: "idle", state: "gone",
			die: "could not reach b1: its Claude session has ended (gone)" + final + "its pane w:9 is still open: read it (herdr agent read b1) and close it; after that, " + other},
		{name: "a state nobody knows", session: "weird", status: "idle", held: "queued: b1 (no state); Claude Code gives no state for its session (unknown)" + look},
		{name: "no agent holds the name", session: "idle", list: "b2 w:9 idle", die: "could not reach b1: no agent this project started holds the name" + final + other, state: "none"},
		{name: "herdr's unknown", agents: none, status: "unknown", held: "queued: b1 (no state); herdr gives no state for it (unknown)" + look},
		{name: "a status with a space", agents: none, status: "half_asleep", die: "could not reach b1 (status 'half asleep'): is its pane still open?", state: "herdr:half_asleep"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			f := movedTellSetup(t)
			f.status("sb", c.session, "b1 w:9 "+c.status)
			if c.session == "none" {
				f.write("claude.json", "[]")
			}
			if c.list != "" {
				f.write("agents", c.list+"\n")
			}
			if c.agents != "" {
				f.write("proj/.swarm/agents.tsv", c.agents)
			}
			f.write("live", c.live+"\n")
			resume := filepath.Join(f.root, "claude-config", "swarm-dev", "resume")
			f.write("claude-config/swarm-dev/resume/sb.argv", "python3\n-I\n"+resume+"/sb.py\nclaude\n--resume\nsb\n--model\nopus\n")
			switch c.screen {
			case "":
			case "none":
				f.write("screen", "")
			case "nbsp":
				box := regexp.MustCompile(`(?m)^❯ $`)
				if text := f.read("screen"); box.MatchString(text) {
					f.write("screen", box.ReplaceAllString(text, "❯\u00a0"))
				} else {
					t.Fatal("empty-box.txt has no empty prompt line")
				}
			default:
				f.screen(c.screen)
			}
			out, code := f.tell("b1", "nudge", "carry on with the brief")
			want, wantCode, outcome, entry := c.out, 0, "ok", ""
			if c.held != "" {
				want, outcome, entry = c.held, c.held, "b1.nudge"
			}
			if c.die != "" {
				want, wantCode, outcome = "swarm: "+c.die, 1, c.die
			}
			if c.state != "" {
				outcome += " ~~ state=" + c.state
			}
			f.expect("the output", out, want)
			f.expect("the exit code", code, wantCode)
			f.expect("the queued tell", f.left("b1.nudge"), entry)
			f.expect("the tell:nudge outcomes", f.logged("tell:nudge", "b1"), []string{outcome})
			f.expect("the prompts, and every key sent", []int{f.prompts("w:9"), len(movedTellKey.FindAllString(f.read("keys.log"), -1))}, []int{c.prompts, c.prompts})
			f.expect("the reports", strings.Count(f.read("reports.log"), "\n"), c.reports)
			if c.reports > 0 {
				report := regexp.MustCompile(`^pane report-agent w:9 --source swarm --agent claude --state idle --seq [0-9]+ --agent-session-id sb -- python3 -I ` +
					regexp.QuoteMeta(resume) + `/sb\.py claude --resume sb --model opus\n$`)
				if got := f.read("reports.log"); !report.MatchString(got) { // loose-match: ok the resume folder is quoted
					t.Errorf("herdr was told %q, want b1 idle with its session and resume command", got)
				}
				f.expect("the incidents", f.logged("incident", "b1"), []string{"stale-blocked: herdr listed it blocked with its pane clear; reported idle ~~ slug=b1 role=code"})
			}
			if tmp, _ := os.ReadDir(filepath.Join(f.root, "tmp")); len(tmp) != 0 {
				t.Errorf("the tell left %v in TMPDIR", tmp)
			}
		})
	}
}

// movedTellConductor makes conduct-e the agent in pane w:7, a Claude conductor of session sc that Claude Code
// lists with status, and gives its inbox's path less .md, under the root.
func movedTellConductor(f *movedTellFx, status string) string {
	f.t.Helper()
	f.write("proj/.swarm/state/tab", "w:7 conduct-e\n")
	f.write("proj/.swarm/agents.tsv", movedTellAgent("conduct", "conduct-e", "claude", "sc"))
	f.status("sc", status, "conduct-e w:7 working sc")
	return "proj/.swarm/inbox/conduct-e"
}

// movedTellNote notes conduct-e, its later check due a second on.
func movedTellNote(f *movedTellFx, extra ...string) string {
	f.t.Helper()
	f.write("note", "start s2 first\n")
	out, code := f.swarm(append([]string{tellWakeVar + "=1"}, extra...), "tell", "conduct-e", "note", filepath.Join(f.root, "note"))
	f.expect("the note's exit code", code, 0)
	return out
}

// If tell reads the conductor's state, session, background tasks, .upgrade or lock otherwise, or
// the check it leaves wakes one it must not, or misses one whose inbox is still there, a row goes red. The
// conductor never reads its inbox here, so one that may be woken gets the note's prompt and the check's.
func TestMovedTellNoteWakes(t *testing.T) {
	const log = "claude-config/projects/p/sc.jsonl"
	const warn = "\nwarning: conduct-e was not prompted to read its inbox"
	bg := func(command string) string { // command live in the background, a check-in on it after the turn's end
		return `{"type":"assistant","message":{"content":[{"type":"tool_use","id":"t9","name":"Bash","input":{"command":"` + command + `","run_in_background":true}}],"stop_reason":"tool_use"}}
{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"t9","content":"Command running in background with ID: b9"}]},"toolUseResult":{"backgroundTaskId":"b9"}}
` + movedTellTurnEnded + `{"type":"user","message":{"content":"<task-notification><task-id>b9</task-id></task-notification>"}}
`
	}
	upgrade := func(age time.Duration) func(*movedTellFx, string) {
		return func(f *movedTellFx, inbox string) {
			f.write(inbox+".upgrade", "")
			at := time.Now().Add(-age)
			tellMust(f.t, os.Chtimes(filepath.Join(f.root, inbox+".upgrade"), at, at))
		}
	}
	for _, c := range []struct {
		name, status string
		setup        func(f *movedTellFx, inbox string)
		warned       string
		woken        bool // the note's own prompt went
		prompts      int  // with the check's, once it ended
	}{
		{name: "idle", status: "idle", woken: true, prompts: 2},
		{name: "mid-turn", status: "busy"},
		{name: "busy, its turn over", status: "busy", woken: true, prompts: 2,
			setup: func(f *movedTellFx, _ string) { f.write(log, movedTellTurnEnded) }},
		{name: "busy, its turn over before two system entries, no session from herdr", status: "busy", woken: true, prompts: 2,
			setup: func(f *movedTellFx, _ string) {
				f.write("agents", "conduct-e w:7 working\n")
				f.write(log, movedTellTurnEnded+`{"type":"system","subtype":"stop_hook_summary","isSidechain":false}`+"\n"+`{"type":"system","subtype":"turn_duration","isSidechain":false}`+"\n")
			}},
		{name: "in a tool call, no session from herdr", status: "busy",
			setup: func(f *movedTellFx, _ string) {
				f.write("agents", "conduct-e w:7 working\n")
				f.write(log, movedTellToolCall)
			}},
		{name: "no session anywhere, herdr working", status: "busy",
			setup: func(f *movedTellFx, _ string) {
				f.write("agents", "conduct-e w:7 working\n")
				f.write("proj/.swarm/agents.tsv", movedTellAgent("conduct", "conduct-e", "codex", "-"))
				f.write(log, movedTellTurnEnded)
			}},
		{name: "between turns, only its watch live", status: "busy", woken: true, prompts: 2,
			setup: func(f *movedTellFx, _ string) {
				f.write("agents", "conduct-e w:7 done sc\n")
				f.write(log, bg("swarm.sh watch --epic e"))
			}},
		{name: "between turns, a make test live", status: "busy",
			setup: func(f *movedTellFx, _ string) {
				f.write("agents", "conduct-e w:7 done sc\n")
				f.write(log, bg("make test"))
			}},
		{name: "another note woke it while this one read its state", status: "busy",
			setup: func(f *movedTellFx, inbox string) {
				f.write("agents", "conduct-e w:7 done sc\n")
				f.write(log, bg("swarm.sh watch --epic e"))
				f.write("stamp-at", "3 "+filepath.Join(f.root, inbox+".woke")+"\n") // between_turns' list, the last read before the lock
			}},
		{name: "paused for an upgrade 59 minutes ago", status: "idle", setup: upgrade(59 * time.Minute)},
		{name: "paused for an upgrade 61 minutes ago", status: "idle", setup: upgrade(61 * time.Minute), woken: true, prompts: 2},
		{name: "a killed tell's lock", status: "idle", woken: true, prompts: 2,
			setup: func(f *movedTellFx, inbox string) {
				lock, old := filepath.Join(f.root, inbox+".lock"), time.Now().Add(-time.Hour)
				tellMust(f.t, os.MkdirAll(lock, 0o755))
				tellMust(f.t, os.Chtimes(lock, old, old))
			}},
		{name: "a held lock", status: "idle", warned: " (<inbox>.lock is held); it reads it after its wait",
			setup: func(f *movedTellFx, inbox string) {
				tellMust(f.t, os.MkdirAll(filepath.Join(f.root, inbox+".lock"), 0o755))
			}},
		{name: "a prompt that fails", status: "idle", warned: "; it reads it after its wait",
			setup: func(f *movedTellFx, _ string) { f.write("promptfail", "") }},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			f := movedTellSetup(t)
			inbox := movedTellConductor(f, c.status)
			if c.setup != nil {
				tellMust(t, os.MkdirAll(filepath.Dir(filepath.Join(f.root, inbox)), 0o755))
				c.setup(f, inbox)
			}
			want := "noted conduct-e"
			if c.woken {
				want += ", and prompted it to read its inbox now"
			}
			if c.warned != "" {
				want = strings.TrimPrefix(warn, "\n") + strings.ReplaceAll(c.warned, "<inbox>", filepath.Join(f.root, inbox)) + "\n" + want
			}
			f.expect("the note's line", movedTellNote(f), want)
			f.expect("the notes in the inbox", strings.Count(f.read(inbox+".md"), "\nstart s2 first\n"), 1)
			f.settle()
			f.expect("the prompts once the check ended", f.prompts("w:7"), c.prompts)
		})
	}
}

// If the check a note leaves ends with its sender's process group or folder, or wakes a conductor before its
// turn is over, this goes red.
func TestMovedTellNoteOutlivesItsSender(t *testing.T) {
	t.Parallel()
	f := movedTellSetup(t)
	inbox := movedTellConductor(f, "busy")
	f.write("note", "start s2 first\n")
	from := filepath.Join(f.root, "from")
	tellMust(t, os.Mkdir(from, 0o755))
	// The sender's folder goes before it tells, and its shell stays up after, as a pane does.
	script := `rmdir "$1" && bash "$2" tell conduct-e note "$3" && : > "$4" && exec sleep 60`
	cmd := f.command(from, []string{tellWakeVar + "=3", "SWARM_PROJECT=" + f.proj}, "bash", "-c", script, "_",
		from, watchTestSwarm(t), filepath.Join(f.root, "note"), filepath.Join(f.root, "sent"))
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	tellMust(t, cmd.Start())
	defer func() { _ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }()
	f.until("the note", func() bool { _, err := os.Stat(filepath.Join(f.root, "sent")); return err == nil })
	tellMust(t, syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL))
	_ = cmd.Wait()
	f.expect("the notes in the inbox", strings.Count(f.read(inbox+".md"), "\nstart s2 first\n"), 1)
	f.expect("a prompt mid-turn", f.prompts("w:7"), 0)
	f.status("sc", "idle", "conduct-e w:7 idle sc")
	f.settle()
	f.expect("the prompts once its turn ended", f.prompts("w:7"), 1)
}

// If a note is headed with another name than its sender's pane gives, this goes red: a conductor's and a
// review agent's by their records, and the lead's for a builder's pane, a pane nobody recorded and none.
func TestMovedTellNoteNamesItsSender(t *testing.T) {
	t.Parallel()
	f := movedTellSetup(t)
	inbox := movedTellConductor(f, "busy")
	f.write("agents", "conduct-e w:7 working sc\nconduct-f w:5 working\nreview-s1 w:6 working\nconduct-x w:4 working\n")
	f.write("proj/.swarm/state/f", "w:5 conductor\n") // as the conduct entry records epic f's
	f.write("proj/.swarm/state/s1", "w:6 review-s1\nw:4 conduct-x\n")
	f.write("proj/.swarm/agents.tsv", movedTellAgent("conduct", "conduct-e", "claude", "sc")+movedTellAgent("conduct", "conduct-f", "claude", "sf")+
		movedTellAgent("review", "review-s1", "claude", "sr")+movedTellAgent("code", "conduct-x", "claude", "sx"))
	var want []string
	for _, c := range [][2]string{{"w:5", "conduct-f"}, {"w:6", "review-s1"}, {"w:4", "the lead"}, {"w:1", "the lead"}, {"", "the lead"}} {
		movedTellNote(f, "HERDR_PANE_ID="+c[0])
		want = append(want, "From "+c[1])
	}
	f.expect("the notes' headers", regexp.MustCompile(`(?m)^From [^(\n]*[^(\n ]`).FindAllString(f.read(inbox+".md"), -1), want)
}

// If tell stops confirming findings herdr gave no status for by the builder's session log, this goes red:
// one whose log takes them is told once, one whose log shows another tell's is sent them twice, and then
// they count as a round that was not taken up.
func TestMovedTellFindingsShownInTheSession(t *testing.T) {
	const log = "claude-config/projects/p/sb.jsonl"
	entry := func(text string) string {
		return `{"type":"user","message":{"content":"<pasted_content id=\"x\">\nFrom the conductor:\n\n` + text + `\n</pasted_content>"}}` + "\n"
	}
	for _, c := range []struct {
		name, took string
		prompts    int
		logged     string
	}{
		{"its log takes them", entry("start s2 first"), 1, "ok ~~ round=1 verdict=findings"},
		{"its log takes another tell", entry("review round 9"), 2, "b1: the brief was not taken up: herdr sent it the brief twice, and herdr reads it idle with no turn finished since; " +
			"see herdr agent read b1; the findings count as a round: read its pane (herdr agent read b1) and, if it shows they never arrived, " +
			"send them again as a nudge (swarm.sh tell b1 nudge <file>), which is not a round ~~ round=1 verdict=findings"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			f := movedTellSetup(t)
			f.write("proj/.claude/swarm/config", "goal = off\n")
			f.idle()
			f.write(log, entry("start s2 first")) // an earlier tell's
			f.write("nosend", "")
			f.write("took", c.took)
			f.write("takes", filepath.Join(f.root, log))
			out, code := f.tell("b1", "findings", "start s2 first")
			if told := out == "told b1" && code == 0; told != (c.prompts == 1) {
				t.Errorf("the tell ended %d with %q", code, out)
			}
			f.expect("the prompts", f.prompts("w:9"), c.prompts)
			f.expect("the tell:findings outcomes", f.logged("tell:findings", "b1"), []string{c.logged})
		})
	}
}

// movedTellRow is one tell queued for a busy b1: before runs first, then the tell, then after, and the check
// it left runs to its end.
type movedTellRow struct {
	name          string
	before, after func(f *movedTellFx)
	prompts       int
	left          string // what the queue holds of b1's findings then
	why           string // the undelivered line's reason, "" for no line
	arrived       bool   // its line says it may have arrived
	rounds        int    // the lines that count as a findings round
	check         func(f *movedTellFx)
}

// If the check a queued tell leaves sends it mid-turn, loses it, sends it twice, or hands it to the lead
// with the wrong reason or way out, a row goes red.
func TestMovedTellQueuedTellEnds(t *testing.T) {
	const log = "claude-config/projects/p/sb.jsonl"
	const sentMark = "b1.findings.sent"
	const undelivered = "b1.findings.undelivered b1.findings.undelivered.md"
	lists := func(f *movedTellFx) int { return strings.Count(f.read("calls"), "agent list\n") }
	rows := []movedTellRow{
		{name: "a tell a stopped check left on its way goes back and is sent", prompts: 2, left: sentMark, rounds: 1,
			after: func(f *movedTellFx) {
				f.write("proj/.swarm/tells/b1.nudge.sending.t5", "b1 w:9 conductor\nfix round back\n")
				f.idle()
			}},
		{name: "busy with its turn over is sent it and never mid-turn", prompts: 1, left: sentMark, rounds: 1,
			before: func(f *movedTellFx) {
				f.write(log, movedTellToolCall)
			},
			after: func(f *movedTellFx) {
				seen := lists(f)
				f.until("three looks", func() bool { return lists(f) >= seen+3 })
				f.expect("the prompts mid-turn", f.prompts("w:9"), 0)
				f.write(log, movedTellTurnEnded)
			}},
		{name: "sent and never shown taken up", prompts: 2, left: sentMark + " " + undelivered, rounds: 1, arrived: true,
			why: "b1: the brief was not taken up: herdr sent it the brief twice, and herdr reads it idle with no turn finished since; see herdr agent read b1; " +
				"the findings count as a round: read its pane (herdr agent read b1) and, if it shows they never arrived, send them again as a nudge (swarm.sh tell b1 nudge <file>), which is not a round",
			after: func(f *movedTellFx) { f.write("nosend", ""); f.idle() }},
		{name: "refused as blocked with its pane unreadable", left: sentMark + " " + undelivered,
			why: "b1: herdr did not send it the brief: it is blocked on a question (agent_blocked); answer it, see herdr agent read b1; its pane could not be read",
			after: func(f *movedTellFx) {
				f.write("screen", "")
				f.write("live", "blocked\n")
				f.idle()
			}},
		{name: "no agent list for five looks", left: undelivered, why: "herdr gave its check no agent list for 5 looks in a row, so it was never sent",
			after: func(f *movedTellFx) { f.write("listfail", "") }},
		{name: "replaced on its way while its delivery failed",
			after: func(f *movedTellFx) { f.write("childreplace", ""); f.idle() }},
		movedTellLocked("a step-up", "sonnet,opus,fable", 2),
		movedTellLocked("a top-rung hold", "sonnet,opus", 1),
		{name: "a top-rung hold takes them", left: sentMark, check: movedTellHeld,
			before: func(f *movedTellFx) {
				movedTellLadder(f, "sonnet,opus", 1)
				// A story a step-up could run on: a worktree, and no PR.
				f.write("proj/docs/stories/b1.md", "---\nkind: code\nstatus: ready\n---\n")
				tellMust(f.t, os.MkdirAll(filepath.Join(f.root, "proj-wt", "b1"), 0o755))
				_, _ = f.run(f.command(f.proj, nil, "git", "remote", "add", "origin", "https://github.com/o/proj.git"))
				writeExecutable(f.t, filepath.Join(f.root, "bin", "gh"), "#!/bin/sh\ncase \"$*\" in \"pr list\"*\"--state all\"*) echo '[]' ;; *) exit 1 ;; esac\n")
			},
			after: (*movedTellFx).idle},
	}
	for _, c := range rows {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			f := movedTellSetup(t)
			f.write("proj/.claude/swarm/config", "goal = off\n")
			if c.before != nil {
				c.before(f)
			}
			f.queued("fix round one")
			c.after(f)
			f.settle()
			f.remove("listfail")
			f.expect("the prompts", f.prompts("w:9"), c.prompts)
			f.expect("the queue", f.left("b1.*"), c.left)
			f.expect("the findings rounds", strings.Count(f.read("proj/.swarm/events.tsv"), "verdict=findings"), c.rounds)
			want := ""
			if c.why != "" {
				want = f.undelivered(c.why, c.arrived)
				f.expect("the undelivered text", f.read("proj/.swarm/tells/b1.findings.undelivered.md"), "fix round one\n")
			}
			f.expect("wait --lead's line", movedTellAt.ReplaceAllString(f.lead(), "$1 ("), want)
			if c.check != nil {
				c.check(f)
			}
		})
	}
}

// movedTellHeldStates are two states that queue a tell though b1 is not busy: the status Claude Code lists its
// session with, and how the tell's line starts.
var movedTellHeldStates = []struct{ status, says string }{
	{"waiting", "queued: b1 (waiting on dialog open); "},
	{"weird", "queued: b1 (no state); "},
}

// A tell its check sends to an idle b1, which waits on a question or gives no state by the time the tell reads
// it, is queued again for the same pane with the same bytes, and sent once b1 is idle. If that delivery is
// refused, counts as a try or loses the text, a row goes red.
func TestMovedTellQueuedMeetsAHeldState(t *testing.T) {
	for _, s := range movedTellHeldStates {
		t.Run(s.status, func(t *testing.T) {
			t.Parallel()
			const entry = "proj/.swarm/tells/b1.findings"
			f := movedTellSetup(t)
			f.write("proj/.claude/swarm/config", "goal = off\n")
			f.queued("fix round one")
			before := f.read(entry)
			f.screen("prompt.txt")
			f.write("childstate", `[{"sessionId":"sb","status":"`+s.status+`","waitingFor":"dialog open"}]`)
			f.idle()
			f.until("the delivery that met the state", func() bool { return len(f.logged("tell:findings", "b1")) == 2 })
			f.until("the tell back in the queue", func() bool { return f.read(entry) != "" })
			f.expect("the queued entry", f.read(entry), before)
			f.expect("its tries", f.left("b1.findings.tries"), "")
			f.expect("the prompts while it is held", f.prompts("w:9"), 0)
			if got := f.logged("tell:findings", "b1")[1]; !strings.HasPrefix(got, s.says) {
				t.Errorf("the delivery logged %q, want it to start %q", got, s.says)
			}
			f.screen("empty-box.txt")
			f.idle()
			f.settle()
			f.expect("the prompts once idle", f.prompts("w:9"), 1)
			f.expect("the queue", f.left("b1.*"), "b1.findings.sent")
		})
	}
}

// A tell queued for a b1 that waits on a question or gives no state is not sent to the pane b1 has moved to:
// the lead gets it with its text. If the check sends it there, or drops it unsaid, a row goes red.
func TestMovedTellHeldTellStaysOffANewPane(t *testing.T) {
	for _, s := range movedTellHeldStates {
		t.Run(s.status, func(t *testing.T) {
			t.Parallel()
			f := movedTellSetup(t)
			f.screen("prompt.txt")
			f.status("sb", s.status, "b1 w:9 idle")
			if out, code := f.tell("b1", "findings", "fix round one"); code != 0 || !strings.HasPrefix(out, s.says) {
				t.Fatalf("the tell ended %d with %q, want it queued", code, out)
			}
			f.write("proj/.swarm/state/b1", "w:10 b1\n")
			f.status("sb", s.status, "b1 w:10 idle")
			f.settle()
			f.expect("the prompts", []int{f.prompts("w:9"), f.prompts("w:10")}, []int{0, 0})
			f.expect("the lead's line", movedTellAt.ReplaceAllString(f.lead(), "$1 ("), f.undelivered("b1 is no longer in pane w:9", false))
			f.expect("the text kept", f.read("proj/.swarm/tells/b1.findings.undelivered.md"), "fix round one\n")
		})
	}
}

// movedTellLadder sets escalate_ladder to ladder, and logs prior findings rounds of b1's build.
func movedTellLadder(f *movedTellFx, ladder string, prior int) {
	f.write("proj/.claude/swarm/config", "goal = off\nescalate_ladder = "+ladder+"\n")
	var log string
	for r := range prior {
		log += fmt.Sprintf("2026-10-27T09:0%d:00Z\ttell:findings\tb1\t-\tok\n", r+1)
	}
	f.write("proj/.swarm/events.tsv", log)
}

// movedTellLocked is a tell due what, on ladder after prior rounds, while a step-up, restart or hold of b1
// holds the story's lock: it goes back in the queue, never to the lead, and is sent once the lock is gone.
func movedTellLocked(what, ladder string, prior int) movedTellRow {
	const lock = "proj/.swarm/locks/step-up-b1"
	return movedTellRow{name: "due " + what + " while the story's lock is held", prompts: 1, left: "b1.findings.sent", rounds: 1,
		before: func(f *movedTellFx) {
			movedTellLadder(f, ladder, prior)
			f.write(lock+"/pid", strconv.Itoa(os.Getpid())+"\n")
		},
		after: func(f *movedTellFx) {
			f.idle()
			refused := func() int { return strings.Count(f.read("proj/.swarm/events.tsv"), "of it is running") }
			f.until("two deliveries the lock refused, so the first put the tell back", func() bool { return refused() > 1 })
			f.expect("the prompts while the lock is held", f.prompts("w:9"), 0)
			f.expect("the lead's lines while the lock is held", f.left("*.undelivered"), "")
			f.write("proj/.claude/swarm/config", "goal = off\n")
			f.remove("proj/.swarm/locks")
		}}
}

// movedTellHeld wants b1 held for the lead, with the queued findings in its block and its kept file.
func movedTellHeld(f *movedTellFx) {
	f.expect("the block holds the findings", strings.Contains(f.read("proj/.swarm/escalated/b1"), "\nfix round one\n"), true)
	f.expect("the kept findings", f.read("proj/.swarm/briefs/b1.held-findings.md"), "fix round one\n")
	f.expect("the held event", f.logged("held", "b1"), []string{"ok (top-rung: findings round 2 on opus)"})
	state := f.read("proj/.swarm/board-state/stories/b1")
	f.expect("the story's state", regexp.MustCompile(`(?m)^(kind|held_for): .*$`).FindAllString(state, -1), []string{"kind: lead", "held_for: top-rung"})
}

// If findings that arrived and whose goal then failed count no round, or go to the lead as a tell to send
// again, this goes red.
func TestMovedTellQueuedGoalFails(t *testing.T) {
	t.Parallel()
	f := movedTellSetup(t)
	f.write("proj/.claude/swarm/config", "goal = 4\n")
	f.queued("fix round goal")
	f.write("goalwait", "")
	f.idle()
	f.settle()
	f.expect("the prompts", f.prompts("w:9"), 1)
	f.expect("the findings rounds", strings.Count(f.read("proj/.swarm/events.tsv"), "verdict=findings"), 1)
	u := filepath.Join(f.queue, "b1.findings.undelivered")
	got := f.lead()
	if !strings.HasPrefix(got, "tell goal failed: b1 findings at ") ||
		!strings.Contains(got, " (b1: the findings were delivered, but its builder is waiting on permission prompt, so no /goal was sent") ||
		!strings.HasSuffix(got, "), exit: the findings were delivered and count as a round, and only their goal failed, so never send them again; then rm "+u+" "+u+".md\n") {
		t.Errorf("wait --lead printed %q, want one tell goal failed: line that says never to send them again", got)
	}
}

// If wait --lead leaves the lead without a tell whose check died, says one a delivery claimed was never sent,
// or gives a claimed one's line over a newer one's queued behind it, a row goes red.
func TestMovedTellStoppedCheckGoesToTheLead(t *testing.T) {
	const never = "its queue's check has stopped (its process ended: a closed pane, a restart or a plugin update), so it was never sent"
	claimed := func(f *movedTellFx) {
		f.write("proj/.swarm/tells/b1.findings.claimed.t3", "b1 w:9 conductor\nfix round claimed\n")
	}
	for _, c := range []struct {
		name    string
		setup   func(f *movedTellFx)
		why     string
		arrived bool
		text    string
	}{
		{"killed", func(f *movedTellFx) {
			f.queued("fix round stranded")
			later := strings.Fields(f.read("proj/.swarm/tells/b1.later"))
			pid, err := strconv.Atoi(later[len(later)-1])
			tellMust(f.t, err)
			tellMust(f.t, syscall.Kill(pid, syscall.SIGKILL))
			f.until("the check's death", func() bool { return !bridgeAlive(pid) })
		}, never, false, "fix round stranded\n"},
		{"claimed", claimed, "its check stopped while a delivery of it ran, so b1 may or may not have the brief", true, "fix round claimed\n"},
		{"claimed with a newer one queued", func(f *movedTellFx) {
			claimed(f)
			f.write("proj/.swarm/tells/b1.findings", "b1 w:9 conductor\nfix round newer\n")
		}, never, false, "fix round newer\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			f := movedTellSetup(t)
			c.setup(f)
			f.expect("wait --lead's line", movedTellAt.ReplaceAllString(f.lead(), "$1 ("), f.undelivered(c.why, c.arrived))
			f.expect("the text", f.read("proj/.swarm/tells/b1.findings.undelivered.md"), c.text)
			f.expect("the queue", f.left("b1.findings*"), "b1.findings.undelivered b1.findings.undelivered.md")
			f.expect("the prompts", f.prompts("w:9"), 0)
		})
	}
}

// If a queued tell whose builder's session ended reaches the lead more than once over three polls, or logs
// more than its queued: and undelivered: lines, this goes red. The first poll comes while the tell waits: if
// the check kept wait --lead off b1's pane, as a tell under way does, it goes red too.
func TestMovedTellGoneReachesTheLeadOnce(t *testing.T) {
	t.Parallel()
	f := movedTellSetup(t)
	f.write("proj/.swarm/events.tsv", "2026-10-27T09:00:00Z\tstory\tb1\t-\tok\n") // its brief went in
	f.queued("fix round gone")
	f.write("agents", "b1 w:9 idle\n") // herdr reads it idle, and its session busy
	f.expect("a poll while the tell waits", f.lead(), "")
	f.expect("the panes that poll read", f.read("lead-reads"), "w:9\n") // the tell's own check is no tell to b1
	f.expect("the tell still waits", f.left("b1.findings"), "b1.findings")
	f.write("claude.json", "[]")
	f.settle()
	polls := f.lead() + f.lead() + f.lead()
	why := "b1's Claude session in pane w:9 has ended (gone)"
	f.expect("three polls' lines", movedTellAt.ReplaceAllString(polls, "$1 ("), f.undelivered(why, false))
	f.expect("the tell:findings outcomes", f.logged("tell:findings", "b1"), []string{movedTellQueued, "undelivered: " + why})
}

// If a tell to an agent with no pane, or whose session has ended, names another role's exit, leaves out its
// open pane, or a gone conductor's inbox gets the note, a row goes red. So does a note's whose refusal names no
// file the lead has it in.
func TestMovedTellCouldNotReach(t *testing.T) {
	const (
		final   = "; this refusal is final, so do not tell it again: "
		noAgent = "swarm.sh wait --lead's no-agent: line names its exit"
		review  = "swarm.sh wait --lead's no-review: line names its exit"
		conduct = "swarm.sh next starts a new conductor, or its no conductor started: line says why not"
		other   = "it is no story's builder, review agent or conductor, so no swarm.sh line names its exit: start it again with the command that started it, or tell the user"
	)
	t.Parallel()
	f := movedTellSetup(t)
	f.write("proj/.swarm/agents.tsv", movedTellAgent("code", "b1", "claude", "sb")+movedTellAgent("review", "review-b1", "claude", "sr")+
		movedTellAgent("conduct", "conduct-e1", "claude", "sc")+movedTellAgent("code", "review-x", "claude", "sx")+movedTellAgent("skeptic", "skeptic-e1", "claude", "sk"))
	f.write("proj/.swarm/state/e1", "w:11 review-b1\nw:12 conduct-e1\nw:13 review-x\nw:14 conduct-e2\nw:15 skeptic-e1\n")
	for _, s := range []string{"b1", "review-x"} {
		f.write("proj/docs/stories/"+s+".md", "---\nstatus: ready\n---\n")
	}
	f.write("claude.json", "[]")
	for _, c := range []struct{ name, kind, pane, exit string }{ // pane: still open, its session gone
		{"b1", "findings", "", noAgent}, {"review-b1", "nudge", "", review}, {"conduct-e1", "note", "", conduct},
		{"review-x", "nudge", "", noAgent}, {"conduct-e2", "note", "", conduct}, {"skeptic-e1", "nudge", "", other},
		{"b1", "findings", "w:9", noAgent}, {"review-b1", "nudge", "w:11", review}, {"conduct-e1", "note", "w:12", conduct}, {"skeptic-e1", "nudge", "w:15", other},
	} {
		// Another project's agent is listed throughout: a list with no agent at all proves nothing.
		list, want, state := "other w:99 idle\n", "could not reach "+c.name+": no agent this project started holds the name"+final+c.exit, "none"
		if c.pane != "" {
			list += c.name + " " + c.pane + " idle\n"
			want = "could not reach " + c.name + ": its Claude session has ended (gone)" + final + "its pane " + c.pane +
				" is still open: read it (herdr agent read " + c.name + ") and close it; after that, " + c.exit
			state = "gone"
		}
		f.write("agents", list)
		f.remove("proj/.swarm/events.tsv")
		out, code := f.tell(c.name, c.kind, "look again")
		if c.kind == "note" {
			m := tellNoteFile.FindStringSubmatch(out)
			if m == nil {
				t.Fatalf("a note to %s: %q names no file the lead has it in", c.name, out)
			}
			want += m[0]
		}
		f.expect("a "+c.kind+" to "+c.name+", pane "+c.pane, []any{out, code}, []any{"swarm: " + want, 1})
		f.expect("its outcomes", f.logged("tell:"+c.kind, c.name), []string{want + " ~~ state=" + state})
	}
	f.expect("the prompts", f.read("keys.log"), "")
	inbox, _ := filepath.Glob(filepath.Join(f.proj, ".swarm", "inbox", "conduct-*"))
	f.expect("the gone conductors' inboxes", len(inbox), 0)
}

// movedTellNudges reads text's nudge instructions: each sentence with a `tell <x> nudge` span, or that says
// to nudge in prose. It gives how many there are, how many hold `swarm.sh <wait> <x> && swarm.sh tell <x>
// nudge <file>` followed by "in the background", and each distinct command, its slug <slug>. The one nudge to
// a review agent (movedTellReview) is no builder's, and is left out.
func movedTellNudges(text, wait string) (told, good int, forms []string) {
	var spans []string
	masked := regexp.MustCompile("`[^`]*`").ReplaceAllStringFunc(strings.Join(strings.Fields(text), " "), func(s string) string {
		spans = append(spans, s)
		return "\x00" + strconv.Itoa(len(spans)-1) + "\x00"
	})
	mark := regexp.MustCompile("\x00([0-9]+)\x00( in the background)?")
	tell := regexp.MustCompile(`\btell \S+ nudge\b`)
	prose := regexp.MustCompile(`(?i)\bnudge (it|them|the builder|its builder|the child|the child's builder)\b`)
	form := regexp.MustCompile("^`swarm\\.sh " + regexp.QuoteMeta(wait) + " (<[a-z]+>) && swarm\\.sh tell (<[a-z]+>) nudge <[^>]+>`$")
	for _, s := range strings.Split(regexp.MustCompile(`([.!?]) ([A-Z(\x00])`).ReplaceAllString(masked, "$1\n$2"), "\n") {
		says, holds := prose.MatchString(s), false
		for _, m := range mark.FindAllStringSubmatch(s, -1) {
			n, _ := strconv.Atoi(m[1])
			if !tell.MatchString(spans[n]) || spans[n] == movedTellReview {
				continue
			}
			says = true
			f := form.FindStringSubmatch(spans[n]) // loose-match: ok wait is quoted
			holds = holds || f != nil && f[1] == f[2] && m[2] != ""
			cmd := regexp.MustCompile(`nudge <[^>]+>`).ReplaceAllString(strings.ReplaceAll(strings.Trim(spans[n], "`"), "<child>", "<slug>"), "nudge <file>")
			if !slices.Contains(forms, cmd) {
				forms = append(forms, cmd)
			}
		}
		if says {
			told++
		}
		if says && holds {
			good++
		}
	}
	return told, good, forms
}

const (
	movedTellBriefWait = "wait --stall --idle"
	movedTellLeadWait  = "wait --idle"
)

// movedTellReview is the one nudge to a review agent, on watch's base-green line. It has no wait: one on a
// review agent whose findings file is written ends at once, and the tell is queued while the agent is busy.
const movedTellReview = "`swarm.sh tell review-<slug> nudge <file>`"

// movedTellForm is the one nudge command a file gives, which waits by wait.
func movedTellForm(wait string) string {
	return "swarm.sh " + wait + " <slug> && swarm.sh tell <slug> nudge <file>"
}

// If a nudge instruction in a conductor's brief or in commands/swarm.md sends to an agent that may still be
// working, by any command but the wait and then the tell, in the background, this goes red. The briefs are the
// ones TestConductBriefRecorded holds the rendered brief to, an epic's and the backlog's. It pins the count,
// so an instruction that loses its command is seen too. A brief's one nudge to a review agent is pinned apart.
func TestMovedTellNudgeInstructions(t *testing.T) {
	repo := tellRepo(t)
	briefs, _ := filepath.Glob(filepath.Join(repo, "internal", "brief", "testdata", "conduct", "*.txt"))
	if len(briefs) == 0 {
		t.Fatal("no recorded conductor brief")
	}
	for _, file := range append(briefs, filepath.Join(repo, "commands", "swarm.md")) {
		wait, want, review := movedTellBriefWait, 6, 1
		if filepath.Ext(file) == ".md" {
			wait, want, review = movedTellLeadWait, 7, 0
		}
		text, err := os.ReadFile(file)
		tellMust(t, err)
		if told, good, forms := movedTellNudges(string(text), wait); told != want || good != want || !slices.Equal(forms, []string{movedTellForm(wait)}) {
			t.Errorf("%s: %d of %d nudge instructions give the form, with the commands %q; want %d of %d, and %q", file, good, told, forms, want, want, movedTellForm(wait))
		}
		if got := strings.Count(string(text), movedTellReview); got != review {
			t.Errorf("%s: %d nudges to a review agent as %s, want %d", file, got, movedTellReview, review)
		}
	}
}

// If either form of a nudge tries a tell on a builder that is not idle, or holds one back from a builder at
// its prompt, a row goes red: a tell tried logs a tell:nudge line whatever became of it.
func TestMovedTellNudgeForms(t *testing.T) {
	// b1's own background shell, launched now, and the end of the turn that launched it.
	at := time.Now().UTC().Format(time.RFC3339)
	shell := `{"type":"assistant","timestamp":"` + at + `","message":{"stop_reason":"tool_use","content":[{"type":"tool_use","id":"t1","name":"Bash","input":{"command":"make test","run_in_background":true}}]}}
{"type":"user","timestamp":"` + at + `","message":{"content":[{"type":"tool_result","tool_use_id":"t1","content":"Command running in background with ID: b1"}]},"toolUseResult":{"backgroundTaskId":"b1"}}
` + movedTellTurnEnded
	old := time.Now().Add(-2 * time.Hour).Unix()
	stalled := []string{"SWARM_WAIT_STARTED=" + strconv.FormatInt(old, 10)}
	quiet := func(f *movedTellFx) { // a worktree with no sign of life for two hours
		f.write("proj/.claude/swarm/config", "repos_dir = "+f.root+"\n")
		f.write("proj/docs/stories/b1.md", "---\nstatus: ready\nkind: code\nrepo: svc\nepic: e\n---\n")
		when := []string{"GIT_COMMITTER_DATE=@" + strconv.FormatInt(old, 10)}
		for _, args := range [][]string{{"init", "-q", "svc"}, {"init", "-q", "svc-wt/b1"},
			{"-C", "svc-wt/b1", "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "--allow-empty", "-m", "old"}} {
			if out, code := f.run(f.command(f.root, when, "git", args...)); code != 0 {
				f.t.Fatalf("git %q: %s", args, out)
			}
		}
	}
	for _, c := range []struct {
		name, log, says string // says: the wait's first word
		setup           func(f *movedTellFx)
		extra           []string
		code            int
		told, stall     bool
	}{
		{name: "busy past the wait's timeout", says: "busy", code: 1},
		{name: "in a tool call", log: movedTellToolCall, says: "busy", code: 1},
		{name: "its session gone", says: "gone", code: 5, setup: func(f *movedTellFx) { f.write("agents", "b1 w:9 idle\n"); f.write("claude.json", "[]") }},
		{name: "idle", says: "idle", told: true, setup: (*movedTellFx).idle},
		{name: "at its prompt with a background shell", log: shell, says: "idle", told: true, setup: func(f *movedTellFx) { f.write("agents", "b1 w:9 done\n") }},
		{name: "stalled", says: "stalled:", code: 3, stall: true, setup: quiet, extra: stalled},
		{name: "another step-up running", says: "stepping", code: 5, stall: true, extra: stalled, setup: func(f *movedTellFx) {
			quiet(f)
			f.write("proj/.claude/swarm/config", f.read("proj/.claude/swarm/config")+"escalate_ladder = sonnet,opus\n")
			f.write("proj/.swarm/locks/step-up-b1/pid", strconv.Itoa(os.Getpid())+"\n")
		}},
	} {
		for _, wait := range []string{movedTellBriefWait, movedTellLeadWait} {
			if c.stall && wait != movedTellBriefWait {
				continue
			}
			t.Run(c.name+"/"+wait, func(t *testing.T) {
				t.Parallel()
				f := movedTellSetup(t)
				f.write("claude-config/projects/p/sb.jsonl", c.log)
				if c.setup != nil {
					c.setup(f)
				}
				f.write("nudge.md", "merge origin/main in and push\n")
				// The wait's timeout goes after its slug: the default is an hour.
				form := strings.Replace(movedTellForm(wait), " &&", " 1500 &&", 1)
				form = strings.NewReplacer("<slug>", "b1", "<file>", "'"+filepath.Join(f.root, "nudge.md")+"'").Replace(form)
				cmd := f.command(f.proj, append([]string{"SWARM_STALL_POLL_MS=200"}, c.extra...), "bash", "-c", form)
				out, code := f.run(cmd)
				says := regexp.MustCompile(`(?m)^` + regexp.QuoteMeta(c.says) + `( |$)`)
				if code != c.code || !says.MatchString(out) { // loose-match: ok says is quoted
					t.Errorf("%s ended %d with %q, want %d and %s", form, code, out, c.code, c.says)
				}
				var want []string
				if c.told {
					want = []string{"ok"}
				}
				f.expect("the tell:nudge outcomes", f.logged("tell:nudge", "b1"), want)
				f.expect("the prompts", f.prompts("w:9"), len(want))
			})
		}
	}
}

// movedTellWakes is conduct-e's session of four wakes at 12:00 UTC on 2026-12-01, counted by hand:
//
//  1. the brief at 0 s, a watch started, ended at 10 s: 300 read, no action.
//  2. that watch's end at 100 s: checks finished, 2000 read (m3 twice counts once), ended at 130 s.
//  3. the next watch's end at 200 s: a PR opened, the review agent started at 205 s: 500 read, 5 s to action.
//  4. the lead's note at 400 s, the report written at 410 s: 50 read, 10 s to action.
func movedTellWakes() string {
	var b strings.Builder
	add := func(secs int, kind, message, more string) {
		at := time.Date(2026, 12, 1, 12, 0, secs, 0, time.UTC).Format(time.RFC3339)
		b.WriteString(`{"type":"` + kind + `","timestamp":"` + at + `",` + more + `"message":` + message + "}\n")
	}
	prompt := func(secs int, text string) { add(secs, "user", `{"content":"`+text+`"}`, "") }
	says := func(secs int, id string, read int, stop, content string) {
		add(secs, "assistant", fmt.Sprintf(`{"id":%q,"stop_reason":%q,"usage":{"cache_read_input_tokens":%d},"content":[%s]}`, id, stop, read, content), "")
	}
	call := func(secs int, id string, read int, stop, tool, use, input string) {
		says(secs, id, read, stop, `{"type":"tool_use","id":"`+use+`","name":"`+tool+`","input":`+input+`}`)
	}
	result := func(secs int, use, content, more string) {
		add(secs, "user", `{"content":[{"type":"tool_result","tool_use_id":"`+use+`","content":"`+content+`"}]}`, more)
	}
	ended := func(secs int, task string) {
		prompt(secs, "<task-notification>\\n<task-id>"+task+"</task-id>\\n<status>completed</status>\\n</task-notification>")
	}
	const watch, text = `{"command":"swarm.sh watch --epic e","run_in_background":true}`, `{"type":"text","text":"ok"}`
	prompt(0, "You are the conductor for the epic docs/epics/e.md.")
	call(5, "m1", 100, "tool_use", "Bash", "tu1", watch)
	result(6, "tu1", "Output is being written to: /tmp/tasks/b1.output", `"toolUseResult":{"backgroundTaskId":"b1"},`)
	says(10, "m2", 200, "end_turn", text)
	add(50, "user", `{"content":"a subagent's prompt"}`, `"isSidechain":true,`)
	ended(100, "b1")
	call(101, "m3", 1000, "tool_use", "Read", "tu2", `{"file_path":"/tmp/tasks/b1.output"}`)
	call(101, "m3", 1000, "tool_use", "Read", "tu2", `{"file_path":"/tmp/tasks/b1.output"}`)
	result(102, "tu2", `     1\to/svc #1 story/a checks finished on abc1234`, "")
	call(110, "m4", 500, "tool_use", "Bash", "tu3", watch)
	result(111, "tu3", "started", `"toolUseResult":{"backgroundTaskId":"b2"},`)
	says(130, "m5", 500, "end_turn", text)
	ended(200, "b2")
	call(201, "m6", 200, "tool_use", "Bash", "tu4", `{"command":"cat /tmp/tasks/b2.output"}`)
	result(202, "tu4", "o/svc #2 story/r opened", "")
	call(205, "m7", 300, "end_turn", "Bash", "tu5", `{"command":"swarm.sh review-agent r https://github.com/o/svc/pull/2"}`)
	prompt(400, "From swarm: the lead left you a note in /p/.swarm/inbox/conduct-e.md. Process your inbox now.")
	call(410, "m8", 50, "end_turn", "Write", "tu6", `{"file_path":"/p/.swarm/conduct-e.report.md","content":"done"}`)
	return b.String()
}

const movedTellWakesTable = `## conductor_wakes
conductors	wakes	acted	no_action_share	tokens_read_median	tokens_read_p90	turn_seconds_median
1	4	2	50%	300	2000	10

reason	wakes	acted	no_action_share	tokens_read_median	event_to_action_median_s	event_to_action_p90_s
note	1	1	0%	50	10	10
start	1	0	100%	300	-	-
watch:checks-finished	1	0	100%	2000	-	-
watch:opened	1	1	0%	500	5	5

session_age	wakes	tokens_read_median
1-10	4	300
11-50	0	-
51-200	0	-
201+	0	-

pace	samples	median	p90
ci_min	2	5.0	9.0
review_round_min	1	10.0	10.0
merge_wait_min	0	-	-
prs_opened_per_day	2	2.0	-

`

const movedTellWakesList = `wake	at	reason	tokens_read	turn_seconds	acted	event_to_action_s
1	2026-12-01T12:00:00Z	start	300	10	false	-
2	2026-12-01T12:01:40Z	watch:checks-finished	2000	30	false	-
3	2026-12-01T12:03:20Z	watch:opened	500	5	true	5
4	2026-12-01T12:06:40Z	note	50	10	true	10

`

// If flow's conductor_wakes prints another number than the hand count, lists the wakes with no --epic, or
// counts wakes outside its window or from a log last changed before it, a row goes red.
func TestMovedTellConductorWakes(t *testing.T) {
	t.Parallel()
	const log, none = "claude-config/projects/x/s-cond.jsonl", "## conductor_wakes\nno conductor wakes: no conduct session in agents.tsv has a readable log with a wake in the window"
	const noSample = "- is no sample in the window, not zero."
	f := movedTellSetup(t)
	f.write("proj/.swarm/agents.tsv", "2026-11-28\tconduct\tconduct-e\tclaude\topus\thigh\ts-cond\n") // three days before the window
	f.write(log, movedTellWakes())
	f.write("proj/.swarm/events.tsv", `2026-12-01T12:00:00Z	pr-opened	s1	-	ok ~~ url=u1
2026-12-01T12:01:00Z	pr-opened	s2	-	ok ~~ url=u2
2026-12-01T12:05:00Z	first-green	s1	-	ok ~~ sha=a
2026-12-01T12:06:00Z	review-agent	s1	-	ok
2026-12-01T12:10:00Z	first-green	s2	-	ok ~~ sha=b
2026-12-01T12:16:00Z	review-finished	s1	-	ok ~~ round=1 verdict=pass
`)
	env := []string{"TZ=UTC", reportBudgetEnv + "=" + reportBudgetOff, "SWARM_FLOW_SECTIONS=conductor_wakes"}
	flow := func(day string, more ...string) string {
		out, _ := f.swarm(env, append([]string{"flow", "--since", day, "--until", day}, more...)...)
		return out
	}
	f.expect("an epic's wakes", flow("2026-12-01", "--epic", "e"), movedTellWakesTable+movedTellWakesList+noSample)
	f.expect("with no --epic", flow("2026-12-01"), movedTellWakesTable+noSample)
	wakes := func(day string) string { // what comes before the pace block
		got, _, _ := strings.Cut(flow(day, "--epic", "e"), "\n\n")
		return got
	}
	f.expect("a window after them", wakes("2026-12-02"), none)
	before := time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC)
	tellMust(t, os.Chtimes(filepath.Join(f.root, log), before, before))
	f.expect("a log last changed before the window", wakes("2026-12-01"), none)
}

// movedTellWatchGh is gh over o/svc: its open PRs are the rows in prs, which swap, when it is there, replaces
// after one list; a PR conflicts when conflict-<n> is there; and no head has a check run.
const movedTellWatchGh = `#!/bin/sh
F="${0%/bin/gh}"
case "$1 $2" in "repo view") echo o/svc; exit 0 ;; esac
case "$*" in
  *"repos/o/svc/pulls?"*) cat "$F/prs"; echo x >> "$F/lists"; [ ! -f "$F/swap" ] || mv "$F/swap" "$F/prs" ;;
  *repos/o/svc/pulls/*) n="${2##*/}"; if [ -f "$F/conflict-$n" ]; then echo CONFLICTING; else echo MERGEABLE; fi ;;
  *repos/o/svc/commits/*/check-runs*) echo '0 0' ;;
  *) exit 1 ;;
esac
`

// movedTellWatchSetup makes conduct-e a conductor whose watch lines say "no checks" and "conflict" eleven
// times each and led to no action, a repo whose CI takes pace seconds, and PR 1 changed 2 s ago with no
// checks. It gives when the PR changed.
func movedTellWatchSetup(t *testing.T, floor string, pace int) (*movedTellFx, time.Time) {
	t.Helper()
	f := movedTellSetup(t)
	f.write("proj/.claude/swarm/config", "repos_dir = "+f.root+"/repos\nwake_action_floor = "+floor+"\n")
	for _, args := range [][]string{{"init", "-q", "repos/svc"}, {"-C", "repos/svc", "remote", "add", "origin", "https://github.com/o/svc"}} {
		if out, code := f.run(f.command(f.root, nil, "git", args...)); code != 0 {
			t.Fatalf("git %q: %s", args, out)
		}
	}
	for _, s := range []string{"a", "r"} {
		f.write("proj/docs/stories/"+s+".md", "---\nstatus: ready\nkind: code\nepic: e\nrepo: svc\n---\n")
	}
	writeExecutable(t, filepath.Join(f.root, "bin", "gh"), movedTellWatchGh)
	// Read once the slow steps are done, as the pace runs from here.
	now := time.Now().UTC().Truncate(time.Second)
	at := func(ago int) string { return now.Add(-time.Duration(ago) * time.Second).Format(time.RFC3339) }
	f.write("prs", movedTellPR(1, "a", now))
	f.write("proj/.swarm/state/watch-seen", "opened o/svc#1\nopened o/svc#2\n")
	f.write("proj/.swarm/agents.tsv", at(0)[:len(time.DateOnly)]+"\tconduct\tconduct-e\tclaude\topus\thigh\ts-hold\n")
	f.write("proj/.swarm/events.tsv", fmt.Sprintf("%s\tpr-opened\ts1\t-\tok ~~ url=u1\n%s\tfirst-green\ts1\t-\tok ~~ sha=a\n", at(300), at(300-pace)))
	log := `{"type":"user","timestamp":"` + at(800) + `","message":{"content":"the brief"}}` + "\n"
	for k := range 22 {
		ago := 1 + 30*(21-k)
		line := []string{"o/svc #1 story/a has had no checks for 700s", "o/svc #1 story/a CONFLICTS with its base"}[k%2]
		log += strings.NewReplacer("<k>", strconv.Itoa(k), "<start>", at(ago+5), "<stop>", at(ago+4), "<end>", at(ago), "<line>", line).Replace(
			`{"type":"assistant","timestamp":"<start>","message":{"id":"l<k>","stop_reason":"tool_use","content":[{"type":"tool_use","id":"t<k>","name":"Bash","input":{"command":"swarm.sh watch --epic e","run_in_background":true}}]}}
{"type":"user","timestamp":"<start>","toolUseResult":{"backgroundTaskId":"b<k>"},"message":{"content":[{"type":"tool_result","tool_use_id":"t<k>","content":"started"}]}}
{"type":"assistant","timestamp":"<stop>","message":{"id":"e<k>","stop_reason":"end_turn","content":[]}}
{"type":"user","timestamp":"<end>","message":{"content":"<task-notification><task-id>b<k></task-id><status>completed</status></task-notification>"}}
{"type":"assistant","timestamp":"<end>","message":{"id":"r<k>","stop_reason":"tool_use","content":[{"type":"tool_use","id":"o<k>","name":"Read","input":{"file_path":"/tmp/tasks/b<k>.output"}}]}}
{"type":"user","timestamp":"<end>","message":{"content":[{"type":"tool_result","tool_use_id":"o<k>","content":"<line>"}]}}
`)
	}
	f.write("claude-config/projects/x/s-hold.jsonl", log)
	return f, now.Add(-2 * time.Second)
}

// movedTellPR is PR n's row of story slug, changed 2 s before now.
func movedTellPR(n int, slug string, now time.Time) string {
	return fmt.Sprintf("%d head%d story/%s %d\n", n, n, slug, now.Unix()-2)
}

// movedTellWatch is the conductor's watch, a head stalled after a second, over scale's naps.
func movedTellWatch(f *movedTellFx, scale string) *exec.Cmd {
	return f.command(f.proj, []string{"TZ=UTC", "HERDR_ENV=", "WATCH_STALL_SECS=1", "SWARM_SLEEP_SCALE=" + scale, ghEnvSharedCache + "="},
		"bash", watchTestSwarm(f.t), "watch", "--epic", "e")
}

var movedTellAge = regexp.MustCompile(`no checks for [0-9]+s`)

// movedTellHolds is each wake-held line's target and outcome, its seconds cut.
func movedTellHolds(f *movedTellFx) string {
	return regexp.MustCompile(` seconds=[0-9]+`).ReplaceAllString(strings.Join(f.logged("wake-held", "conduct-e"), "|"), "")
}

// If the conductor's watch holds a line with the floor off, or one that needs action, lets a held one go
// before the repo's CI pace has passed since the PR changed, or a poll after it, keeps a line found in a
// hold waiting, or logs a hold wrong, a row goes red. Where the line must come at once the pace is five
// minutes, so a wrong hold runs far past the bound. The held row's 20 s leave a loaded machine time to start
// the watch before the pace is up.
func TestMovedTellWatchHold(t *testing.T) {
	const stale, held = "o/svc #1 story/a has had no checks for <n>s", "ok ~~ reason=watch:no-checks"
	const soon = 60 * time.Second
	for _, c := range []struct {
		name, floor, scale string
		pace               int
		setup              func(f *movedTellFx)
		want, held         string
		least              time.Duration // from the PR's change to the watch's end
	}{
		{name: "the floor off", floor: "off", pace: 290, want: stale},
		{name: "held to the pace at the real poll", floor: "50", scale: "1", pace: 20, want: stale, held: held, least: 19 * time.Second},
		{name: "a conflict", floor: "50", pace: 290, want: "o/svc #1 story/a CONFLICTS with its base", setup: func(f *movedTellFx) { f.write("conflict-1", "") }},
		{name: "a line found in the hold", floor: "50", pace: 290, want: stale + "\no/svc #2 story/r CONFLICTS with its base", held: held,
			setup: func(f *movedTellFx) {
				f.write("swap", f.read("prs")+movedTellPR(2, "r", time.Now()))
				f.write("conflict-2", "")
			}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			f, changed := movedTellWatchSetup(t, c.floor, c.pace)
			if c.setup != nil {
				c.setup(f)
			}
			scale := c.scale
			if scale == "" {
				scale = "0.002"
			}
			var out strings.Builder
			cmd := movedTellWatch(f, scale)
			cmd.Stdout = &out
			_ = cmd.Run()
			took := time.Since(changed)
			f.expect("the watch's lines and exit", []any{movedTellAge.ReplaceAllString(out.String(), "no checks for <n>s"), cmd.ProcessState.ExitCode()}, []any{c.want + "\n", 0})
			f.expect("the wake-held lines", movedTellHolds(f), c.held)
			// At the real poll, a pause that ran whole would end a minute after the change or later.
			if took < c.least || took > soon {
				t.Errorf("the watch ended %s after the PR's change, want %s to %s", took, c.least, soon)
			}
		})
	}
}

// If a watch stopped in its hold loses the line it held, which watch-seen already marks, logs no hold, or
// leaves a watcher that marks a later conflict seen, this goes red.
func TestMovedTellWatchStoppedInItsHold(t *testing.T) {
	t.Parallel()
	f, _ := movedTellWatchSetup(t, "50", 290)
	var out strings.Builder
	cmd := movedTellWatch(f, "0.002")
	cmd.Stdout = &out
	tellMust(t, cmd.Start())
	f.until("the hold's own list of the PRs", func() bool { return strings.Count(f.read("lists"), "x") > 1 })
	tellMust(t, cmd.Process.Signal(syscall.SIGTERM))
	_ = cmd.Wait()
	f.expect("the exit code", cmd.ProcessState.ExitCode(), 128+int(syscall.SIGTERM))
	f.write("conflict-2", "")
	f.write("prs", f.read("prs")+movedTellPR(2, "r", time.Now()))
	lists := f.read("lists")
	time.Sleep(time.Second) // eight polls of a watcher left behind
	f.expect("the lists after the stop", f.read("lists"), lists)
	f.expect("the watch's lines", movedTellAge.ReplaceAllString(out.String(), "no checks for <n>s"), "o/svc #1 story/a has had no checks for <n>s\n")
	f.expect("the wake-held lines", movedTellHolds(f), "ok ~~ reason=watch:no-checks")
}
