package main

// moved_codex_test.go runs the whole codex-review command, as a process of its own, when codex fails: its
// provider out of reach, its time up, or its usage or rate limit hit. codex, herdr and claude are stubs on
// PATH, so each test holds what the rules' own tests (internal/codexreview) cannot: that the entry wires
// codex's output, the clock, the events log, the project's settings and the fallback agent together.

import (
	"bytes"
	"context"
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

// The times of a run. movedCodexTime is codex's time where the case is not about it: far more than any run
// takes, so a codex that is not stopped early runs past movedCodexEarly. movedCodexKill ends a hung run.
const (
	movedCodexTime  = "120"
	movedCodexEarly = 60 * time.Second
	movedCodexKill  = 100 * time.Second
)

// What codex prints, the config line that sets a fallback, and what the runs share.
const (
	movedCodexUsage     = "ERROR: You’ve hit your usage limit. Upgrade to Pro (https://chatgpt.com/explore/pro) or try again at 7:53 AM."
	movedCodexRate      = "ERROR: rate limit exceeded: Your requests to m for m in r have exceeded token rate limit."
	movedCodexReconnect = "ERROR: Reconnecting... 1/5"
	movedCodexWaiting   = "ERROR: Reconnecting... waiting for network" // codex 0.164.0's with no connection at all
	movedCodexStream    = "ERROR: stream disconnected before completion: error sending request for url (https://x.openai.azure.com/openai/responses)"
	movedCodexReview    = "review: the change holds"
	movedCodexSonnet    = "fallback_reviewer = sonnet"
	movedCodexFinding   = "- [P1] STUB FINDING — x.sh:3"
	movedCodexPR        = "https://github.com/o/r/pull/12"
	movedCodexLong      = "abcdefghijklmnopqrstuvw" // two slugs that start so have one fallback name, cut at 32 characters
	// movedCodexCdRule is the cd sentence the guard holds an agent to.
	movedCodexCdRule = "Write `cd <dir> || exit 1 && <command>`, never `cd <dir>; <command>`."
	// movedCodexKeptText is the findings file of a review another run has going.
	movedCodexKeptText = "the running review's findings\n"
)

// movedCodexStub counts its calls in calls and runs codex.<call>, or codex.1 when there is none.
const movedCodexStub = `#!/bin/sh
H=$(dirname "$0")/..
n=$(($(cat "$H/calls" 2>/dev/null || echo 0) + 1)); echo "$n" > "$H/calls"
f="$H/codex.$n"; [ -f "$f" ] || f="$H/codex.1"
exec /bin/sh "$f" >&2
`

// movedCodexClaude is Claude Code: its version, and the sessions herdr's stub keeps.
const movedCodexClaude = `#!/bin/sh
case "$*" in
  --version) echo "2.1.296 (Claude Code)" ;;
  "agents --json") cat "$(dirname "$0")/../claude.json" ;;
  *) exit 1 ;;
esac
`

// movedCodexHerdr logs every call. Tab t:<n> holds pane w:<n>, and agents holds "<name> <pane> <session>"
// a line. An agent is busy until done/<name> exists. Its prompt writes the findings file the brief names
// and ends its turn. A file beside the logs changes that: silent (it stays busy and writes nothing), idle
// (its turn ends with no file), late (idle, and the file comes 3 s later), startfail, slowstart, panefail
// and promptfail (herdr's answer cannot be read, and the agent stays idle with its brief not taken up).
const movedCodexHerdr = `#!/bin/sh
H=$(dirname "$0")/..
echo "$*" >> "$H/herdr.log"
drop() { awk -v p="$1" '$2 != p' "$H/agents" > "$H/agents.tmp" && mv "$H/agents.tmp" "$H/agents"; }
sessions() {
  awk -v d="$H/done" 'BEGIN { printf "[" }
    { s = system("test -e " d "/" $1) == 0 ? "idle" : "busy"
      printf "%s{\"sessionId\":\"%s\",\"status\":\"%s\"}", (NR > 1 ? "," : ""), $3, s }
    END { print "]" }' "$H/agents" > "$H/claude.tmp" && mv "$H/claude.tmp" "$H/claude.json"
}
ended() { touch "$H/done/$(awk -v p="$1" '$2 == p { print $1 }' "$H/agents")"; sessions; }
case "$1 $2" in
  "--version ") echo "herdr 0.9.5" ;;
  "tab create")
    [ ! -e "$H/panefail" ] || exit 1
    n=$(($(cat "$H/n" 2>/dev/null || echo 0) + 1)); echo "$n" > "$H/n"
    echo "t:$n $(echo "$*" | sed 's/.*--label \([^ ]*\).*/\1/')" >> "$H/tabs"
    echo "{\"result\":{\"root_pane\":{\"pane_id\":\"w:$n\"}}}" ;;
  "tab list")
    awk 'BEGIN { printf "{\"result\":{\"tabs\":[" }
      { printf "%s{\"tab_id\":\"%s\",\"label\":\"%s\"}", (NR > 1 ? "," : ""), $1, $2 }
      END { print "]}}" }' "$H/tabs" ;;
  "tab close") drop "w:${3#t:}" ;;
  "pane close") drop "$3" ;;
  "agent start")
    [ ! -e "$H/startfail" ] || { echo '{"error":{"code":"start_failed"}}' >&2; exit 1; }
    [ ! -e "$H/slowstart" ] || exec sleep 60
    rm -f "$H/done/$3"
    echo "$3 $(echo "$*" | sed 's/.*--pane \([^ ]*\).*/\1/') $(echo "$*" | sed -n 's/.*--session-id \([^ ]*\).*/\1/p')" >> "$H/agents"
    sessions ;;
  "agent prompt")
    [ ! -e "$H/promptfail" ] || { echo 'connection refused' >&2; exit 1; }
    f=$(echo "$4" | grep -o '/[^ ]*/\.swarm/reviews/fallback/[a-z0-9-]*\.md' | head -1)
    if [ -e "$H/late" ]; then
      ended "$3"; (sleep 3; echo '- [P2] LATE FINDING — y.sh:1' > "$f") > /dev/null 2>&1 &
    elif [ -e "$H/idle" ]; then ended "$3"
    elif [ ! -e "$H/silent" ]; then
      printf '%s\n' '- [P1] STUB FINDING — x.sh:3' '  drops the error' > "$f"; ended "$3"
    fi
    echo '{"result":{"agent":{"agent_status":"working"}}}' ;;
  "agent get") [ ! -e "$H/promptfail" ] || echo '{"result":{"agent":{"agent_status":"idle"}}}' ;;
  "agent wait") echo '{"result":{"agent":{"agent_status":"idle"}}}' ;;
  "agent list")
    awk -v d="$H/done" 'BEGIN { printf "{\"result\":{\"agents\":[" }
      { s = system("test -e " d "/" $1) == 0 ? "idle" : "working"
        printf "%s{\"name\":\"%s\",\"agent_status\":\"%s\",\"pane_id\":\"%s\"}", (NR > 1 ? "," : ""), $1, s, $2 }
      END { print "]}}" }' "$H/agents" ;;
esac
`

// movedCodexFx is a project with the stories s1 and movedCodexLong's two, and the stubs' folder over it.
type movedCodexFx struct{ root, proj string }

// movedCodexStubs writes the stubs to a folder for t's projects to link to: macOS takes a second or two over
// the first run of each new program, and none over a link to one it has run.
func movedCodexStubs(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for name, body := range map[string]string{"codex": movedCodexStub, "claude": movedCodexClaude, "herdr": movedCodexHerdr} {
		writeExecutable(t, filepath.Join(dir, name), body)
	}
	return dir
}

// movedCodexProject makes one over stubs whose codex runs codex[n] as its call n+1 and codex[0] past the
// last, with config as its config.
func movedCodexProject(t *testing.T, stubs, config string, codex ...string) movedCodexFx {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	fx := movedCodexFx{root: root, proj: filepath.Join(root, "proj")}
	for _, dir := range []string{"bin", "done", "proj"} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if got := mainRunIn(t, fx.proj, mainEnv(root), "git", "-c", "init.defaultBranch=main", "init", "-q"); got != "exit 0\n" {
		t.Fatalf("git init: %s", got)
	}
	for _, name := range []string{"codex", "claude", "herdr"} {
		if err := os.Link(filepath.Join(stubs, name), filepath.Join(root, "bin", name)); err != nil {
			t.Fatal(err)
		}
	}
	for i, script := range codex {
		fx.write(t, "codex."+strconv.Itoa(i+1), script)
	}
	fx.write(t, "claude.json", "[]")
	fx.write(t, "agents", "")
	fx.write(t, "tabs", "")
	fx.write(t, "proj/.claude/swarm/config", config+"\n")
	for _, s := range []string{"s1", movedCodexLong + "-one", movedCodexLong + "-two"} {
		fx.write(t, "proj/docs/stories/"+s+".md",
			"---\nstatus: ready\nkind: code\ntouches: [x.sh]\n---\n\n# "+s+"\n\n**Done when:**\n- it holds\n")
	}
	return fx
}

// write writes body to name under the root, making its folder.
func (fx movedCodexFx) write(t *testing.T, name, body string) {
	t.Helper()
	path := filepath.Join(fx.root, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// read is name's text under the root, "" when it is not there.
func (fx movedCodexFx) read(name string) string {
	data, _ := os.ReadFile(filepath.Join(fx.root, name))
	return string(data)
}

// events is the project's incident, retry, reap and codex-review lines, in order.
func (fx movedCodexFx) events(t *testing.T) []string {
	t.Helper()
	return slices.DeleteFunc(mainLoggedLines(t, fx.proj), func(l string) bool {
		name, _, _ := strings.Cut(l, "|")
		return !slices.Contains([]string{"incident", "codex-retry", "reap", "codex-review"}, name)
	})
}

// asked is whether herdr had a call that starts with prefix.
func (fx movedCodexFx) asked(prefix string) bool {
	return strings.Contains("\n"+fx.read("herdr.log"), "\n"+prefix)
}

// live is the names of the agents herdr still has.
func (fx movedCodexFx) live() string {
	var names []string
	for l := range strings.Lines(fx.read("agents")) {
		names = append(names, strings.Fields(l)[0])
	}
	return strings.Join(names, " ")
}

// closed is whether a tab or a pane was closed.
func (fx movedCodexFx) closed() bool { return fx.asked("tab close ") || fx.asked("pane close ") }

// movedCodexRun is one run of the command: its process, then its exit, its stdout and stderr together, and
// how long it took.
type movedCodexRun struct {
	cmd   *exec.Cmd
	began time.Time
	buf   bytes.Buffer
	code  int
	out   string
	took  time.Duration
	ended chan struct{} // closed once the process has ended
}

// start starts the command with args in the project, in a herdr pane, for story s1, with movedCodexTime of
// codex's time, 1 s each for codex's grace, a retry's wait and a fallback's least time, and env over those.
// The run is killed with its process group after movedCodexKill, so a hang fails its case.
func (fx movedCodexFx) start(t *testing.T, env []string, args ...string) *movedCodexRun {
	t.Helper()
	home, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), movedCodexKill)
	t.Cleanup(cancel)
	r := &movedCodexRun{cmd: exec.CommandContext(ctx, os.Args[0], args...), began: time.Now(), ended: make(chan struct{})}
	r.cmd.Dir = fx.proj
	r.cmd.Env = append(mainEnv(fx.root, "PATH="+fx.root+"/bin:"+os.Getenv("PATH"), envHome+"="+home, envDispatched+"=1",
		"CLAUDE_CONFIG_DIR="+fx.root+"/claude-config", "CLAUDE_PROJECTS_DIR="+fx.root+"/projects", "SWARM_SLEEP_SCALE=0.05",
		"SWARM_STALL_POLL_MS=200", "SWARM_CONDUCTOR_POLL=1", "HERDR_ENV=1", "HERDR_WORKSPACE_ID=w", "SWARM_STORY=s1",
		"SWARM_CODEX_SECONDS="+movedCodexTime, "SWARM_CODEX_GRACE=1", "SWARM_CODEX_RETRY_SECONDS=1", "SWARM_FALLBACK_MIN_SECONDS=1"), env...)
	r.cmd.Stdout, r.cmd.Stderr = &r.buf, &r.buf
	r.cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	r.cmd.Cancel = func() error { return syscall.Kill(-r.cmd.Process.Pid, syscall.SIGKILL) }
	r.cmd.WaitDelay = 5 * time.Second
	if err := r.cmd.Start(); err != nil {
		t.Fatal(err)
	}
	go func() {
		_ = r.cmd.Wait() // its exit is read below
		r.code, r.out, r.took = r.cmd.ProcessState.ExitCode(), r.buf.String(), time.Since(r.began)
		close(r.ended)
	}()
	return r
}

// wait waits for the run to end, which fills in how it did.
func (r *movedCodexRun) wait() *movedCodexRun {
	<-r.ended
	return r
}

// movedCodexPrints is the shell lines that print lines.
func movedCodexPrints(lines ...string) string {
	var b strings.Builder
	for _, l := range lines {
		b.WriteString("echo \"" + l + "\"\n")
	}
	return b.String()
}

// movedCodexSays is a codex that prints lines and exits with code.
func movedCodexSays(code int, lines ...string) string {
	return movedCodexPrints(lines...) + "exit " + strconv.Itoa(code) + "\n"
}

// movedCodexHangs is a codex that prints lines and then hangs.
func movedCodexHangs(lines ...string) string { return movedCodexPrints(lines...) + "sleep 120\n" }

// movedCodexCase is one run of codex-review main and what it must do.
type movedCodexCase struct {
	name   string
	config string
	codex  []string                          // each call's script
	env    []string                          // over start's
	stub   string                            // a file that changes herdr's stub
	setup  func(*testing.T, movedCodexFx)    // what is in place before the run
	code   int                               // its exit
	has    []string                          // what it prints
	lacks  []string                          // what it does not print
	events []string                          // its incident, retry, reap and codex-review lines
	calls  int                               // how many times codex ran, 0 for once
	agent  bool                              // herdr was asked to start a fallback, which was closed after
	noTab  bool                              // no tab was opened
	live   string                            // the agents left
	under  time.Duration                     // the most it may take, 0 for no limit
	also   func(movedCodexFx) (wrong string) // what else is wrong, "" for nothing
}

// begin makes c's project over stubs and starts its run.
func (c movedCodexCase) begin(t *testing.T, stubs string) (movedCodexFx, *movedCodexRun) {
	t.Helper()
	fx := movedCodexProject(t, stubs, c.config, c.codex...)
	if c.stub != "" {
		fx.write(t, c.stub, "")
	}
	if c.setup != nil {
		c.setup(t, fx)
	}
	return fx, fx.start(t, c.env, "codex-review", "main")
}

// check fails for each way run r over fx is not what c wants.
func (c movedCodexCase) check(t *testing.T, fx movedCodexFx, r *movedCodexRun) {
	t.Helper()
	if r.code != c.code {
		t.Errorf("exit %d, want %d", r.code, c.code)
	}
	for _, s := range c.has {
		if !strings.Contains(r.out, s) {
			t.Errorf("it did not print %q", s)
		}
	}
	for _, s := range c.lacks {
		if strings.Contains(r.out, s) {
			t.Errorf("it printed %q", s)
		}
	}
	if got := fx.events(t); !slices.Equal(got, c.events) {
		t.Errorf("events:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(c.events, "\n"))
	}
	if got := strings.TrimSpace(fx.read("calls")); got != strconv.Itoa(max(c.calls, 1)) {
		t.Errorf("codex ran %q times, want %d", got, max(c.calls, 1))
	}
	if c.under > 0 && r.took > c.under {
		t.Errorf("it took %v, want at most %v", r.took, c.under)
	}
	c.checkAgent(t, fx)
	if t.Failed() {
		t.Logf("it printed:\n%s\nherdr was asked:\n%s", r.out, fx.read("herdr.log"))
	}
}

// checkAgent fails when the fallback's start, its close, the agents left or what c.also reads are wrong.
func (c movedCodexCase) checkAgent(t *testing.T, fx movedCodexFx) {
	t.Helper()
	if got := fx.asked("agent start "); got != c.agent {
		t.Errorf("a fallback started: %v, want %v", got, c.agent)
	}
	if fx.closed() != c.agent {
		t.Errorf("a tab or pane was closed: %v, want %v", fx.closed(), c.agent)
	}
	if c.noTab && fx.asked("tab create ") {
		t.Error("it opened a tab")
	}
	if got := fx.live(); got != c.live {
		t.Errorf("agents left: %q, want %q", got, c.live)
	}
	if c.also != nil {
		if wrong := c.also(fx); wrong != "" {
			t.Error(wrong)
		}
	}
}

// The events lines of story s1's runs.
const (
	movedCodexUnreachableLine = "incident|codex-s1|codex-unreachable ~~ slug=s1"
	movedCodexUsageLine       = "incident|codex-s1|codex-limit: usage limit ~~ slug=s1"
	movedCodexRateLine        = "incident|codex-s1|codex-limit: rate limit ~~ slug=s1"
	movedCodexRetryLine       = "codex-retry|codex-s1|rate limit: retrying in 1 s ~~ slug=s1"
	movedCodexReapLine        = "reap|codex-s1|timed out after 10 min ~~ slug=s1"
	movedCodexFallbackLine    = "codex-review|main|ok ~~ slug=s1 codex=fallback findings=1"
	movedCodexReviewedLine    = "codex-review|main|ok ~~ slug=s1 codex=reviewed findings=0"
	movedCodexSkippedLine     = "codex-review|main|failed (exit 1) ~~ slug=s1 codex=skipped"
	movedCodexNoReachLine     = "codex-review|main|codex skipped: unreachable ~~ slug=s1 codex=skipped"
	movedCodexTimedOutLine    = "codex-review|main|codex skipped: timed out after 10 min ~~ slug=s1 codex=skipped"
)

// movedCodexStarted is what is wrong with the fallback's start, "" for fallback-s1 on sonnet.
func movedCodexStarted(fx movedCodexFx) string {
	for l := range strings.Lines(fx.read("herdr.log")) {
		if strings.HasPrefix(l, "agent start fallback-s1 ") && strings.Contains(l, " --model sonnet ") {
			return ""
		}
	}
	return "no fallback-s1 started on sonnet"
}

// movedCodexBriefSays is a check that fallback-s1 started and its brief holds each of wants.
func movedCodexBriefSays(wants ...string) func(movedCodexFx) string {
	return func(fx movedCodexFx) string {
		text := fx.read("proj/.swarm/briefs/fallback/s1.md")
		for _, w := range wants {
			if !strings.Contains(text, w) {
				return "the fallback's brief does not say " + strconv.Quote(w)
			}
		}
		return movedCodexStarted(fx)
	}
}

// movedCodexUnreached is a codex, out of reach, that hangs and must be stopped long before its time: with
// a fallback, which reviews in its place, or with none.
func movedCodexUnreached(name, codex, config string) movedCodexCase {
	c := movedCodexCase{name: name, config: config, codex: []string{codex}, under: movedCodexEarly, code: 1,
		has: []string{"codex skipped: unreachable"}, events: []string{movedCodexUnreachableLine, movedCodexNoReachLine}}
	if config == movedCodexSonnet {
		c.code, c.agent, c.has = 0, true, []string{"reviewed by fallback sonnet: codex unreachable", movedCodexFinding}
		c.events[1] = movedCodexFallbackLine
		c.also = movedCodexBriefSays("codex could not reach its model provider, so you review in its place")
	}
	return c
}

// movedCodexSkips is c with a fallback set and a usage limit, where the fallback gives no review, for why.
func movedCodexSkips(name, why string, c movedCodexCase) movedCodexCase {
	c.name, c.config, c.code = name, movedCodexSonnet, 1
	c.has = []string{"codex skipped: usage limit (" + why}
	c.events = []string{movedCodexUsageLine, movedCodexSkippedLine}
	if c.codex == nil {
		c.codex = []string{movedCodexSays(1, movedCodexUsage)}
	}
	return c
}

// movedCodexSlow is the runs that wait on a clock: codex-review stops a codex that looks unreachable only
// after 15 s of it, and the rest wait for codex's time, or a part of it, to pass.
func movedCodexSlow() []movedCodexCase {
	three := []string{movedCodexReconnect, movedCodexReconnect, movedCodexReconnect}
	return []movedCodexCase{
		movedCodexUnreached("three reconnect lines then a hang, a fallback", movedCodexHangs(three...), movedCodexSonnet),
		movedCodexUnreached("three reconnect lines then a hang", movedCodexHangs(three...), ""),
		movedCodexUnreached("three waiting for network lines then a hang", movedCodexHangs(movedCodexWaiting, movedCodexWaiting, movedCodexWaiting), ""),
		movedCodexUnreached("a stream line then a hang, a fallback", movedCodexHangs(movedCodexStream), movedCodexSonnet),
		movedCodexUnreached("a stream line then a hang", movedCodexHangs(movedCodexStream), ""),
		// One reconnect line, and three with output after them, are no unreachable codex, however long they last.
		{name: "one reconnect line for 17 s then a review", config: movedCodexSonnet,
			codex: []string{movedCodexPrints(movedCodexReconnect) + "sleep 17\n" + movedCodexSays(0, movedCodexReview)},
			has:   []string{movedCodexReview}, lacks: []string{"codex skipped"}, events: []string{movedCodexReviewedLine}},
		{name: "output after three reconnect lines for 17 s then a review", config: movedCodexSonnet,
			codex: []string{movedCodexPrints(append(three, "review: reading x.sh")...) + "sleep 17\n" + movedCodexSays(0, movedCodexReview)},
			has:   []string{movedCodexReview}, lacks: []string{"codex skipped"}, events: []string{movedCodexReviewedLine}},
		// As on Azure Foundry: a rate limit whose reconnect lines come first is a rate limit, with its retry.
		{name: "reconnect lines 4 s before a rate limit", code: 1, calls: 2,
			codex:  []string{movedCodexPrints(three...) + "sleep 4\n" + movedCodexSays(1, movedCodexReconnect, movedCodexReconnect, movedCodexRate)},
			events: []string{movedCodexRateLine, movedCodexRetryLine, movedCodexSkippedLine}},
		// codex's own time is spent, so what is left of it would be 0: the fallback gets a whole one of its own.
		{name: "a timeout, a fallback", config: movedCodexSonnet, codex: []string{movedCodexHangs()}, env: []string{"SWARM_CODEX_SECONDS=20"},
			has: []string{"codex timeout: fallback sonnet reviews in its place, within 20 s", "reviewed by fallback sonnet: codex timeout",
				movedCodexFinding},
			agent: true, events: []string{movedCodexReapLine, movedCodexFallbackLine}, also: movedCodexStarted},
		{name: "a timeout", codex: []string{movedCodexHangs()}, env: []string{"SWARM_CODEX_SECONDS=10"}, code: 1, under: movedCodexEarly,
			has: []string{"codex skipped: timed out after 10 min"}, events: []string{movedCodexReapLine, movedCodexTimedOutLine}},
		// The retry shares the first call's 20 s: with a fresh 20 s it would live to 30 s.
		{name: "a rate limit at 6 s then a retry that hangs", env: []string{"SWARM_CODEX_SECONDS=20", "SWARM_CODEX_RETRY_SECONDS=4"},
			codex: []string{"touch ../first\nsleep 6\n" + movedCodexSays(1, movedCodexRate),
				"echo $$ > ../pid.codex\nsleep 600 &\necho $! > ../pid.child\nwhile :; do touch ../last; sleep 0.2; done\n"},
			code: 1, calls: 2, has: []string{"codex skipped: timed out"}, also: movedCodexRetryStopped,
			events: []string{movedCodexRateLine, "codex-retry|codex-s1|rate limit: retrying in 4 s ~~ slug=s1", movedCodexReapLine,
				movedCodexTimedOutLine}},
		movedCodexSkips("a fallback that stays silent", "fallback-s1 wrote no findings in time",
			movedCodexCase{stub: "silent", env: []string{"SWARM_CODEX_SECONDS=20"}, agent: true, under: movedCodexEarly}),
		movedCodexSkips("a fallback that ends its turn with no findings", "fallback-s1 wrote no findings in time",
			movedCodexCase{stub: "idle", env: []string{"SWARM_CODEX_SECONDS=20"}, agent: true, under: movedCodexEarly}),
		{name: "a fallback whose findings come after its turn", config: movedCodexSonnet, codex: []string{movedCodexSays(1, movedCodexUsage)},
			stub: "late", has: []string{"- [P2] LATE FINDING — y.sh:1"}, agent: true, events: []string{movedCodexUsageLine, movedCodexFallbackLine}},
		movedCodexSkips("a fallback start past codex's time", "fallback did not start: its start ran out of codex's time)",
			movedCodexCase{stub: "slowstart", env: []string{"SWARM_CODEX_SECONDS=20"}, agent: true, under: 40 * time.Second}),
	}
}

// movedCodexRetryStopped is what is wrong with the hung retry: it lived past the first call's 20 s, by
// more than 5 s for a busy machine, or it or its child is still running.
func movedCodexRetryStopped(fx movedCodexFx) string {
	first, err := os.Stat(filepath.Join(fx.root, "first"))
	if err != nil {
		return err.Error()
	}
	last, err := os.Stat(filepath.Join(fx.root, "last"))
	if err != nil {
		return err.Error()
	}
	if lived := last.ModTime().Sub(first.ModTime()); lived > 25*time.Second {
		return "the retry lived until " + lived.String() + " after codex first started, past its 20 s"
	}
	for _, name := range []string{"pid.codex", "pid.child"} {
		pid, err := strconv.Atoi(strings.TrimSpace(fx.read(name)))
		if err != nil {
			return err.Error()
		}
		if syscall.Kill(pid, 0) == nil {
			_ = syscall.Kill(pid, syscall.SIGKILL)
			return name + " was left running"
		}
	}
	return ""
}

// TestMovedCodexSlow runs movedCodexSlow's cases, all started at once since each only waits. The
// starts share the machine, so no case has under 10 s of codex's time. A codex out
// of reach is stopped long before its time with its incident, one that still works is left alone, a
// timeout and a retry keep to codex's time, and a fallback gets the time it should and no more. If the
// entry stopped reading codex's output as it runs, its settings, or its seconds, a case goes red.
func TestMovedCodexSlow(t *testing.T) {
	t.Parallel()
	cases, stubs := movedCodexSlow(), movedCodexStubs(t)
	fxs, runs := make([]movedCodexFx, len(cases)), make([]*movedCodexRun, len(cases))
	for i, c := range cases {
		fxs[i], runs[i] = c.begin(t, stubs)
	}
	for i, c := range cases {
		t.Run(c.name, func(t *testing.T) { c.check(t, fxs[i], runs[i].wait()) })
	}
}

// movedCodexQuick is the runs that end at once.
func movedCodexQuick() []movedCodexCase {
	usage, rate := []string{movedCodexSays(1, movedCodexUsage)}, []string{movedCodexSays(1, movedCodexRate)}
	return []movedCodexCase{
		// The real codex exits on a broken stream, so the poll never sees it and its output is read after.
		movedCodexUnreached("a stream line then exit 1, a fallback", movedCodexSays(1, movedCodexStream), movedCodexSonnet),
		movedCodexUnreached("a stream line then exit 1", movedCodexSays(1, movedCodexStream), ""),
		movedCodexUnreached("three reconnect lines then exit 1", movedCodexSays(1, movedCodexReconnect, movedCodexReconnect, movedCodexReconnect), ""),

		{name: "a rate limit then a review", codex: append(rate, movedCodexSays(0, movedCodexReview)), calls: 2,
			has:    []string{"codex rate limit: retrying in 1 s", movedCodexReview},
			events: []string{movedCodexRateLine, movedCodexRetryLine, movedCodexReviewedLine}},
		{name: "a rate limit on both calls, a fallback outside herdr", config: movedCodexSonnet, codex: rate, calls: 2, code: 1,
			env: []string{"HERDR_ENV="}, has: []string{"codex skipped: rate limit (fallback did not start: not in a herdr pane"},
			events: []string{movedCodexRateLine, movedCodexRetryLine, movedCodexSkippedLine}},
		{name: "a rate limit on both calls", codex: rate, calls: 2, code: 1,
			events: []string{movedCodexRateLine, movedCodexRetryLine, movedCodexSkippedLine}},
		{name: "a rate limit with less time than a retry's wait", codex: rate, code: 1, under: 35 * time.Second,
			env: []string{"SWARM_CODEX_SECONDS=15", "SWARM_CODEX_RETRY_SECONDS=40"}, events: []string{movedCodexRateLine, movedCodexSkippedLine}},

		{name: "a usage limit", codex: usage, code: 1, lacks: []string{"retrying", "codex skipped"},
			events: []string{movedCodexUsageLine, movedCodexSkippedLine}},
		{name: "another failure that quotes a limit", config: movedCodexSonnet, code: 1, lacks: []string{"codex skipped"},
			codex:  []string{movedCodexSays(1, "reviewing a diff about the usage limit", "+ERROR: You've hit your usage limit.", "ERROR: stream disconnected")},
			events: []string{"codex-review|main|failed (exit 1) ~~ slug=s1 codex=failed"}},
		{name: "the PR's earlier declines", config: movedCodexSonnet, codex: usage, env: []string{"SWARM_PR=" + movedCodexPR}, agent: true,
			setup: movedCodexDeclines, events: []string{movedCodexUsageLine, movedCodexFallbackLine}, also: movedCodexDeclinesListed},
		{name: "another story's fallback is left alone", config: movedCodexSonnet, codex: usage, agent: true, live: "fallback-other",
			setup: movedCodexOther, events: []string{movedCodexUsageLine, movedCodexFallbackLine}, also: movedCodexOtherKept},

		movedCodexSkips("a start that fails", "fallback did not start: fallback-s1: herdr could not start the agent", movedCodexCase{stub: "startfail", agent: true}),
		movedCodexSkips("a brief not taken up", "fallback did not start: fallback-s1: the brief was not taken up", movedCodexCase{stub: "promptfail", agent: true}),
		movedCodexSkips("a pane that does not open", "fallback did not start: herdr could not open a pane in tab fallback-s1)", movedCodexCase{stub: "panefail"}),
		movedCodexSkips("a brief it cannot write", "fallback did not start: could not write its brief ", movedCodexCase{noTab: true,
			setup: func(t *testing.T, fx movedCodexFx) { fx.write(t, "proj/.swarm/briefs/fallback", "") }}),
		movedCodexSkips("outside herdr", "fallback did not start: not in a herdr pane", movedCodexCase{env: []string{"HERDR_ENV="}, noTab: true}),
		// An empty least time is the shipped 2 minutes, more than the 60 s here.
		movedCodexSkips("under the least time", "no time left for a fallback)", movedCodexCase{noTab: true,
			env: []string{"SWARM_CODEX_SECONDS=60", "SWARM_FALLBACK_MIN_SECONDS="}}),
		movedCodexSkips("codex's own time counts", "no time left for a fallback)", movedCodexCase{noTab: true,
			codex: []string{"sleep 2\n" + usage[0]}, env: []string{"SWARM_CODEX_SECONDS=15", "SWARM_FALLBACK_MIN_SECONDS=14"}}),
		movedCodexSkips("a fallback of its own still working", "fallback did not start: fallback-s1: an agent with this name is still working",
			movedCodexCase{noTab: true, live: "fallback-s1", setup: movedCodexBusy,
				also: func(fx movedCodexFx) string { return movedCodexKept(fx, "s1") }}),
	}
}

// TestMovedCodexQuick runs movedCodexQuick's cases: codex's exit read for its limit, the one retry, and
// each way a fallback does not start, with what it says, logs, opens and leaves.
func TestMovedCodexQuick(t *testing.T) {
	t.Parallel()
	stubs := movedCodexStubs(t)
	for _, c := range movedCodexQuick() {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			fx, r := c.begin(t, stubs)
			c.check(t, fx, r.wait())
		})
	}
}

