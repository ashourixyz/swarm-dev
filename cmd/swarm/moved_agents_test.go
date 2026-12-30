package main

// The tests of agent starts, step-ups and the reads of a running agent that were bash until this file.
// Each runs the command itself in a project of its own, over herdr, claude, gh and ps stubs
// on PATH, so what it checks is the call that wires a rule into its command. The rules have their own
// tests in internal/.

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// movedAgentsStubs are the programs on PATH. Each reads its answers from files under $MOVED_AGENTS_ROOT,
// and sources on-<word1>-<word2> (herdr, claude) or on-gh there first, a case's own answer. herdr's
// agents file holds "<name> <pane> <status>" lines, and a tab close leaves only the agents in keep.
var movedAgentsStubs = map[string]string{
	"herdr": `#!/bin/sh
H="${MOVED_AGENTS_ROOT:?}"
echo "$*" >> "$H/herdr.log"
status() { echo "{\"result\":{\"agent\":{\"agent_status\":\"$1\"}}}"; }
if [ -f "$H/on-$1-$2" ]; then . "$H/on-$1-$2"; fi
case "$1 $2" in
  "--version ") echo "herdr 0.9.5" ;;
  "tab create"|"pane split") read -r n < "$H/n"; n=$((n + 1)); echo "$n" > "$H/n"
    p="{\"pane_id\":\"w:$n\"}"; echo "{\"result\":{\"root_pane\":$p,\"pane\":$p}}" ;;
  "tab list") echo '{"result":{"tabs":[{"tab_id":"w:t1","label":"s"}]}}' ;;
  "workspace list") echo '{"result":{"workspaces":[]}}' ;;
  "tab close") cat "$H/keep" > "$H/agents" ;;
  "pane close") grep -v " $3 " "$H/agents" > "$H/agents.x"; mv "$H/agents.x" "$H/agents" ;;
  "agent start") p="$*"; p="${p#*--pane }"; echo "$3 ${p%% *} idle" >> "$H/agents" ;;
  "agent prompt") status working ;;
  "agent get") while read -r n p s; do [ "$p" != "$3" ] || { status "$s"; exit 0; }; done < "$H/agents"; exit 1 ;;
  "agent read") cat "$H/pane-$3" ;;
  "agent wait") status done ;;
  "agent list"|"pane list") sep=""; printf '{"result":{"%ss":[' "$1"
    while read -r n p s; do printf '%s{"name":"%s","agent_status":"%s","pane_id":"%s"}' "$sep" "$n" "$s" "$p"; sep=,; done < "$H/agents"
    echo ']}}' ;;
  "pane process-info") cat "$H/info-$4" ;;
esac
`,
	"claude": `#!/bin/sh
H="${MOVED_AGENTS_ROOT:?}"
if [ -f "$H/on-$1-$2" ]; then . "$H/on-$1-$2"; fi
case "$*" in
  --version) echo "2.1.296 (Claude Code)" ;;
  "agents --json") cat "$H/claude.json" ;;
  *) exit 1 ;;
esac
`,
	"ps": `#!/bin/sh
T="$MOVED_AGENTS_ROOT/ps"; [ -f "$T" ] || exec /bin/ps "$@"
case "$*" in *comm=*) awk '{ print $1, $4 }' "$T" ;; *) cat "$T" ;; esac
`,
	"gpg":               "#!/bin/sh\n" + `cat "$MOVED_AGENTS_ROOT/gpg.keys"` + "\n",
	"gpg-connect-agent": "#!/bin/sh\n" + `. "$MOVED_AGENTS_ROOT/gpg.agent"` + "\n",
	"gh": `#!/bin/sh
H="${MOVED_AGENTS_ROOT:?}"
if [ -f "$H/on-gh" ]; then . "$H/on-gh"; fi
case "$1 $2 $*" in
  "pr list "*"--state all"*) cat "$H/prs.json" ;;
  "pr list "*) echo "https://github.com/o/proj/pull/5" ;;
  "pr checks "*) echo "- test: https://ci/run/9"; exit 1 ;;
esac
`,
}

// movedAgentsProject makes story s of a project in git, its builder on sonnet in pane w:1 and its
// worktree one commit, two hours old, ahead of main. g is git with no user config; $R is the root.
const movedAgentsProject = `
g -C "$R" init -q --bare origin.git
g clone -q "$R/origin.git" "$P" 2>/dev/null
mkdir -p "$P/docs/stories" "$P/.claude/swarm" "$P/.swarm/state" "$P/.swarm/reviews" "$R/projects/p" "$R/home"
touch "$P/docs/stories/README.md" "$R/keep"
story s "kind: code"
g -C "$P" add -A; g -C "$P" commit -qm init; g -C "$P" push -q origin main
g -C "$P" worktree add -q --no-track -b story/s "$W" origin/main
echo work > "$W/work.txt"; g -C "$W" add work.txt
GIT_COMMITTER_DATE="@$OLD" g -C "$W" commit -qm work; g -C "$W" push -q origin story/s
echo 10 > "$R/n"; echo "s w:1 idle" > "$R/agents"; echo "w:1 s" > "$P/.swarm/state/s"; echo "- working" > "$R/pane-w:1"
echo '[{"sessionId":"sess-s","status":"idle"}]' > "$R/claude.json"; echo '[{"state":"OPEN","url":"https://github.com/o/proj/pull/5","autoMergeRequest":null}]' > "$R/prs.json"
`

// movedAgentsLadder is the config that turns the escalation ladder on.
const movedAgentsLadder = "escalate_ladder = sonnet,opus,fable\n"

// movedAgentsShell is what every script of a case starts with: story writes a ready story file with the
// frontmatter lines given.
const movedAgentsShell = `set -euo pipefail
g() { git -c user.name=t -c user.email=t@t -c init.defaultBranch=main -c commit.gpgsign=false "$@"; }
story() { n="$1"; shift; printf '%s\n' --- "status: ready" "$@" --- "" "# $n" "" "**Done when:**" "- it holds" > "$P/docs/stories/$n.md"; }
`

// movedAgentsRig is one case's project, proj, with story s's worktree wt, and the environment its commands run in.
type movedAgentsRig struct {
	t              *testing.T
	root, proj, wt string
	env            []string
	old            time.Time // the worktree's commit, and a wait's start: two hours ago
}

// movedAgentsBin writes the stubs once for a test, whose cases share them: macOS checks a new script on its first run.
func movedAgentsBin(t *testing.T) string {
	t.Helper()
	bin := t.TempDir()
	for name, body := range movedAgentsStubs {
		writeExecutable(t, filepath.Join(bin, name), body)
	}
	return bin
}

// movedAgentsNew makes a case's project under config, its builder on model.
func movedAgentsNew(t *testing.T, bin, config, model string) *movedAgentsRig {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	r := &movedAgentsRig{t: t, root: root, proj: root + "/proj", wt: root + "/proj-wt/s", old: time.Now().Add(-2 * time.Hour)}
	r.env = slices.DeleteFunc(os.Environ(), func(kv string) bool {
		name, _, _ := strings.Cut(kv, "=")
		return name != ghEnvSharedCache && name != "SWARM_FORBID_PROJECT" && name != mainWorkflowCacheVar &&
			(strings.HasPrefix(name, "SWARM") || strings.HasPrefix(name, "HERDR_") || strings.HasPrefix(name, "CLAUDE") || name == "GITHUB_TOKEN")
	})
	r.env = append(r.env, "PATH="+bin+":"+os.Getenv("PATH"), "HOME="+root+"/home", "TMPDIR="+root, "TZ=UTC", "MOVED_AGENTS_ROOT="+root,
		"GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1", "CLAUDE_CONFIG_DIR="+root+"/claude", "CLAUDE_PROJECTS_DIR="+root+"/projects",
		runMainEnv+"=1", "SWARMDEV_BIN="+os.Args[0], envHome+"="+tellRepo(t), envDispatched+"=1", "SWARM_PROJECT="+r.proj, "PWD="+r.proj,
		"SWARMDEV_REPORT_BUDGET=off", "HERDR_ENV=1", "HERDR_WORKSPACE_ID=w", "HERDR_PANE_ID=w:me", "SWARM_SLEEP_SCALE=0.01",
		waitEnvStallPoll+"=100", tellWakeVar+"=1")
	r.sh(movedAgentsProject)
	r.write("proj/.claude/swarm/config", config)
	r.write("proj/.swarm/agents.tsv", "2026-10-01\tcode-sonnet\ts\tclaude\t"+model+"\thigh\tsess-s\n")
	r.write("proj/.swarm/events.tsv", "")
	return r
}

// sh runs script in the project's root folder, $R, with $P the project, $W s's worktree and $OLD its commit's epoch.
func (r *movedAgentsRig) sh(script string) string {
	r.t.Helper()
	cmd := exec.Command("bash", "-c", movedAgentsShell+script)
	cmd.Dir = r.root
	cmd.Env = append(slices.Clone(r.env), "R="+r.root, "P="+r.proj, "W="+r.wt, "OLD="+strconv.FormatInt(r.old.Unix(), 10))
	out, err := cmd.CombinedOutput()
	if err != nil {
		r.t.Fatalf("%s: %v: %s", script, err, out)
	}
	return strings.TrimSpace(string(out))
}

func (r *movedAgentsRig) write(path, text string) {
	r.t.Helper()
	if err := os.WriteFile(filepath.Join(r.root, path), []byte(text), 0o644); err != nil {
		r.t.Fatal(err)
	}
}

// read is the file at path under the root, "" when it is not there.
func (r *movedAgentsRig) read(path string) string {
	data, _ := os.ReadFile(filepath.Join(r.root, path))
	return string(data)
}