// movedCodexDeclines logs two declines of movedCodexPR, one by its short name, and one of another PR.
func movedCodexDeclines(t *testing.T, fx movedCodexFx) {
	t.Helper()
	var b strings.Builder
	for _, row := range [][]string{
		{"2026-10-01", "retry-untested", movedCodexPR, "the retry is untested", "declined", "codex", "nit", "1", "covered by the retry test"},
		{"2026-10-02", "retry-untested", "o/r#12", "the retry is still untested", "declined", "fallback", "wrong", "2", "the retry test runs it twice"},
		{"2026-10-02", "retry-untested", movedCodexPR + "3", "another PR's decline", "declined", "codex", "nit", "1", "not this PR"},
	} {
		b.WriteString(strings.Join(row, "\t") + "\n")
	}
	fx.write(t, "proj/.swarm/findings.tsv", b.String())
}

// movedCodexDeclinesListed is what is wrong with the declines in the fallback's brief.
func movedCodexDeclinesListed(fx movedCodexFx) string {
	if strings.Contains(fx.read("proj/.swarm/briefs/fallback/s1.md"), "another PR's decline") {
		return "the fallback's brief lists another PR's decline"
	}
	return movedCodexBriefSays("Each reason is the builder's claim, not a fact",
		"- round 1, declined as nit: the retry is untested (because: covered by the retry test)",
		"- round 2, declined as wrong: the retry is still untested (because: the retry test runs it twice)")(fx)
}