// run is swarm.sh args in the project's folder with env added, and gives its exit code and its output,
// stdout then stderr. Every process it started has ended, the detached ones too: hold is its descriptor 3,
// which no exec below it closes, so the read of held ends when the last of them does.
func (r *movedAgentsRig) run(env []string, args ...string) (int, string) {
	r.t.Helper()
	held, hold, err := os.Pipe()
	if err != nil {
		r.t.Fatal(err)
	}
	defer func() { _ = held.Close() }()
	var stdout, stderr bytes.Buffer
	cmd := exec.Command(os.Args[0], args...)
	cmd.Dir, cmd.Env = r.proj, append(slices.Clone(r.env), env...)
	cmd.Stdout, cmd.Stderr, cmd.ExtraFiles = &stdout, &stderr, []*os.File{hold}
	err = cmd.Run()
	_ = hold.Close()
	if exit := (*exec.ExitError)(nil); err != nil && !errors.As(err, &exit) {
		r.t.Fatal(err)
	}
	_ = held.SetReadDeadline(time.Now().Add(time.Minute))
	if _, err := io.Copy(io.Discard, held); err != nil {
		r.t.Errorf("a process %q started still runs a minute after it ended: %v", args, err)
	}
	return cmd.ProcessState.ExitCode(), stdout.String() + stderr.String()
}

// events is the outcomes of command's events.tsv lines on target, their fields cut, joined by commas.
func (r *movedAgentsRig) events(command, target string) string {
	var out []string
	for line := range strings.Lines(r.read("proj/.swarm/events.tsv")) {
		if f := strings.Split(strings.TrimSpace(line), "\t"); len(f) > 4 && f[1] == command && f[2] == target {
			said, _, _ := strings.Cut(f[4], " ~~ ")
			out = append(out, said)
		}
	}
	return strings.Join(out, ",")
}

// calls counts the herdr calls that start with any of prefixes.
func (r *movedAgentsRig) calls(prefixes ...string) int {
	n := 0
	for line := range strings.Lines(r.read("herdr.log")) {
		if slices.ContainsFunc(prefixes, func(p string) bool { return strings.HasPrefix(line, p) }) {
			n++
		}
	}
	return n
}

// newest is s's newest agents.tsv line: role, model and effort.
func (r *movedAgentsRig) newest() string {
	got := ""
	for line := range strings.Lines(r.read("proj/.swarm/agents.tsv")) {
		if f := strings.Split(line, "\t"); len(f) > 5 && f[2] == "s" {
			got = f[1] + " " + f[4] + " " + f[5]
		}
	}
	return got
}

// attempts is the attempts s's state file counts, "" for none.
func (r *movedAgentsRig) attempts() string {
	_, n, _ := strings.Cut(r.read("proj/.swarm/board-state/stories/s"), "attempts: ")
	n, _, _ = strings.Cut(n, "\n")
	return n
}

// marker says whether s's step-up marker is there.
func (r *movedAgentsRig) marker() string {
	if r.read("proj/.swarm/briefs/s.step-up") != "" {
		return "kept"
	}
	return "gone"
}

// is fails the test unless got is want.
func (r *movedAgentsRig) is(what, got, want string) {
	r.t.Helper()
	if got != want {
		r.t.Errorf("%s:\n got %s\nwant %s\n%s", what, got, want, r.read("out"))
	}
}

// says fails the test unless text holds each of words, and none of those that start with "!".
func (r *movedAgentsRig) says(text string, words ...string) {
	r.t.Helper()
	for _, w := range words {
		lacks := strings.HasPrefix(w, "!")
		if w = strings.TrimPrefix(w, "!"); strings.Contains(text, w) == lacks {
			r.t.Errorf("holds %q: %v, want %v; it starts:\n%.2000s", w, lacks, !lacks, text)
		}
	}
}

// movedAgentsHang makes a stub's nth call hang: it writes its pid and becomes a sleep, so the process the bound kills is the stub's own.
func movedAgentsHang(nth int) string {
	return fmt.Sprintf(`k=$(cat "$H/k" 2>/dev/null || echo 0); k=$((k + 1)); echo "$k" > "$H/k"
if [ "$k" = %d ]; then echo "$$" > "$H/hung"; exec sleep 600; fi
`, nth)
}

// movedAgentsLeadList answers agent list with the lead in the run's own pane, its Claude session named.
const movedAgentsLeadList = `echo '{"result":{"agents":[{"name":"lead","pane_id":"w:me","agent_session":{"value":"sess-lead"}}]}}'; exit
`

// `swarm.sh agent` with one read hung ends once that read's bound cuts it, and leaves no hung process. If
// a read loses its bound, gets another one, is skipped, or leaves what it started running, its row goes red.
// The bounds are the real ones: they are constants, so the cases wait them out side by side.
func TestMovedAgentsHungRead(t *testing.T) {
	t.Parallel()
	bin := movedAgentsBin(t)
	for _, c := range []struct {
		name, hook string
		nth        int
		bound      time.Duration
		lead       bool
	}{
		{"claude agents --json", "on-agents---json", 1, 30 * time.Second, false},
		{"name_clash's agent list", "on-agent-list", 1, 30 * time.Second, false},
		{"require_claude's agent list", "on-agent-list", 2, 10 * time.Second, false},
		{"the workspace label's list", "on-workspace-list", 1, 5 * time.Second, true},
		{"the lead-agents workspace's list", "on-workspace-list", 2, 5 * time.Second, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			r := movedAgentsNew(t, bin, "", "sonnet")
			r.write("on-tab-create", "exit 1\n") // ends a start whose read was cut and then passed over
			r.write("on-agent-list", movedAgentsLeadList)
			r.write(c.hook, movedAgentsHang(c.nth)+r.read(c.hook))
			r.write("claude.json", `[{"sessionId":"sess-lead"}]`)
			r.write("brief.md", "brief\n")
			var env []string
			if c.lead {
				env = append(env, "HERDR_SOCKET_PATH="+movedAgentsSocket(t))
			}
			start := time.Now()
			code, out := r.run(env, "agent", "t", "a", r.proj, "conduct", r.root+"/brief.md")
			took := time.Since(start)
			if code == 0 || took < c.bound || took > c.bound+10*time.Second {
				t.Errorf("exit %d after %s, want a failure after %s and within 10 s more:\n%s", code, took, c.bound, out)
			}
			pid, err := strconv.Atoi(strings.TrimSpace(r.read("hung")))
			if err != nil {
				t.Fatalf("no call hung: %v\n%s\n%s", err, out, r.read("herdr.log"))
			}
			if statusTestAlive(pid) {
				_ = syscall.Kill(pid, syscall.SIGKILL)
				t.Errorf("the hung call, pid %d, still ran after the start ended", pid)
			}
		})
	}
}

// movedAgentsSocket is a unix socket for HERDR_SOCKET_PATH, in a folder short enough for a socket's path.
func movedAgentsSocket(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("/tmp", "ma")
	if err != nil {
		t.Fatal(err)
	}
	l, err := net.Listen("unix", dir+"/s")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = l.Close(); _ = os.RemoveAll(dir) })
	return dir + "/s"
}

// movedAgentsClock is herdr with a clock of simulated milliseconds since the agent started ($H/ms): an
// agent prompt moves it on by its --timeout, or to $H/late when that comes first, and each agent get by
// 5000. The new builder reads working once it reaches $H/late. $H/mode makes a call fail:
//   - nobase gives no status before the first prompt;
//   - resend-fails and blocked fail the second prompt;
//   - blocked-kept is blocked, with a new pane that cannot be closed;
//   - hiccup gives no status once a list follows a prompt.
var movedAgentsClock = map[string]string{
	"on-agent-start": `echo 0 > "$H/ms"; echo 0 > "$H/prompts"` + "\n",
	"on-agent-prompt": movedAgentsClockRead + `for t; do :; done; p=$((p + 1)); echo "$p" > "$H/prompts"; end=$((ms + t))
case "$mode:$p" in
  resend-fails:2) echo '{"error":{"code":"server_unavailable"}}' >&2; exit 1 ;;
  blocked*:1) echo "$end" > "$H/ms"; exit 1 ;;
  blocked*:2) touch "$H/isblocked"; echo '{"error":{"code":"agent_blocked"}}' >&2; exit 1 ;;
esac
if [ "$end" -ge "$late" ]; then echo "$late" > "$H/ms"; status working; exit; fi
echo "$end" > "$H/ms"; echo '{"error":{"code":"timeout"}}' >&2; exit 1
`,
	"on-agent-get": movedAgentsClockRead + `[ "$mode:$p" != nobase:0 ] || exit 1
[ "$mode" != hiccup ] || [ ! -e "$H/reread" ] || exit 1
ms=$((ms + 5000)); echo "$ms" > "$H/ms"
if [ -e "$H/isblocked" ]; then status blocked; elif [ "$ms" -ge "$late" ]; then status working; else status idle; fi
exit
`,
	"on-agent-list": movedAgentsClockRead + `[ "$p" = 0 ] || [ -e "$H/reread" ] || echo "$ms" > "$H/reread"` + "\n",
	"on-tab-close":  movedAgentsClockRead + `[ "$mode" != blocked-kept ] || grep -q " w:1 " "$H/agents" || exit 1` + "\n",
	"on-pane-close": movedAgentsClockRead + `[ "$mode" != blocked-kept ] || grep -q " w:1 " "$H/agents" || exit 1` + "\n",
}

const movedAgentsClockRead = `read -r ms < "$H/ms"; read -r late < "$H/late"; read -r p < "$H/prompts"; mode=$(cat "$H/mode")
`