// movedCodexBusy puts a fallback-s1 another run started in place, still working, with its findings file.
func movedCodexBusy(t *testing.T, fx movedCodexFx) {
	t.Helper()
	fx.write(t, "agents", "fallback-s1 w:98 sess-busy\n")
	fx.write(t, "claude.json", `[{"sessionId":"sess-busy","status":"busy"}]`)
	fx.write(t, "proj/.swarm/state/fallback", "w:98 fallback-s1\n")
	fx.write(t, "proj/.swarm/agents.tsv", "2026-10-18T00:00:00Z\treview-fallback\tfallback-s1\tclaude\tsonnet\thigh\tsess-busy\n")
	fx.write(t, "proj/.swarm/reviews/fallback/s1.md", movedCodexKeptText)
}

// movedCodexKept is what is wrong with the findings file of story's running review.
func movedCodexKept(fx movedCodexFx, story string) string {
	if got := fx.read("proj/.swarm/reviews/fallback/" + story + ".md"); got != movedCodexKeptText {
		return "the running review's findings file now holds " + strconv.Quote(got)
	}
	return ""
}

// movedCodexOther puts another story's fallback in place, in a tab of its own.
func movedCodexOther(t *testing.T, fx movedCodexFx) {
	t.Helper()
	fx.write(t, "agents", "fallback-other w:77 sess-other\n")
	fx.write(t, "tabs", "t:77 fallback-other\n")
	fx.write(t, "proj/.swarm/state/fallback-other", "w:77 fallback-other\n")
}

// movedCodexOtherKept is what is wrong with that fallback's tab and record.
func movedCodexOtherKept(fx movedCodexFx) string {
	switch {
	case !fx.asked("tab close t:1\n"):
		return "the fallback's own tab was not closed"
	case fx.asked("tab close t:77"):
		return "it closed the other fallback's tab"
	case fx.read("proj/.swarm/state/fallback-other") == "":
		return "it removed the other fallback's record"
	}
	return ""
}

// TestMovedCodexSaysOnlyCodex: with no fallback set, a usage limit prints codex's own output and nothing
// else.
func TestMovedCodexSaysOnlyCodex(t *testing.T) {
	t.Parallel()
	fx := movedCodexProject(t, movedCodexStubs(t), "", movedCodexSays(1, movedCodexUsage))
	if r := fx.start(t, nil, "codex-review", "main").wait(); r.code != 1 || r.out != movedCodexUsage+"\n" {
		t.Errorf("exit %d and %q; want 1 and codex's line alone", r.code, r.out)
	}
}

// TestMovedCodexFallbackReviews runs a usage limit twice for one story. Each starts the fallback in a tab
// of its own with no tool that edits, commits or pushes, records it, prints its findings and closes it.
// If the entry's start lost its role, its flags or its brief, or a finished fallback held its name, this
// goes red.
func TestMovedCodexFallbackReviews(t *testing.T) {
	t.Parallel()
	fx := movedCodexProject(t, movedCodexStubs(t), movedCodexSonnet, movedCodexSays(1, movedCodexUsage))
	c := movedCodexCase{agent: true, has: []string{"reviewed by fallback sonnet: codex usage limit", movedCodexFinding},
		also: movedCodexBriefSays("Its Done when:", movedCodexCdRule)}
	for run := 1; run <= 2; run++ {
		fx.write(t, "herdr.log", "")
		c.calls = run
		c.events = append(c.events, movedCodexUsageLine, movedCodexFallbackLine)
		c.check(t, fx, fx.start(t, nil, "codex-review", "main").wait())
	}
	log := fx.read("herdr.log")
	for _, want := range []string{" --label fallback-s1 ",
		" --disallowedTools Bash(gh pr merge:*) Edit Write NotebookEdit Bash(git commit:*) Bash(git push:*) --settings"} {
		if !strings.Contains(log, want) {
			t.Errorf("herdr was not asked for %q:\n%s", want, log)
		}
	}
	if row := strings.Split(fx.read("proj/.swarm/agents.tsv"), "\t"); len(row) < 3 || row[1] != "review-fallback" || row[2] != "fallback-s1" {
		t.Errorf("agents.tsv starts %q; want fallback-s1 with role review-fallback", row)
	}
}