// A step-up to a model slow to show it is working is no failure: a brief that may have gone out is read
// again over 300 s of the clock in the pane it has, and closed only when it is still idle then. If the
// window's length, the second read, the closes, the --resume marker, the agents.tsv line, the outcome
// or what the lead is told changes, that case goes red.
func TestMovedAgentsSlowStart(t *testing.T) {
	t.Parallel()
	bin := movedAgentsBin(t)
	const (
		never  = 1 << 30
		said   = "s's fable builder has not shown it took up its brief; its pane is kept and read again for 300s"
		after  = "s's fable builder took up its brief after all"
		ok     = "ok (stalled: opus -> fable)"
		resume = "step-up --resume s"
	)
	for _, c := range []struct {
		name, from, mode string
		late, timeout    int
		// want is the exit code, the prompts' timeouts, the clock at the second read, the escalate and
		// step-up:failed outcomes, the closes, the marker and the newest agents.tsv line.
		want string
		says []string
	}{
		{"opus has 60 s for its brief", "sonnet", "", 130000, 0,
			"0|60000|125000|ok (stalled: sonnet -> opus)||1|gone|code opus high", nil},
		{"a fable working after 90 s is not read again", "opus", "", 90000, 0,
			"0|60000||" + ok + "||1|gone|escalate fable xhigh", []string{"!" + said}},
		{"SWARM_PROMPT_TIMEOUT_MS sets the window, and a late rung is rescued", "opus", "", 90000, 10000,
			"0|10000|25000|" + ok + "||1|gone|escalate fable xhigh", []string{said, after}},
		{"a brief herdr sent is not sent again", "opus", "resend-fails", 90000, 10000,
			"0|10000|25000|" + ok + "||1|gone|escalate fable xhigh", []string{"it was not sent again", after}},
		{"a rung that may not have its brief is read again", "opus", "nobase", 90000, 10000,
			"0|10000|20000|" + ok + "||1|gone|escalate fable xhigh", []string{"may or may not have the brief", after}},
		{"a rung blocked before its brief is closed at once", "opus", "blocked", 90000, 10000,
			"1|10000,10000|25000||ok (start failed)|2|kept|code-sonnet opus high", []string{"(agent_blocked)", "!" + said}},
		{"a blocked rung herdr cannot close is named", "opus", "blocked-kept", 90000, 10000,
			"1|10000,10000|25000||ok (start failed)|3|kept|code-sonnet opus high", []string{"s's fable builder's pane could not be closed: look at it (herdr agent read s) before resuming; " +
				"the resume retires an idle agent there and refuses one that works or waits"}},
		{"a rung with no status in the second read is kept", "opus", "hiccup", never, 10000,
			"1|10000|25000||ok (start unclear)|1|kept|escalate fable xhigh", []string{"s's fable builder: herdr gave no status for it",
				"its pane is kept: look at it (herdr agent read", resume}},
		{"a fable that never works is closed after 300 s more, and a resume rescues a slow one", "opus", "", never, 0,
			"1|60000|155000||ok (start failed)|2|kept|code-sonnet opus high", []string{said, "step-up: s's fable builder is closed", "run swarm.sh " + resume}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			r := movedAgentsNew(t, bin, movedAgentsLadder, c.from)
			for name, body := range movedAgentsClock {
				r.write(name, body)
			}
			r.write("claude.json", "[]") // no session of the new rung's to read
			r.write("late", fmt.Sprintln(c.late))
			r.write("mode", c.mode)
			r.write("ms", "0\n")
			r.write("prompts", "0\n")
			var env []string
			if c.timeout > 0 {
				env = []string{"SWARM_PROMPT_TIMEOUT_MS=" + strconv.Itoa(c.timeout)}
			}
			code, out := r.run(env, "step-up", "s", "stalled")
			state := func() string {
				return strings.Join([]string{strconv.Itoa(code), r.timeouts(), strings.TrimSpace(r.read("reread")), r.events("escalate", "s"),
					r.events("step-up:failed", "s"), strconv.Itoa(r.calls("tab close", "pane close")), r.marker(), r.newest()}, "|")
			}
			r.is("the step-up", state(), c.want)
			r.says(out, c.says...)
			if c.late != never || c.mode != "" {
				return
			}
			r.is("the clock at the close", strings.TrimSpace(r.read("ms")), "455000")
			r.write("late", "90000\n")
			code, out = r.run([]string{"SWARM_PROMPT_TIMEOUT_MS=10000"}, "step-up", "--resume", "s")
			r.says(out, after)
			r.is("the resume", fmt.Sprint(code, r.events("escalate", "s"), r.marker()), "0"+ok+"gone")
		})
	}
}

// timeouts is each agent prompt's --timeout, joined by commas.
func (r *movedAgentsRig) timeouts() string {
	var out []string
	for line := range strings.Lines(r.read("herdr.log")) {
		if _, ms, ok := strings.Cut(line, "--until blocked --timeout "); ok {
			out = append(out, strings.Fields(ms)[0])
		}
	}
	return strings.Join(out, ",")
}

// builder records s's builder in agents.tsv: its role, model and effort.
func (r *movedAgentsRig) builder(role, model, effort string) {
	r.t.Helper()
	r.write("proj/.swarm/agents.tsv", strings.Join([]string{"2026-10-01", role, "s", "claude", model, effort, "sess-s\n"}, "\t"))
}

// A step-up's brief, from the real story, worktree, PRs and review: s is stacked on p, whose PR is open,
// closed, merged, or merged with a conflict against main. If the brief loses a part, pastes one that is
// not s's own, is written before the old builder's last write, or diffs files past its cap, a case goes red.
func TestMovedAgentsHandover(t *testing.T) {
	t.Parallel()
	bin := movedAgentsBin(t)
	const merged = `case "$*" in *story/p*merged*) echo 1; exit ;; *story/p*) exit ;; esac` + "\n"
	for _, c := range []struct {
		name, gh, main string
		says           []string
	}{
		{"open", `case "$*" in *story/p*) echo https://github.com/o/proj/pull/4; exit ;; esac` + "\n", "", []string{
			"with `Merge after https://github.com/o/proj/pull/4` in its body", "!PARENT-WORK", "FINDING: the guard is missing"}},
		{"closed, its branch still on origin", `case "$*" in *story/p*) exit ;; esac` + "\n", "", []string{
			"+PARENT-WORK", "!Merge after", "!FINDING", "/.swarm/reviews/s.md) was of 0000, not this branch's HEAD"}},
		{"squash-merged", merged, `echo PARENT-WORK > "$P/parent.txt"`, []string{"!PARENT-WORK",
			"This story was stacked on p, whose PRs have merged: merge `origin/main` into your branch before you push"}},
		{"merged, and main conflicts", merged, `echo MAIN-EDIT > "$P/work.txt"`, []string{"!<<<<<<<",
			"This story was stacked on p, whose PRs have merged, and merging `origin/main` into your branch conflicts"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			r := movedAgentsNew(t, bin, movedAgentsLadder, "sonnet")
			r.sh(`g -C "$P" worktree add -q --no-track -b story/p "$P-wt/p" origin/main; echo PARENT-WORK > "$P-wt/p/parent.txt"
g -C "$P-wt/p" add -A; g -C "$P-wt/p" commit -qm parent; g -C "$P-wt/p" push -q origin story/p
g -C "$W" rebase -q story/p; echo OWN-WORK > "$W/work.txt";
printf '# notes\n\140\140\140sh\necho hi\n\140\140\140\n' > "$W/notes.md"; g -C "$W" add -A; g -C "$W" commit -qm more
echo UNTRACKED-WORK > "$W/new.txt"
for i in $(seq 10 39); do echo past > "$W/zz-past-$i.txt"; done
echo MAIN-ONLY > "$P/main.txt"; ` + c.main + `
g -C "$P" add -A; g -C "$P" commit -qm main; g -C "$P" push -q origin main
printf '2026-10-01T09:00:00Z\tstacked\ts\tw:1\tok (on p)\n2026-10-01T09:00:01Z\tstory\ts\tw:1\tok\n' > "$P/.swarm/events.tsv"
head=0000; [ ` + strconv.Quote(c.name) + ` != open ] || head=$(g -C "$W" rev-parse HEAD)
printf 'head: %s\nFINDING: the guard is missing\n' "$head" > "$P/.swarm/reviews/s.md"`)
			r.write("proj-wt/s/zz-big.txt", strings.Repeat("a long line\n", 5000))
			r.write("on-gh", c.gh)
			r.write("on-tab-close", `echo LATE-WORK > "$H/proj-wt/s/late.txt"`+"\n")
			code, out := r.run([]string{"GIT_TRACE=" + r.root + "/git.trace"}, "step-up", "s", "findings-3")
			r.is("the step-up", fmt.Sprint(code, r.events("escalate", "s"), r.newest(), r.read("proj/.swarm/board-state/stories/s")), "0ok (findings-3: sonnet -> opus)code opus high")
			r.says(out, "stepped up: s from sonnet to opus (code)")
			r.says(r.read("herdr.log"), "tab close w:t1\n", "--cwd "+r.wt+" ")
			r.is("the branch and its work", r.sh(`g -C "$W" rev-parse --abbrev-ref HEAD; cat "$W/work.txt"`), "story/s\nOWN-WORK")
			brief := r.read("proj/.swarm/briefs/s.md")
			r.says(brief, append(c.says, "Implement docs/stories/s.md", "### The story, as the board holds it\n\n---\nstatus: ready\n", "+OWN-WORK", "+UNTRACKED-WORK", "+LATE-WORK",
				"!MAIN-ONLY", "- test: https://ci/run/9", "models line: `Models: sonnet, opus`", "\n````diff\n", "+```sh")...)
			if n := strings.Count(brief, "+a long line"); n == 0 || n >= 400 {
				t.Errorf("the brief holds %d lines of the long file, want it cut at 400 lines in all", n)
			}
			if n := strings.Count(r.read("git.trace"), "diff --no-index"); n == 0 || n >= 10 {
				t.Errorf("%d diffs of untracked files, want them to stop at the cap, before the 30 past it", n)
			}
		})
	}
}