// TestMovedCodexCutNames: two stories whose fallback names are cut to one. The second is refused while the
// first's fallback holds the name, and once it is free writes a findings file of its own.
func TestMovedCodexCutNames(t *testing.T) {
	t.Parallel()
	one, two := movedCodexLong+"-one", movedCodexLong+"-two"
	fx := movedCodexProject(t, movedCodexStubs(t), movedCodexSonnet, movedCodexSays(1, movedCodexUsage))
	fx.write(t, "agents", "fallback-"+movedCodexLong+" w:99 sess-one\n")
	fx.write(t, "proj/.swarm/state/fallback", "w:99 fallback-"+one+"\n")
	fx.write(t, "proj/.swarm/reviews/fallback/"+one+".md", movedCodexKeptText)
	env := []string{"SWARM_STORY=" + two}
	r := fx.start(t, env, "codex-review", "main").wait()
	held := "fallback did not start: fallback-" + movedCodexLong + " is held by fallback-" + one
	if r.code != 1 || !strings.Contains(r.out, held) || fx.asked("agent start ") {
		t.Errorf("while the name is held: exit %d, %q, herdr asked:\n%s\nwant 1, %q and no start", r.code, r.out, fx.read("herdr.log"), held)
	}
	fx.write(t, "agents", "")
	if err := os.Remove(filepath.Join(fx.proj, ".swarm/state/fallback")); err != nil {
		t.Fatal(err)
	}
	r = fx.start(t, env, "codex-review", "main").wait()
	if got := fx.read("proj/.swarm/reviews/fallback/" + two + ".md"); r.code != 0 || !strings.Contains(got, movedCodexFinding) {
		t.Errorf("once it is free: exit %d, findings %q, printed %q", r.code, got, r.out)
	}
	if wrong := movedCodexKept(fx, one); wrong != "" {
		t.Error(wrong)
	}
}