// Each build steps up in its own role and effort, to the next rung min_model allows, and its brief says
// what its PR and the PR's checks are. If a role, an effort, the floor or one of those words is lost,
// that case goes red.
func TestMovedAgentsRungs(t *testing.T) {
	t.Parallel()
	bin := movedAgentsBin(t)
	for _, c := range []struct{ kind, role, model, config, checks, prs, want, says string }{
		{"docs", "docs", "sonnet", "", `echo "no checks reported on the branch" >&2; exit 1`, "", "docs opus medium", "No checks reported on https://github.com/o/proj/pull/5."},
		{"chore", "chore", "haiku", "", `echo "API rate limit exceeded" >&2; exit 1`, "", "chore sonnet medium", "gh could not list https://github.com/o/proj/pull/5's checks"},
		{"chore", "chore", "haiku", "min_model = opus\n", "exit 0", "", "chore opus medium", "None failing on https://github.com/o/proj/pull/5."},
		{"code", "code", "opus", "", "exit 0", `[{"state":"CLOSED","url":"https://github.com/o/proj/pull/6","autoMergeRequest":null}]`, "escalate fable xhigh", "No open PR on story/s."},
	} {
		t.Run(c.role+" on "+c.model+" "+c.config, func(t *testing.T) {
			t.Parallel()
			r := movedAgentsNew(t, bin, movedAgentsLadder+c.config, c.model)
			r.builder(c.role, c.model, "medium")
			r.sh(`story s "kind: ` + c.kind + `"`)
			r.write("on-gh", `case "$*" in "pr checks "*) `+c.checks+` ;; esac`+"\n")
			if c.prs != "" {
				r.write("prs.json", c.prs)
			}
			_, out := r.run(nil, "step-up", "s", "stalled")
			r.says(out, "stepped up: s")
			r.is("the rung", r.newest(), c.want)
			r.says(r.read("proj/.swarm/briefs/s.md"), c.says)
		})
	}
}

// movedAgentsStep is one run in a series on one project: what is done before it, and undone after it, and
// what it says.
type movedAgentsStep struct{ name, before, after, args, says string }

// A step-up refused before its builder closes exits 1, says why, and closes, starts, marks and logs
// nothing. If a refusal comes after the close, or leaves a trace, its step goes red.
func TestMovedAgentsStepUpRefused(t *testing.T) {
	t.Parallel()
	r := movedAgentsNew(t, movedAgentsBin(t), movedAgentsLadder, "sonnet")
	const story = `story s "kind: code"`
	merged := `sed 's/OPEN/MERGED/' "$R/prs.json" > "$R/x"; cp "$R/prs.json" "$R/prs.keep"; mv "$R/x" "$R/prs.json"`
	auto := `sed 's/:null/:{"enabledAt":"x"}/' "$R/prs.json" > "$R/x"; cp "$R/prs.json" "$R/prs.keep"; mv "$R/x" "$R/prs.json"`
	const prs, tsv = `mv "$R/prs.keep" "$R/prs.json"`, `printf '2026-10-01\t%s\ts\tclaude\t%s\thigh\tsess-s\n' `
	agents := ` > "$P/.swarm/agents.tsv"`
	for _, c := range []movedAgentsStep{
		{"its pane does not close", `echo 'exit 1' | tee "$R/on-tab-close" > "$R/on-pane-close"`, "", "s findings-3",
			"s's builder pane could not be closed, so it may still be working in its worktree; nothing was stepped up"},
		{"a pane found through herdr does not close", `echo "w:1 renamed" > "$P/.swarm/state/s"`,
			`echo "w:1 s" > "$P/.swarm/state/s"; rm "$R/on-tab-close" "$R/on-pane-close"`, "s findings-3", "could not be closed, so it is still open"},
		{"an env: name that is not set", `story s "kind: code" "env: [LADDER_TEST_UNSET_NAME]"`, story, "s stalled", "env: LADDER_TEST_UNSET_NAME is not set here"},
		{"a child held for review", `story s "kind: code" "held_by: p"`, story, "s stalled", "s is held until its parents merge (held_by:)"},
		{"a merged PR", merged, prs, "s ci-red-2", "a PR on story/s has merged or is set to auto-merge"},
		{"an auto-merging PR", auto, prs, "s ci-red-2", "a PR on story/s has merged or is set to auto-merge"},
		{"PRs gh cannot list", `echo 'exit 1' > "$R/on-gh"`, `rm "$R/on-gh"`, "s stalled", "could not list the PRs on story/s"},
		{"a two-word trigger", "", "", "s stalled+no-pr", "the trigger must be one of findings-3, ci-red-2, stalled, no-pr"},
		{"an unknown trigger", "", "", "s bored", "the trigger must be one of findings-3, ci-red-2, stalled, no-pr"},
		{"nothing to resume", "", "", "--resume s", "no step-up of 's' waits to start"},
		{"a verify build", tsv + `verify haiku` + agents, "", "s stalled", "s's build is verify, which steps up as verify, a role nothing starts now; nothing was closed"},
		{"the top rung", tsv + `escalate fable` + agents, "", "s stalled", "at or above escalate_ladder's top rung"},
		{"the ladder off", tsv + `code-sonnet sonnet` + agents + `; : > "$P/.claude/swarm/config"`, "", "s stalled", "escalate_ladder is empty (off)"},
	} {
		r.sh(c.before)
		args := strings.Fields(c.args)
		for i := range args {
			args[i] = strings.ReplaceAll(args[i], "+", " ")
		}
		r.write("herdr.log", "")
		code, out := r.run(nil, append([]string{"step-up"}, args...)...)
		r.says(out, c.says)
		r.is(c.name, fmt.Sprint(code, r.calls("agent start"), r.marker(), r.events("escalate", "s"), r.events("step-up:failed", "s"), r.sh(`cut -d" " -f1,2 "$R/agents"`)), "1 0gones w:1")
		r.sh(c.after)
	}
}

// A step-up that stops once its builder is closed starts nothing, keeps its marker and logs why, and a
// resume of it does the same until the cause is gone; then it writes the brief and starts the rung. A
// resume refused before that, by another's lock, logs nothing. If a stop is passed over, loses its
// marker or its line, or a resume cannot start after it, its step goes red.
func TestMovedAgentsStepUpStops(t *testing.T) {
	t.Parallel()
	r := movedAgentsNew(t, movedAgentsBin(t), movedAgentsLadder, "sonnet")
	gd := r.sh(`g -C "$W" rev-parse --absolute-git-dir`)
	const resume = "--resume s"
	for i, c := range []movedAgentsStep{
		{"an index.lock", `touch "` + gd + `/index.lock"`, `rm "` + gd + `/index.lock"`, "s stalled", "s's sonnet builder is closed, but its worktree " + r.wt + " holds " + gd +
			"/index.lock, a git step left unfinished: finish or abort it there, then run swarm.sh step-up --resume s"},
		{"a merge in progress", `g -C "$W" rev-parse HEAD > "` + gd + `/MERGE_HEAD"`, `rm "` + gd + `/MERGE_HEAD"`, resume, "holds " + gd + "/MERGE_HEAD"},
		{"no default branch", `mv "$R/origin.git" "$R/gone.git"`, `mv "$R/gone.git" "$R/origin.git"`, resume, "origin's default branch could not be read (see above); once it can, run swarm.sh step-up --resume s"},
		{"no git worktree", `mv "$W/.git" "$R/keep.git"`, `mv "$R/keep.git" "$W/.git"`, resume, "step-up: s: git cannot read the worktree " + r.wt + "; once that is fixed, run swarm.sh step-up --resume s"},
		{"no brief to write", `mkdir "$P/.swarm/briefs/s.md"`, `rmdir "$P/.swarm/briefs/s.md"`, resume, "s.md"},
		{"a story made kind: lead", `story s "kind: lead"`, `story s "kind: code"`, resume, "s is kind: lead, which no agent builds"},
		{"another step-up's lock", `mkdir -p "$P/.swarm/locks/step-up-s"; echo ` + strconv.Itoa(os.Getpid()) + ` > "$P/.swarm/locks/step-up-s/pid"`,
			`rm -r "$P/.swarm/locks/step-up-s"`, resume, "another step-up of s is running"},
		{"a tab herdr does not open", `echo 'echo "{\"error\":{\"code\":\"tab_failed\"}}" >&2; exit 1' > "$R/on-tab-create"`, `rm "$R/on-tab-create"`, resume, "herdr could not open a pane"},
	} {
		r.sh(c.before)
		code, out := r.run(nil, append([]string{"step-up"}, strings.Fields(c.args)...)...)
		r.says(out, c.says, "!did not take the agent's environment")
		r.is(c.name, fmt.Sprint(code, r.calls("agent start"), r.marker(), r.events("escalate", "s"), r.sh(`head -n 1 "$P/.swarm/briefs/s.step-up" | cut -d" " -f1-4; tail -n 1 "$P/.swarm/briefs/s.step-up"`)),
			"1 0keptstalled sonnet opus code\nclosed")
		if i == 0 && r.read("proj/.swarm/briefs/s.md") != "" {
			t.Errorf("%s: a brief was written", c.name)
		}
		r.sh(c.after)
	}
	r.is("each stop's line", r.events("step-up:failed", "s"), "ok (git step unfinished: index.lock),ok (git step unfinished: MERGE_HEAD),ok (default branch unread),"+
		"ok (worktree unreadable),ok (exit 1),ok (step-up: s is kind: lead, which no agent builds; nothing was closed),ok (start failed)")
	code, _ := r.run(nil, "step-up", "--resume", "s")
	r.is("the resume", fmt.Sprint(code, r.events("escalate", "s"), r.marker(), r.newest()), "0ok (stalled: sonnet -> opus)gonecode opus high")
	r.says(r.read("proj/.swarm/briefs/s.md"), "Implement docs/stories/s.md")
}