// TestMovedCodexInterrupted: a TERM while the fallback reviews closes it at once, exits 143 and logs the
// run as interrupted. If the entry's stop did not reach the fallback, it would stay open for its 120 s.
func TestMovedCodexInterrupted(t *testing.T) {
	t.Parallel()
	fx := movedCodexProject(t, movedCodexStubs(t), movedCodexSonnet, movedCodexSays(1, movedCodexUsage))
	fx.write(t, "silent", "")
	r := fx.start(t, nil, "codex-review", "main")
	for !fx.asked("agent prompt ") && time.Since(r.began) < movedCodexEarly {
		time.Sleep(50 * time.Millisecond)
	}
	// The prompt is logged before its call returns: give the start time to end and the wait to begin.
	time.Sleep(time.Second)
	sent := time.Now()
	if err := r.cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	r.wait()
	if took := time.Since(sent); r.code != 143 || took > 20*time.Second || !fx.closed() || fx.live() != "" {
		t.Errorf("exit %d after %v, closed %v, agents left %q; want 143 at once, closed, none\n%s", r.code, took, fx.closed(), fx.live(), r.out)
	}
	want := []string{movedCodexUsageLine, "codex-review|main|interrupted"}
	if got := fx.events(t); !slices.Equal(got, want) {
		t.Errorf("events %q, want %q", got, want)
	}
}