// movedAgentsReview opens s's review agent in pane w:2, as review-agent leaves it.
const movedAgentsReview = `echo "w:2 review-s" >> "$P/.swarm/state/s"; echo "review-s w:2 idle" >> "$R/agents"
printf '2026-10-18\treview\treview-s\tclaude\tsonnet\thigh\tsess-r\n' >> "$P/.swarm/agents.tsv"
`

// movedAgentsTold is two findings rounds of s's build.
const movedAgentsTold = `printf '2026-10-18T10:0%s:00Z\ttell:findings\ts\tw:1\tok\n' 1 2 >> "$P/.swarm/events.tsv"
`

// movedAgentsQuick makes a session's first turn end before anyone reads it: the brief writes a turn in the log, a
// second passes, and Claude Code lists the session as $H/after says. A /goal writes its goal_status entry.
const movedAgentsQuick = `cat > "$R/on-agent-start" <<'END'
a="$*"; a="${a#*--session-id }"; echo "${a%% *}" > "$H/sid"
END
cat > "$R/on-agent-prompt" <<'END'
now=$(date -u +%Y-%m-%dT%H:%M:%SZ); sid=$(cat "$H/sid")
case "$4" in
  "/goal "*) c=$(echo "${4#/goal }" | sed 's/["\\]/\\&/g')
    echo "{\"type\":\"attachment\",\"timestamp\":\"$now\",\"attachment\":{\"type\":\"goal_status\",\"met\":false,\"sentinel\":true,\"condition\":\"$c\"}}" ;;
  *) echo "{\"type\":\"assistant\",\"timestamp\":\"$now\",\"message\":{\"model\":\"m\",\"content\":[]}}"
    sleep 1; echo "[{\"sessionId\":\"$sid\",\"status\":\"$(cat "$H/after")\"}]" > "$H/claude.json" ;;
esac >> "$H/projects/p/$sid.jsonl"
END
`

// movedAgentsTestRun is ps's table and herdr's process info for a builder whose tool shell runs the test
// command %[2]s, for as long as %[1]s says.
const movedAgentsTestRun = `printf '%%s\n' '100 1 3:00:00 -zsh' '200 100 3:00:00 claude' '300 200 %[1]s /bin/zsh -c %[2]s' '310 300 %[1]s %[2]s' > "$R/ps"
echo '{"result":{"process_info":{"pane_id":"w:1","shell_pid":100}}}' > "$R/info-w:1"
`

// The commands that step a build up on their own: a close with no PR, a stall wait --stall finds and a
// third findings tell. If one steps up with the ladder off or at its top, does not with it on, closes or
// counts what it should not, or carries on past a step-up that failed partway, its case goes red.
func TestMovedAgentsTriggers(t *testing.T) {
	t.Parallel()
	bin := movedAgentsBin(t)
	const (
		busy      = `echo '[{"sessionId":"sess-s","status":"busy"}]' > "$R/claude.json"` + "\n"
		startFail = `echo 'echo "start refused" >&2; exit 1' > "$R/on-agent-start"` + "\n"
		lock      = `mkdir -p "$P/.swarm/locks/step-up-s"; echo %d > "$P/.swarm/locks/step-up-s/pid"` + "\n"
		noPR      = "ok (no-pr: sonnet -> opus)"
		third     = "ok (findings-3: sonnet -> opus)"
		stalled   = "ok (stalled: sonnet -> opus)"
		round3    = "was not told: these were findings round 3 of its build, so it was stepped up"
		noWait    = "SWARM_PROMPT_TIMEOUT_MS=2000"
	)
	gone := exec.Command("true")
	if err := gone.Run(); err != nil {
		t.Fatal(err)
	}
	lockBy := func(pid int) string { return fmt.Sprintf(lock, pid) }
	bg := `printf '{"type":"user","timestamp":"%s","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"t2","content":"Command running in background with ID: b2"}]},"toolUseResult":{"backgroundTaskId":"b2"}}\n' ` +
		time.Now().UTC().Add(-time.Hour).Format(time.RFC3339) + ` > "$R/projects/p/sess-s.jsonl"` + "\n"
	for _, c := range []struct {
		name, config, model, before, env, args string
		// want is the exit code, the escalate and step-up:failed outcomes, the closes logged, the attempts and the marker.
		want string
		says []string // in the output, events.tsv, herdr's calls and s's brief
	}{
		{"close", "+", "sonnet", "", "", "close s", "0|" + noPR + "||0||gone", []string{"\tincident\ts\t", "idle-no-pr"}},
		{"close, ladder off, a step-up's lock held", "", "sonnet", lockBy(os.Getpid()), "", "close s", "0|||1|1|gone", []string{"idle-no-pr", "!another step-up"}},
		{"close at the top rung", "+", "fable", "", "", "close s", "0|||1|1|gone", nil},
		{"close, the start fails", "+", "sonnet", startFail, "", "close s", "1||ok (start failed)|1||kept", []string{
			"step-up failed: s stopped after its builder was closed. wait --lead tells the lead, whose exit is swarm.sh step-up --resume s once the cause is fixed; leave s alone: do not close, retry, tell or list it\n",
			"close: s's step-up failed partway, after its builder was closed, so nothing more was closed or counted; wait --lead tells the lead, so leave s alone", "!list it for the lead"}},
		{"close, the brief cannot be written", "+", "sonnet", `mkdir -p "$P/.swarm/briefs/s.md"`, "", "close s", "1||ok (exit 1)|1||kept", []string{"step-up failed: s stopped"}},
		{"close, git cannot read the worktree", "+", "sonnet", `rm "$W/.git"`, "", "close s", "0|||1||gone", []string{"!step-up failed", "swarm: s: kept its worktree ", ": its worktree could not be read by git."}},
		{"close, a running step-up's lock", "+", "sonnet", lockBy(os.Getpid()), "", "close s", "1|||1||gone", []string{"another step-up or a restart of s is running", "!tab close"}},
		{"close, a gone step-up's lock", "+", "sonnet", lockBy(gone.Process.Pid), "", "close s", "0|" + noPR + "||0||gone", nil},
		{"close, the /goal does not set", "+goal = 30\n", "sonnet", "", noWait, "close s met", "0|" + noPR + "||0||gone", []string{"/goal did not set", "!step-up failed"}},
		{"close, the rung's first turn is over", "+goal = 30\n", "sonnet", movedAgentsQuick + `echo idle > "$R/after"`, noWait, "close s met", "0|" + noPR + "||0||gone", []string{"!/goal did not set"}},
		{"stall", "+", "sonnet", busy, "OLD", "wait --stall s 3000", "0|" + stalled + "||0||gone", []string{"stepped up: s", "!\nstalled:", "sonnet -> opus) ~~ bg=0 test=0 sign=0"}},
		{"stall, ladder off", "", "sonnet", busy, "OLD", "wait --stall s 3000", "3|||0||gone", []string{"\nstalled: working", "\tstalled: working", " role=code-sonnet bg=0 test=0 sign=0"}},
		{"stall, a live background task", "+", "sonnet", busy + bg, "OLD", "wait --stall s 3000", "1|||0||gone", []string{"busy\n", "!\nstalled:"}},
		{"by hand, a live background task", "+", "sonnet", busy + bg, "", "step-up s stalled", "0|" + stalled + "||0||gone", []string{"~~ bg=1 test=0 sign=0"}},
		{"stall, make test for 10 minutes", "+", "sonnet", busy + fmt.Sprintf(movedAgentsTestRun, "10:00", "make test"), "OLD", "wait --stall s 3000", "1|||0||gone", []string{"busy\n", "!\nstalled:"}},
		{"stall, make test for 2 hours 30", "", "sonnet", busy + fmt.Sprintf(movedAgentsTestRun, "2:30:00", "make test"), "OLD", "wait --stall s 3000", "1|||0||gone", []string{"busy\n", "!\nstalled:"}},
		{"stall, go test for 10 minutes", "+", "sonnet", busy + fmt.Sprintf(movedAgentsTestRun, "10:00", "/usr/local/go/bin/go test ./..."), "OLD", "wait --stall s 3000", "1|||0||gone", []string{"busy\n", "!\nstalled:"}},
		{"tell", "+", "sonnet", movedAgentsTold, "", "tell s findings F", "1|" + third + "||0||gone", []string{round3, "\nfix it\n", "!told s"}},
		{"tell, ladder off", "", "sonnet", movedAgentsTold, "", "tell s findings F", "0|||0||gone", []string{"told s", "From the conductor:\n"}},
		{"tell, step_up_findings = 2", "+step_up_findings = 2\n", "sonnet", strings.Replace(movedAgentsTold, " 1 2 ", " 1 ", 1), "", "tell s findings F", "1|ok (findings-2: sonnet -> opus)||0||gone",
			[]string{"was not told: these were findings round 2 of its build"}},
		{"tell, a new build by hand", "+", "sonnet", movedAgentsTold + `printf '2026-10-18T11:00:00Z\tagent\ts\tw:1\tok\n' >> "$P/.swarm/events.tsv"`, "", "tell s findings F", "0|||0||gone", []string{"told s"}},
		{"tell, past the third", "+", "sonnet", movedAgentsTold + movedAgentsTold, "", "tell s findings F", "1|" + third + "||0||gone", nil},
		{"tell from the review pane", "+", "sonnet", movedAgentsReview, "HERDR_PANE_ID=w:2", "tell s findings F", "0|||0||gone", []string{"From the review agent:\n", "\ttell:findings\ts\tw:2\tok"}},
		{"tell from the review pane, the third", "+", "sonnet", movedAgentsReview + movedAgentsTold, "HERDR_PANE_ID=w:2", "tell s findings F", "1|" + third + "||0||gone", []string{round3}},
		{"tell from the review pane, goal on", "+goal = 4\n", "sonnet", movedAgentsReview + movedAgentsQuick + `echo sess-s > "$R/sid"; echo busy > "$R/after"`, "HERDR_PANE_ID=w:2", "tell s findings F", "0|||0||gone",
			[]string{"agent prompt w:1 /goal The goal: the review agent's findings, sent to you just before this goal, are addressed"}},
		{"tell from another pane", "+", "sonnet", movedAgentsReview, "HERDR_PANE_ID=w:9", "tell s findings F", "0|||0||gone", []string{"From the conductor:\n", "!From the review agent"}},
		{"tell from the builder of a story called review-s", "+", "sonnet", strings.ReplaceAll(movedAgentsReview, `review\treview-s`, `code\treview-s`), "HERDR_PANE_ID=w:2", "tell s findings F", "0|||0||gone",
			[]string{"From the conductor:\n", "!From the review agent"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			r := movedAgentsNew(t, bin, strings.Replace(c.config, "+", movedAgentsLadder, 1), c.model)
			r.write("prs.json", "[]")
			r.write("fix.md", "fix it\n")
			r.sh(`mkdir -p "$P/.swarm/briefs"` + "\n" + c.before)
			env := []string{c.env}
			if c.env == "OLD" {
				env = []string{fmt.Sprintf("%s=%d", waitEnvStarted, r.old.Unix())}
			}
			args := strings.Fields(c.args)
			if last := len(args) - 1; args[last] == "F" {
				args[last] = r.root + "/fix.md"
			}
			code, out := r.run(env, args...)
			closes := strings.Count(r.read("proj/.swarm/events.tsv"), "\tclose\t")
			all := "\n" + out + r.read("proj/.swarm/events.tsv") + r.read("herdr.log") + r.read("proj/.swarm/briefs/s.md")
			r.is("the end", fmt.Sprintf("%d|%s|%s|%d|%s|%s", code, r.events("escalate", "s"), r.events("step-up:failed", "s"), closes, r.attempts(), r.marker()), c.want)
			r.says(all, c.says...)
			if _, err := os.Stat(r.wt); err != nil && r.attempts() == "" {
				t.Errorf("the worktree is gone: %v", err)
			}
		})
	}
}

// movedAgentsChecks is gh for story/s's open PR, #5, whose head is $H/head, or $H/head-now by the time
// a red head is scanned: one check run, red.
const movedAgentsChecks = `case "$*" in
  "pr view 5 "*headRefName*) echo "$(cat "$H/head") MERGEABLE main OPEN - story/s" ;;
  "pr view 5 "*"--json headRefOid "*) cat "$H/head-now" ;;
  "api --paginate repos/"*"/pulls?"*) echo "5 $(cat "$H/head") story/s $(($(date +%s) - 10))" ;;
  "api repos/"*"/pulls/5 "*) echo MERGEABLE ;;
  "repo view"*/other*) echo o/other ;;
  "repo view"*) echo o/proj ;;
  "api --paginate"*check-runs*) echo '{"total_count":1,"check_runs":[{"name":"test","status":"completed","conclusion":"failure","html_url":"https://ci/1"}]}' ;;
  "api --paginate"*status*) echo '{"total_count":0,"statuses":[]}' ;;
  "api"*check-runs*) echo "1 0" ;;
  "api repos/"*) ;;
  *) false ;;
esac && exit
`

// The second red head of a build's PR steps it up when a conductor's watch or a wait-pr in the review
// agent's pane sees it, and only with the ladder on. If a run that must not count red heads does (a bare
// watch, another repo's, another pane's wait-pr, one whose head the PR has moved past or whose pane lacks
// the story's env: names), or one that must does not, its case goes red.
func TestMovedAgentsRedHeads(t *testing.T) {
	t.Parallel()
	bin := movedAgentsBin(t)
	const up, watch, waitPR = "ok (ci-red-2: sonnet -> opus)", "watch --backlog", "wait-pr https://github.com/o/proj/pull/5"
	type run struct{ pane, args, head string } // head is a head's letter, then the letter it has moved on to
	for _, c := range []struct {
		name, config, before string
		runs                 []run
		want                 string // the escalate outcomes after each run, and the heads noted red
	}{
		{"watch", movedAgentsLadder, "", []run{{"", watch, "a"}, {"", watch, "b"}}, "|" + up + "|a b"},
		{"watch, ladder off", "", "", []run{{"", watch, "a"}, {"", watch, "b"}}, "||"},
		{"a bare watch", movedAgentsLadder, "", []run{{"", "watch", "a"}, {"", "watch", "b"}}, "||"},
		{"a PR of a second repo", movedAgentsLadder, `mkdir "$R/other"; g -C "$R/other" init -q; g -C "$R/other" remote add origin "$R/other.git"; echo "repos_dir = $R" >> "$P/.claude/swarm/config"`,
			[]run{{"", watch + " other", "a"}, {"", watch + " other", "b"}}, "||"},
		{"the review pane", movedAgentsLadder, "", []run{{"w:2", waitPR, "a"}, {"w:2", waitPR, "b"}}, "|" + up + "|a b"},
		{"the review pane, ladder off", "", "", []run{{"w:2", waitPR, "a"}, {"w:2", waitPR, "b"}}, "||"},
		{"the builder's pane", movedAgentsLadder, "", []run{{"w:1", waitPR, "a"}, {"w:1", waitPR, "b"}}, "||"},
		{"the lead's pane", movedAgentsLadder, "", []run{{"w:0", waitPR, "a"}, {"w:0", waitPR, "b"}}, "||"},
		{"a head the PR has moved past", movedAgentsLadder, "", []run{{"w:2", waitPR, "a"}, {"w:2", waitPR, "bc"}, {"w:2", waitPR, "b"}}, "||" + up + "|a b"},
		{"an env: name the review pane lacks", movedAgentsLadder, `story s "kind: code" "env: [MOVED_AGENTS_NAME]"`,
			[]run{{"w:2", waitPR, "a"}, {"w:2", waitPR, "b"}, {"", watch, "a"}, {"", watch, "b"}}, "|||" + up + "|a b"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			r := movedAgentsNew(t, bin, c.config, "sonnet")
			r.write("on-gh", movedAgentsChecks)
			r.sh(movedAgentsReview + `printf 'opened %s#5\n' o/proj o/other > "$P/.swarm/state/watch-seen"` + "\n" + c.before)
			got := ""
			for _, run := range c.runs {
				r.write("head", strings.Repeat(run.head[:1], 40)+"\n")
				r.write("head-now", strings.Repeat(run.head[len(run.head)-1:], 40)+"\n")
				env := []string{"HERDR_PANE_ID=" + run.pane}
				if run.args == watch {
					env = append(env, "MOVED_AGENTS_NAME=x")
				}
				code, out := r.run(env, strings.Fields(run.args)...)
				if run.args == waitPR && code != 1 || !strings.Contains(out, "failure") && !strings.Contains(out, "checks finished on "+strings.Repeat(run.head[:1], 7)) && !strings.Contains(out, "stepped up: s") {
					t.Errorf("%s on %s: exit %d, want its checks seen: %s", run.args, run.head, code, out)
				}
				got += r.events("escalate", "s") + "|"
			}
			var red []string
			for line := range strings.Lines(r.read("proj/.swarm/red-heads.tsv")) {
				if f := strings.Fields(line); f[3] == "red" {
					red = append(red, f[1][:1])
				}
			}
			r.is("the step-ups and the red heads", got+strings.Join(red, " "), c.want)
		})
	}
}

// Findings herdr sent count as a round of the build even when the builder was not seen taking them up, and
// the tell says so in the words that fit. If such a tell stops counting, says to send them again when it
// must not, or carries on with no agent to send to, its case goes red.
func TestMovedAgentsTellUnseen(t *testing.T) {
	t.Parallel()
	bin := movedAgentsBin(t)
	const sent = `echo 'echo "{\"result\":{}}"; exit' > "$R/on-agent-prompt"` + "\n"
	for _, c := range []struct {
		name, before string
		code         int
		says         []string
		steps        bool // the next findings tell is round 3
	}{
		{"idle, with no turn since", sent, 1, []string{"the brief was not taken up: herdr sent it the brief twice", "the findings count as a round: read its pane (herdr agent read s) and, if it shows they never arrived, " +
			"send them again as a nudge (swarm.sh tell s nudge <file>), which is not a round"}, true},
		{"no status", sent + `echo exit > "$R/on-agent-get"`, 1, []string{"it may or may not have the brief: herdr sent it the brief once",
			"the findings count as delivered, a findings round of its build, so do not send them again", "!read its pane"}, true},
		{"a codex builder", sent + `printf '2026-10-01\tcode-sonnet\ts\tcodex\tgpt\thigh\t-\n' > "$P/.swarm/agents.tsv"`, 0,
			[]string{"warning: s: herdr sent it the brief once, and herdr did not show the turn start", "told s"}, false},
		{"gone by the send", `echo 'trap ": > \"$H/agents\"" EXIT' > "$R/on-agent-list"`, 1, []string{"s: no agent this project started holds this name now", "!told s"}, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			r := movedAgentsNew(t, bin, movedAgentsLadder, "sonnet")
			r.write("fix.md", "fix it\n")
			r.sh(`printf '2026-10-02T09:00:00Z\tstory\ts\tw:1\tok\n2026-10-02T09:01:00Z\ttell:findings\ts\tw:1\tok\n' > "$P/.swarm/events.tsv"` + "\n" + c.before)
			code, out := r.run(nil, "tell", "s", "findings", r.root+"/fix.md")
			r.is("the exit", strconv.Itoa(code), strconv.Itoa(c.code))
			r.says(out, c.says...)
			if c.steps {
				r.sh(`rm -f "$R"/on-agent-*`)
				_, out = r.run(nil, "tell", "s", "findings", r.root+"/fix.md")
				r.says(out, "these were findings round 3 of its build")
				r.is("the step-up", r.events("escalate", "s"), "ok (findings-3: sonnet -> opus)")
			}
		})
	}
}