// TestMovedCodexLogFinding: a fallback's finding is logged with --reviewer fallback.
func TestMovedCodexLogFinding(t *testing.T) {
	t.Parallel()
	fx := movedCodexProject(t, movedCodexStubs(t), "")
	r := fx.start(t, nil, "log-finding", "--reviewer", "fallback", "drops-error", movedCodexPR, "x.sh drops the error").wait()
	if row := strings.Split(fx.read("proj/.swarm/findings.tsv"), "\t"); r.code != 0 || len(row) < 6 || strings.TrimSpace(row[5]) != "fallback" {
		t.Errorf("exit %d, row %q, printed %q; want 0 and the reviewer fallback", r.code, row, r.out)
	}
}

// TestMovedCodexBriefs: the builder's brief names each line codex-review may end on, waits for its exit and
// shows the cd form the fallback's brief shows; the review agent's takes the builder's line from the PR
// body, and names no codex run of its own.
func TestMovedCodexBriefs(t *testing.T) {
	t.Parallel()
	fx := movedCodexProject(t, movedCodexStubs(t), "")
	builder := strings.Join(strings.Fields(fx.start(t, nil, "_brief", "s1").wait().out), " ")
	for _, want := range []string{`"codex skipped: unreachable" when codex could not reach its provider`,
		`(or "codex rate limit", "codex unreachable" or "codex timeout")`,
		`the PR says "reviewed by fallback <model>: codex usage limit"`,
		"Wait for codex-review to exit, and act on what it prints last", movedCodexCdRule} {
		if !strings.Contains(builder, want) {
			t.Errorf("the builder's brief does not say %q", want)
		}
	}
	review := strings.Join(strings.Fields(fx.start(t, nil, "_review-brief", "s1", movedCodexPR, "main",
		fx.proj+"/.swarm/reviews/s1.md", "0123456789abcdef0123456789abcdef01234567").wait().out), " ")
	if want := "a `codex skipped: <why>` line or a `reviewed by fallback <model>: <why>` line"; !strings.Contains(review, want) {
		t.Errorf("the review brief does not say %q", want)
	}
	if not := "(or `codex rate limit`, `codex unreachable` or `codex timeout`)"; strings.Contains(review, not) {
		t.Errorf("the review brief says %q", not)
	}
}