// A review agent's third tell, whose step-up fails once the builder is closed, leaves the story's idle
// conductor a note and wakes it; the lead's own resume, failing too, notes no one and keeps the tell's
// findings for the brief. If the note is lost, misaddressed, says nothing of the resume, or is sent twice, this goes red.
func TestMovedAgentsFailedStepUpNote(t *testing.T) {
	t.Parallel()
	r := movedAgentsNew(t, movedAgentsBin(t), movedAgentsLadder, "sonnet")
	r.write("fix.md", "fix it\n")
	r.sh(movedAgentsReview + movedAgentsTold + `story s "kind: code" "epic: rl"
echo "w:3 conduct-rl" > "$P/.swarm/state/rl"; printf '%s\n' "conduct-rl w:3 idle" "review-s w:2 idle" > "$R/keep"; echo "conduct-rl w:3 idle" >> "$R/agents"
echo 'echo "start refused" >&2; exit 1' > "$R/on-agent-start"`)
	code, out := r.run([]string{"HERDR_PANE_ID=w:2"}, "tell", "s", "findings", r.root+"/fix.md")
	r.says(out, "tell: s was not told: its step-up failed partway, after its builder was closed; wait --lead tells the lead, so leave it alone", "!told s")
	r.is("the tell", fmt.Sprint(code, " ", r.marker(), r.events("step-up:failed", "s"), r.events("tell:note", "conduct-rl")), "1 keptok (start failed)ok")
	r.says(r.read("proj/.swarm/inbox/conduct-rl.md"), "swarm.sh sent this note itself, on a failed step-up",
		"s's step-up failed after its builder was closed (start failed)", "swarm.sh step-up --resume s")
	r.says(r.read("herdr.log"), "agent prompt w:3 From swarm: the lead left you a note in ", "Process your inbox now")
	r.sh(`rm "$P/.swarm/inbox/conduct-rl.md" "$R/fix.md"`)
	prompts := r.calls("agent prompt w:3 ")
	code, _ = r.run(nil, "step-up", "--resume", "s")
	r.is("the resume", fmt.Sprint(code, " ", r.events("step-up:failed", "s"), r.events("tell:note", "conduct-rl"), r.calls("agent prompt w:3 ")-prompts, r.read("proj/.swarm/inbox/conduct-rl.md")),
		"1 ok (start failed),ok (start failed)ok0")
	r.sh(`rm "$R/on-agent-start"`)
	code, _ = r.run(nil, "step-up", "--resume", "s")
	r.is("the second resume", fmt.Sprint(code, r.events("escalate", "s"), r.read("proj/.swarm/briefs/s.findings.md")), "0ok (findings-3: sonnet -> opus)")
	r.says(r.read("proj/.swarm/briefs/s.md"), "\nfix it\n")
}

// A conductor's brief names the step-ups, with their thresholds, only with the ladder on. If the brief
// loses them, or names them with the ladder off, this goes red.
func TestMovedAgentsConductBrief(t *testing.T) {
	t.Parallel()
	bin := movedAgentsBin(t)
	for config, lacks := range map[string]string{movedAgentsLadder: "", "": "!"} {
		r := movedAgentsNew(t, bin, config, "sonnet")
		_, out := r.run(nil, "conduct", "--backlog")
		brief := r.read("proj/.swarm/briefs/conduct-backlog.md")
		if brief == "" {
			t.Fatalf("no brief: %s", out)
		}
		r.says(brief, lacks+"swarm.sh steps a build up the escalation ladder", lacks+"findings round 3 of its build", lacks+"red on 2 heads of its build")
	}
}

// swarm.sh status logs a stop on a pane once: an API error or an auto mode denial its last turn ended on.
// The same stop scrolled, retired with its agent, or read between a resume and the redraw is no new one;
// one after a reply, a resume or in a reused pane is. If a stop is logged twice, missed, read off a working
// agent, its own prose or another project's pane, a step goes red.
func TestMovedAgentsStatusStops(t *testing.T) {
	t.Parallel()
	r := movedAgentsNew(t, movedAgentsBin(t), "", "sonnet")
	const (
		reset = "⏺ API Error: Connection error (ECONNRESET)\n"
		deny  = "  ⎿  Error: Permission for this action was denied by the Claude Code auto mode classifier.\n     Reason: real cloud\n> \n"
		again = "> Your last turn stopped on an API error; carry on where you stopped.\n"
		over  = "⏺ API Error: 529 overloaded\n"
	)
	r.write("agents", "s w:1 idle\ns-deny w:2 idle\ns-ok w:3 working\ns-mid w:4 working\ns-prose w:5 idle\ns-again w:6 idle\nforeign w:9 idle\n")
	r.write("proj/.swarm/state/t", "w:2 s-deny\nw:3 s-ok\nw:4 s-mid\nw:5 s-prose\nw:6 s-again\n")
	pane := func(n int, text string) { r.write(fmt.Sprintf("pane-w:%d", n), text) }
	pane(1, "⏺ Running the tests.\n"+reset+"\n> \n")
	pane(2, "⏺ Reading the story.\n  ⎿  Read 40 lines\n⏺ Bash(terraform apply)\n"+deny)
	pane(3, over+"⏺ Carrying on.\n")
	pane(4, "⏺ Retrying.\n"+over)
	pane(5, "⏺ Noted for the brief:\n  commands can be denied by the Claude Code auto mode classifier.\n  API Error: lines mean retry.\n> \n")
	pane(6, "⏺ Working.\n"+again+over+again+over)
	pane(9, "⏺ API Error: foreign\n")
	tell := func(command, name string) {
		r.sh(fmt.Sprintf(`printf '%s\t%s\t%s\tw:me\tok\n' >> "$P/.swarm/events.tsv"`, time.Now().UTC().Format(time.RFC3339), command, name))
	}
	const first = "api-error: API Error: Connection error (ECONNRESET)"
	const denied = "auto-denied: Error: Permission for this action was denied by the Claude Code auto mode classifier."
	const busy = "api-error: API Error: 529 overloaded"
	for _, c := range []struct {
		name, before string
		do           func()
		want         [3]string // s's, s-deny's and s-again's incidents
	}{
		{"the first read", "", func() {}, [3]string{first, denied, busy}},
		{"the same panes", "", func() {}, [3]string{first, denied, busy}},
		{"a reply in s, a scroll in s-deny, a resume of s-again", "", func() {
			pane(1, "⏺ Running the tests.\n"+reset+"\n> \n⏺ Retrying.\n")
			pane(2, "  ⎿  Read 40 lines\n⏺ Bash(terraform apply)\n"+deny+"> carry on\n")
			tell("resume", "s-again")
		}, [3]string{first, denied, busy}},
		{"s-again's resume shown", "", func() { tell("tell:findings", "s"); pane(6, "⏺ Working.\n"+again+over+again+over+again) }, [3]string{first, denied, busy}},
		{"both stop again", "", func() {
			pane(1, "⏺ Running the tests.\n"+reset+"\n> \n⏺ Retrying.\n"+reset)
			pane(6, "⏺ Working.\n"+again+over+again+over+again+over)
		}, [3]string{first + "," + first, denied, busy + "," + busy}},
		{"s retired", "", func() {
			if code, out := r.run(nil, "_retire-agent", "s"); code != 0 || r.read("proj/.swarm/panes/s-done") == "" || r.read("proj/.swarm/panes/s") != "" {
				t.Errorf("_retire-agent: exit %d, s's pane record did not move: %s", code, out)
			}
			r.sh(`sed 's/^s w/s-done w/' "$R/agents" > "$R/x"; mv "$R/x" "$R/agents"`)
		}, [3]string{first + "," + first, denied, busy + "," + busy}},
	} {
		c.do()
		_, out := r.run(nil, "status")
		r.is(c.name, strings.Join([]string{r.events("incident", "s"), r.events("incident", "s-deny"), r.events("incident", "s-again"), r.events("incident", "s-done")}, "|"), strings.Join(c.want[:], "|")+"|")
		if t.Failed() {
			t.Fatal(out)
		}
	}
	r.sh(`sed 's/^s-done w/s-new w/' "$R/agents" > "$R/x"; mv "$R/x" "$R/agents"`)
	r.run(nil, "status")
	r.is("a new agent in s's pane", r.events("incident", "s-new"), first)
	r.is("the panes with no stop", r.events("incident", "s-ok")+r.events("incident", "s-mid")+r.events("incident", "s-prose")+r.events("incident", "foreign"), "")
	if r.read("proj/.swarm/panes/s-ok") == "" || r.read("proj/.swarm/panes/foreign") != "" {
		t.Error("want a record of when s-ok's pane changed, and none of foreign's")
	}
}

// flow counts each stop under its agent's epic: a builder's from its story, a conductor's from its name,
// a retired builder's from the name it had, and one it cannot place under -. A step-up on a stall while a
// task still ran, and a stall a person flagged, are each a false stall. If one is dropped or lands elsewhere, this goes red.
func TestMovedAgentsFlowStops(t *testing.T) {
	t.Parallel()
	r := movedAgentsNew(t, movedAgentsBin(t), "", "opus")
	r.sh(`story s "kind: code" "epic: e1"
printf '2026-10-02T12:0%s\n' '0:00Z	story	s	w:1	ok' '1:00Z	incident	s	w:1	api-error: API Error: x' '2:00Z	incident	conduct-e1	w:1	auto-denied: Error: y' \
  '3:00Z	incident	lost	w:1	api-error: API Error: z' '4:00Z	conduct	e2	w:0	ok' '5:00Z	incident	conduct-e2	w:1	api-error: API Error: w' \
  '6:00Z	incident	s-done	w:1	auto-denied: Error: v' '7:00Z	escalate	s	w:1	ok (stalled: sonnet -> opus) ~~ bg=1 test=0 sign=0' > "$P/.swarm/events.tsv"`)
	r.run(nil, "intervene", "lead-hand", "false-stall", "s was stepped up while its task ran")
	_, out := r.run(nil, "flow")
	r.says(out, "\nepic\tkind\tstops\n-\tapi-error\t1\ne1\tapi-error\t1\ne1\tauto-denied\t2\ne2\tapi-error\t1\n\n", "\n2026-10-02T12:07:00Z\ts\t1\t0\t0\tescalate\n",
		"\nfalse stalls: 2 (1 stalled incidents or step-ups with an input at 1, 1 lead-hand or user-caught with cause=false-stall)\n")
}

// What wait reads of an agent that shows no sign of life: its pane, ps's tree under it, its session's log
// and git's signer. If one of those reads is lost, or a stall is said where there is work, or not said, or
// says the wrong process, a case goes red. The last two are git's signer: blocked holds the stall, and one
// that hangs is killed with what it started, and holds nothing.
func TestMovedAgentsNoSign(t *testing.T) {
	t.Parallel()
	bin := movedAgentsBin(t)
	const (
		stall  = "wait --stall s 300"
		busy   = `echo '[{"sessionId":"sess-s","status":"busy"}]' > "$R/claude.json"` + "\n"
		info   = `echo '{"result":{"process_info":{"pane_id":"w:1","shell_pid":100}}}' > "$R/info-w:1"` + "\n"
		shell  = "/bin/zsh -c source /Users/u/.claude/shell-snapshots/snapshot-zsh-1.sh 2>/dev/null || true && eval "
		lint   = "  100 1 02:00:00 -zsh\n  200 100 02:00:00 claude\n  280 200 01:59:50 sh -c start-mcp.sh\n  281 280 01:59:49 node mcp2.js\n" + "  300 200 45:03 " + shell + "'make lint GH_TOKEN=SEKRIT'\n  310 300 45:02 make lint GH_TOKEN=SEKRIT\n  320 310 45:01 bash scripts/lint.sh\n  400 320 45:00 sleep 2700\n" + "  330 200 01:30:00 " + shell + "'node server.js'\n  331 330 01:29:59 node server.js\n"
		signer = `echo edit >> "$W/work.txt"; touch -t "$(date -r $(($(date +%s) - 2760)) +%Y%m%d%H%M.%S 2>/dev/null || date -d @$(($(date +%s) - 2760)) +%Y%m%d%H%M.%S)" "$W/work.txt"
mkdir -p "$P/.swarm/panes"; printf 'other\t%s\n' "$(date +%s)" > "$P/.swarm/panes/s"; g -C "$W" config user.name B; g -C "$W" config user.email b@example.test
GIT_COMMITTER_DATE="@$(($(date +%s) - 2760))" g -C "$W" commit -q --amend --no-edit; g -C "$W" config commit.gpgsign true
printf '%s\n' 'sec:u:255:22:1111111111111111:1700000000:::u:::cSC:::+::ed25519:::0:' 'fpr:::::::::0000000000000000000000001111111111111111:' 'grp:::::::::AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA:' \
  'uid:u::::1700000000::0::B <b@example.test>::::::::::0:' 'ssb:u:255:22:2222222222222222:1700000100::::::s:::+::ed25519::' \
  'fpr:::::::::0000000000000000000000002222222222222222:' 'grp:::::::::BBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBB:' > "$R/gpg.keys"
`
	)
	// AGO46 and AGO12 are 46 and 12 minutes before the case runs.
	const tool = `{"type":"assistant","timestamp":"AGO46","message":{"model":"m","content":[{"type":"tool_use","id":"t1","name":"Bash"}]}}` + "\n"
	const idle = `{"type":"system","subtype":"compact_boundary","timestamp":"AGO12"}` + "\n"
	const named = "; longest-running: pid 400, 45 min: sleep (under pid 310, 45 min: make > pid 320, 45 min: bash)"
	for _, c := range []struct {
		name, before, log, ps, args string
		code                        int
		says                        []string // in the output and events.tsv
	}{
		{"a hung command", busy + info, tool + idle, lint, stall, 3, []string{"\nstalled: working 46 min", named + "\n", named + " ~~", "!SEKRIT", "!2700"}},
		{"no command running", busy + info, tool + idle, "100 1 02:00:00 -zsh\n200 100 02:00:00 claude\n", stall, 3, []string{"\nstalled: working 46 min", "; longest-running: none named (no Bash tool call is running a command)\n"}},
		{"a test run in another pane", busy + info, tool, lint + "592 590 10:00 make test\n", stall, 3, []string{"\nstalled: working 46 min"}},
		{"a codex builder", info + `printf '2026-10-22\tcode\ts\tcodex\tgpt\thigh\t-\n' >> "$P/.swarm/agents.tsv"; echo 'echo "{\"error\":{\"code\":\"timeout\"}}" >&2; exit 1' > "$R/on-agent-wait"`,
			tool, lint, stall, 3, []string{"\nstalled: working", "; longest-running: none named (a codex builder)\n"}},
		{"a builder's still pane", busy + info, tool, lint, "wait s 300", 4, []string{"\nstuck: no output for 120m (w:1)\n"}},
		{"a builder's still pane, a test run in it", busy + info, tool, lint + "341 200 2-01:31:00 make test\n", "wait s 300", 1, []string{"\nbusy\n"}},
		{"a conductor's still pane", busy + `sed 's/w:1/w:8/' "$P/.swarm/state/s" > "$R/x"; echo "w:8 conduct-e1" > "$P/.swarm/state/e1"; echo "conduct-e1 w:8 working" >> "$R/agents"; echo working > "$R/pane-w:8"
printf '2026-10-22\tconduct\tconduct-e1\tclaude\topus\thigh\tsess-s\n' >> "$P/.swarm/agents.tsv"`, "", lint, "wait conduct-e1 300", 4, []string{"\nstuck: no output for 120m (w:8)\n"}},
		{"a stopped builder, goal on", `echo "goal = 3" > "$P/.claude/swarm/config"; echo "⏺ API Error: 500" > "$R/pane-w:1"`, "", "", "wait s 20000", 4, []string{"\nstuck: api error\n", "\tincident\ts\tw:me\tapi-error: API Error: 500"}},
		{"a tool result that quotes one, goal on", `echo "goal = 3" > "$P/.claude/swarm/config"; printf '⏺ Bash(curl)\n  ⎿  API Error: 500 upstream\n> \n' > "$R/pane-w:1"`, "", "", "wait s 20000", 0, []string{"\nidle\n", "!\tincident\t"}},
		{"a signer that needs a passphrase", busy + signer + `echo 'echo "S KEYINFO BBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBB D - - - P - - -"; echo OK' > "$R/gpg.agent"`, "", lint, "wait --stall s 1", 1,
			[]string{"\nbusy\n", "\tsign-blocked: s (unsigned work since "}},
		{"a signer that hangs", busy + signer + `echo 'sleep 60 & echo $! > "$MOVED_AGENTS_ROOT/hung"; wait' > "$R/gpg.agent"`, "", lint, "wait --stall s 1", 3, []string{"\nstalled: working 46 min", "!sign-blocked", " sign="}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			r := movedAgentsNew(t, bin, "", "sonnet")
			if c.ps != "" {
				r.write("ps", c.ps)
			}
			ago := func(min time.Duration) string { return time.Now().UTC().Add(-min * time.Minute).Format(time.RFC3339) }
			r.write("projects/p/sess-s.jsonl", strings.NewReplacer("AGO46", ago(46), "AGO12", ago(12)).Replace(c.log))
			r.sh(c.before)
			start := time.Now()
			code, out := r.run([]string{fmt.Sprintf("%s=%d", waitEnvStarted, r.old.Unix())}, strings.Fields(c.args)...)
			if took := time.Since(start); code != c.code || took > 30*time.Second {
				t.Errorf("exit %d after %s, want %d within 30 s", code, took, c.code)
			}
			r.says("\n"+out+r.read("proj/.swarm/events.tsv"), c.says...)
			if hung := strings.TrimSpace(r.read("hung")); hung != "" {
				if pid, err := strconv.Atoi(hung); err != nil || statusTestAlive(pid) {
					_ = syscall.Kill(pid, syscall.SIGKILL)
					t.Errorf("the signer's own child, pid %s, still ran", hung)
				}
			} else if strings.Contains(c.name, "hangs") {
				t.Error("the signer was not asked")
			}
		})
	}
}
