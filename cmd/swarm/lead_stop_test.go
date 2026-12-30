package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/leadfile"
	"github.com/redscaresu/swarm-dev/internal/leadstop"
)

// leadStopStub is a bin/swarm.sh that logs each call's arguments to calls, one line each, and
// answers the three forms the entry runs: config lead_stop prints the lead_stop file (on when there
// is none), config board_dir prints the project's board, and _step prints the step file. When the
// step_sleep file exists, _step first writes its own pid to step_pid, starts a child that sleeps for
// step_sleep's seconds and writes its pid to step_child, then sleeps as long itself. When the
// step_late file exists instead, _step starts a child that sleeps for step_late's seconds and then
// prints the step file, writes its pid to step_child and exits 0 at once, printing nothing itself.
// Any other call exits 9.
const leadStopStub = `#!/usr/bin/env bash
d="$(dirname "$0")"
printf '%s\n' "$*" >> "$d/calls"
case "$1 ${2-}" in
  "config lead_stop") cat "$d/lead_stop" 2>/dev/null || echo on ;;
  "config board_dir") printf '%s\n' "${SWARM_PROJECT}/board" ;;
  "_step ") if [ -f "$d/step_sleep" ]; then
      echo "$$" > "$d/step_pid"
      sleep "$(cat "$d/step_sleep")" &
      echo "$!" > "$d/step_child"
      sleep "$(cat "$d/step_sleep")"
    elif [ -f "$d/step_late" ]; then
      ( sleep "$(cat "$d/step_late")"; cat "$d/step" ) &
      echo "$!" > "$d/step_child"
      exit 0
    fi
    cat "$d/step" ;;
  *) exit 9 ;;
esac
`

// leadStopVersion is the fixture plugin's version, which each verdict line ends with.
const leadStopVersion = "9.9.9"

// leadStopOld is the time every board file and folder gets, so nothing on the board is newer than a
// file the test writes now.
var leadStopOld = time.Unix(1577836800, 0) // 2020-01-01

// leadStopFx is one fixture: a plugin root with the stub swarm.sh, a project with a board, and the git
// and herdr stubs, which log their calls to lookups. The session folder is the project, as
// CLAUDE_PROJECT_DIR (projectDir) names it, and the hook's pwd is the plugin root, in no project.
type leadStopFx struct {
	root, project string
	home          string   // HOME, with no plugin copy under it
	projectDir    string   // CLAUDE_PROJECT_DIR, "" for unset
	pwd           string   // the entry's <pwd> argument
	herdrBin      string   // HERDR_BIN_PATH, "" for unset
	herdrRan      []string // the program each herdr agent list ran
	lookups       []string
	branch        bool   // git show-ref finds the plan branch
	past          string // git rev-list's stdout
	agents        string // herdr agent list's stdout
	agentsErr     error
	herdrEnv      string
	claudePid     string // CLAUDE_PID in the hook's environment, "" for unset
	ps            string // ps's stdout for Processes
	psErr         error
}

// leadStopGit is the git stub: show-ref finds the branch when fx.branch, symbolic-ref names
// origin/main and rev-list prints fx.past. rev-parse, the lead lookup's worktree read, fails as outside
// a git checkout, so the session is in no worktree; it is the one call lookups does not log.
type leadStopGit struct{ fx *leadStopFx }

func (g leadStopGit) Run(call iface.GitCall) (iface.GitResult, error) {
	if call.Args[0] == "rev-parse" {
		return iface.GitResult{Code: 128}, nil
	}
	g.fx.lookups = append(g.fx.lookups, "git "+call.Args[0])
	switch call.Args[0] {
	case "show-ref":
		if g.fx.branch {
			return iface.GitResult{}, nil
		}
		return iface.GitResult{Code: 1}, nil
	case "symbolic-ref":
		return iface.GitResult{Stdout: "origin/main\n"}, nil
	case "rev-list":
		return iface.GitResult{Stdout: g.fx.past}, nil
	}
	return iface.GitResult{Code: 128}, nil
}

func (leadStopGit) RunSigner(iface.SignerCall) (iface.SignerResult, error) {
	panic("lead-stop runs no signer")
}
func (leadStopGit) LookPath(string) (string, error) { panic("lead-stop looks up no program") }
func (leadStopGit) Probe(iface.Probe, time.Duration) (bool, error) {
	panic("lead-stop runs no probe")
}

// leadStopHerdr is the herdr stub: agent list gives fx.agents or fx.agentsErr.
// leadStopHerdr embeds a nil iface.AgentRunner, so a start method lead-stop never calls panics.
type leadStopHerdr struct {
	fx *leadStopFx
	iface.AgentRunner
}

func (h leadStopHerdr) AgentsFrom(program string, _ time.Duration) ([]byte, error) {
	h.fx.lookups = append(h.fx.lookups, "herdr")
	h.fx.herdrRan = append(h.fx.herdrRan, program)
	return []byte(h.fx.agents), h.fx.agentsErr
}
func (leadStopHerdr) Agents(time.Duration) ([]byte, error) {
	panic("lead-stop runs the herdr HERDR_BIN_PATH names, never the one on PATH")
}
func (leadStopHerdr) Panes(time.Duration) ([]byte, error) { panic("lead-stop lists no panes") }
func (leadStopHerdr) Workspaces(time.Duration) ([]byte, error) {
	panic("lead-stop lists no workspaces")
}
func (leadStopHerdr) Tabs(time.Duration) ([]byte, error)    { panic("lead-stop lists no tabs") }
func (leadStopHerdr) Version(time.Duration) (string, error) { panic("lead-stop asks no version") }
func (h leadStopHerdr) Processes(columns string, _ time.Duration) (string, error) {
	h.fx.lookups = append(h.fx.lookups, "ps "+columns)
	return h.fx.ps, h.fx.psErr
}
func (leadStopHerdr) ProcessesWide(string, time.Duration) (string, error) {
	panic("lead-stop lists no processes")
}
func (leadStopHerdr) FileHeld(string, time.Duration) (bool, error) { panic("lead-stop checks no file") }
func (leadStopHerdr) ReadPane(string, time.Duration) (string, bool, error) {
	panic("lead-stop reads no pane")
}
func (leadStopHerdr) Events(string, time.Time) (iface.EventStream, error) {
	panic("lead-stop reads no events")
}
func (leadStopHerdr) Sleep(context.Context, string) error {
	panic("lead-stop sleeps through no runner")
}
func (leadStopHerdr) ClaudeAgents(context.Context) ([]byte, error) {
	panic("lead-stop lists no Claude agents")
}

// leadStopWrite writes data to path, making its folder.
func leadStopWrite(t *testing.T, path, data string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
}

// leadStopAge sets path's times to t.
func leadStopAge(t *testing.T, path string, when time.Time) {
	t.Helper()
	if err := os.Chtimes(path, when, when); err != nil {
		t.Fatal(err)
	}
}

// newLeadStopFx makes a fixture whose _step prints step, inside herdr with an empty agent list.
func newLeadStopFx(t *testing.T, step string) *leadStopFx {
	t.Helper()
	t.Setenv("SWARM_FORBID_PROJECT", "")
	t.Setenv("HERDR_PANE_ID", "")
	t.Setenv("SWARM_SLEEP_SCALE", "")
	// A lookup that fell back to the process's own folder would find this checkout's project.
	t.Chdir(t.TempDir())
	project, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	fx := &leadStopFx{root: t.TempDir(), project: project, agents: `{"result": {"agents": []}}`, herdrEnv: "1"}
	fx.home, fx.projectDir, fx.pwd = t.TempDir(), project, fx.root
	closeTestWrite(t, fx.root+"/bin/swarm.sh", leadStopStub)
	leadStopWrite(t, fx.root+"/.claude-plugin/plugin.json", `{"version": "`+leadStopVersion+`"}`)
	leadStopWrite(t, fx.root+"/bin/step", step+"\n")
	leadStopWrite(t, fx.project+"/.claude/swarm/config", "")
	leadStopWrite(t, fx.project+"/board/epics/epic-a.md", "# epic a\n")
	leadStopWrite(t, fx.project+"/board/stories/story-a.md", "# story a\n")
	for _, p := range []string{"epics/epic-a.md", "stories/story-a.md", "epics", "stories"} {
		leadStopAge(t, fx.project+"/board/"+p, leadStopOld)
	}
	return fx
}

// leadStopResult is what one run gave.
type leadStopResult struct {
	code           int
	stdout, stderr string
}

// run runs the entry on fx with stdin as the hook's JSON.
func (fx *leadStopFx) run(t *testing.T, stdin string) leadStopResult {
	t.Helper()
	var stdout, stderr bytes.Buffer
	c := &call{
		args: []string{fx.root, fx.pwd}, stdin: strings.NewReader(stdin),
		stdout: &stdout, stderr: &stderr, store: store.Files{},
	}
	env := func(name string) string {
		switch name {
		case leadStopHerdrEnv:
			return fx.herdrEnv
		case leadfile.EnvPid:
			return fx.claudePid
		case leadStopProjectDirEnv:
			return fx.projectDir
		case leadStopHomeEnv:
			return fx.home
		case leadStopHerdrBinEnv:
			return fx.herdrBin
		}
		return ""
	}
	h := leadStopHerdr{fx: fx}
	code := leadStop(c, leadStopDeps{store: store.Files{}, repo: leadStopGit{fx}, agents: h, herdr: h, getenv: env})
	return leadStopResult{code, stdout.String(), stderr.String()}
}

// swarmCalls are the stub swarm.sh's calls, one line each.
func (fx *leadStopFx) swarmCalls(t *testing.T) []string {
	t.Helper()
	data, err := os.ReadFile(fx.root + "/bin/calls")
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
}

// events are the project's events.tsv lines, each without its time.
func (fx *leadStopFx) events(t *testing.T) []string {
	t.Helper()
	data, err := os.ReadFile(fx.project + "/.swarm/events.tsv")
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	var lines []string
	for _, l := range strings.Split(strings.TrimSuffix(string(data), "\n"), "\n") {
		_, rest, _ := strings.Cut(l, "\t")
		lines = append(lines, rest)
	}
	return lines
}

// leadStopLine is the verdict line, its time dropped, that the entry logs for step.
func leadStopLine(step, verdict string) string {
	return "lead-stop\t" + step + "\t-\t" + verdict + " ~~ role=lead version=" + leadStopVersion
}

// leadStopBlock is lead-stop.sh's python3 block for line, written out byte for byte.
func leadStopBlock(line string) string {
	return `{"decision": "block", "reason": "next says: ` + line + `. Start it now, or tell the user why it cannot start."}` + "\n"
}

// leadStopStop is the hook's input on a plain stop.
const leadStopStop = `{"session_id": "s1", "cwd": "/somewhere", "stop_hook_active": false}`

// check asserts r and fx's logs: the swarm.sh calls, the git and herdr lookups, the verdict lines and
// stdout.
func (fx *leadStopFx) check(t *testing.T, r leadStopResult, swarm, lookups, events []string, stdout string) {
	t.Helper()
	if r.code != 0 || r.stdout != stdout || r.stderr != "" {
		t.Errorf("code %d, stdout %q, stderr %q; want 0, %q, nothing", r.code, r.stdout, r.stderr, stdout)
	}
	if got := fx.swarmCalls(t); !slices.Equal(got, swarm) {
		t.Errorf("swarm.sh calls %q; want %q", got, swarm)
	}
	if !slices.Equal(fx.lookups, lookups) {
		t.Errorf("git and herdr calls %q; want %q", fx.lookups, lookups)
	}
	if got := fx.events(t); !slices.Equal(got, events) {
		t.Errorf("events.tsv %q; want %q", got, events)
	}
}

// If the entry stops reading stop_hook_active, it reads the setting and the step and logs a line,
// and this goes red.
func TestLeadStopHookActiveAllows(t *testing.T) {
	fx := newLeadStopFx(t, "conduct epic-a")
	r := fx.run(t, `{"stop_hook_active": true, "cwd": "/somewhere"}`)
	fx.check(t, r, nil, nil, nil, "")
}

// If lead_stop = off stops allowing at once, the entry reads the step and logs a line, and this goes
// red.
func TestLeadStopOffLogsNothing(t *testing.T) {
	fx := newLeadStopFx(t, "conduct epic-a")
	leadStopWrite(t, fx.root+"/bin/lead_stop", "off\n")
	r := fx.run(t, leadStopStop)
	fx.check(t, r, []string{"config lead_stop"}, nil, nil, "")
}

// If the entry stops taking a fresh kept step, it runs _step, whose answer (hld) differs from the kept
// one, and this goes red.
func TestLeadStopFreshStepRunsNoStep(t *testing.T) {
	fx := newLeadStopFx(t, "hld big")
	kept := fx.project + "/.swarm/lead/stop-step"
	leadStopWrite(t, kept, "conduct epic-a\n")
	leadStopAge(t, kept, time.Now().Add(-5*time.Second))
	r := fx.run(t, leadStopStop)
	fx.check(t, r, []string{"config lead_stop", "config board_dir"}, []string{"herdr"},
		[]string{leadStopLine("conduct", "blocked")}, leadStopBlock("conduct epic-a"))
}

// If the entry reuses a stale kept step, or stops keeping the step it read, _step runs on the second
// stop too (or never), and this goes red.
func TestLeadStopStaleStepRunsAndKeeps(t *testing.T) {
	fx := newLeadStopFx(t, "hld big")
	kept := fx.project + "/.swarm/lead/stop-step"
	leadStopWrite(t, kept, "conduct epic-a\n")
	leadStopAge(t, kept, time.Now().Add(-2*time.Minute))
	before := time.Now().Unix()
	r := fx.run(t, leadStopStop)
	fx.check(t, r, []string{"config lead_stop", "_step"}, nil,
		[]string{leadStopLine("hld", "blocked")}, leadStopBlock("hld big"))
	data, err := os.ReadFile(kept)
	if err != nil || string(data) != "hld big\n" {
		t.Errorf("the kept step is %q (%v); want %q", data, err, "hld big\n")
	}
	if info, err := os.Stat(kept); err != nil || info.ModTime().Unix() < before || info.ModTime().After(time.Now()) {
		t.Errorf("the kept step's time is not when the read started (%v)", err)
	}
	r = fx.run(t, leadStopStop)
	fx.check(t, r, []string{"config lead_stop", "_step", "config lead_stop", "config board_dir"}, nil,
		[]string{leadStopLine("hld", "blocked"), leadStopLine("hld", "blocked")}, leadStopBlock("hld big"))
}

// If boardNewer stops seeing a story or an epic written since the kept step was read, the stop blocks on
// the kept step and runs no _step, and this goes red.
func TestLeadStopNewerBoardRunsStep(t *testing.T) {
	for _, file := range []string{"stories/story-b.md", "epics/epic-b.md"} {
		t.Run(file, func(t *testing.T) {
			fx := newLeadStopFx(t, "hld big")
			kept := fx.project + "/.swarm/lead/stop-step"
			leadStopWrite(t, kept, "conduct epic-a\n")
			leadStopAge(t, kept, time.Now().Add(-5*time.Second))
			leadStopWrite(t, fx.project+"/board/"+file, "# new\n")
			r := fx.run(t, leadStopStop)
			fx.check(t, r, []string{"config lead_stop", "config board_dir", "_step"}, nil,
				[]string{leadStopLine("hld", "blocked")}, leadStopBlock("hld big"))
		})
	}
}

// leadStopGone is how long after the run a _step cut at the deadline may live, with its children.
const leadStopGone = 5 * time.Second

// leadStopPid is the pid the stub wrote to file under the root's bin.
func (fx *leadStopFx) leadStopPid(t *testing.T, file string) int {
	t.Helper()
	data, err := os.ReadFile(fx.root + "/bin/" + file)
	if err != nil {
		t.Fatal(err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil {
		t.Fatal(err)
	}
	return pid
}

// leadStopAlive reports whether process pid still runs: a signal 0 that finds it, or that another
// user's process refuses.
func leadStopAlive(pid int) bool {
	err := syscall.Kill(pid, 0)
	return err == nil || errors.Is(err, syscall.EPERM)
}

// leadStopGoneAll fails for each process named, by the file the stub wrote its pid to, that still runs
// leadStopGone after the call. Whatever is left is killed at the test's end, so a red run leaves
// nothing behind either.
func (fx *leadStopFx) leadStopGoneAll(t *testing.T, files ...string) {
	t.Helper()
	pids := map[string]int{}
	for _, f := range files {
		pids[f] = fx.leadStopPid(t, f)
	}
	t.Cleanup(func() {
		for _, pid := range pids {
			_ = syscall.Kill(pid, syscall.SIGKILL)
		}
	})
	until := time.Now().Add(leadStopGone)
	for f, pid := range pids {
		for leadStopAlive(pid) && time.Now().Before(until) {
			time.Sleep(50 * time.Millisecond)
		}
		if leadStopAlive(pid) {
			t.Errorf("the process in %s (pid %d) still runs %v after the run", f, pid, leadStopGone)
		}
	}
}

// leadStopShort sets a deadline of 4.5 s: room for the config call on a slow machine, well short of
// a stub's 30 s sleep.
func leadStopShort(t *testing.T) {
	t.Setenv("SWARM_SLEEP_SCALE", "0.1")
}

// leadStopQuick is the most a run cut at leadStopShort's deadline may take.
const leadStopQuick = 8 * time.Second

// If the entry waits for a _step past the deadline, it blocks on the step the stub prints late, and
// takes as long as the stub sleeps, and this goes red. If the deadline stops killing _step's process
// group, the stub's bash or the child it started lives on past the run, and this goes red too.
func TestLeadStopStepPastTheDeadlineAllows(t *testing.T) {
	fx := newLeadStopFx(t, "hld big")
	leadStopShort(t)
	leadStopWrite(t, fx.root+"/bin/step_sleep", "30\n")
	start := time.Now()
	r := fx.run(t, leadStopStop)
	if took := time.Since(start); took > leadStopQuick {
		t.Errorf("the run took %v, past the deadline", took)
	}
	fx.check(t, r, []string{"config lead_stop", "_step"}, nil, []string{leadStopLine("-", "allowed")}, "")
	fx.leadStopGoneAll(t, "step_pid", "step_child")
}

// A _step whose child prints the step after _step itself has exited, still before the deadline: the
// entry reads the output to its end, as it did before the deadline killed anything. If the read stops
// when _step exits, or a grace for the output starts then in place of at the deadline, the stop is
// allowed with step -, and this goes red.
func TestLeadStopStepPrintedByAChildInTime(t *testing.T) {
	fx := newLeadStopFx(t, "hld big")
	leadStopWrite(t, fx.root+"/bin/step_late", "2\n")
	r := fx.run(t, leadStopStop)
	fx.check(t, r, []string{"config lead_stop", "_step"}, nil,
		[]string{leadStopLine("hld", "blocked")}, leadStopBlock("hld big"))
}

// A _step that has exited while its child, which holds its output, runs past the deadline: exec no
// longer kills anything once _step itself has exited. If the deadline stops killing the group in that
// case, the child lives on, or the run waits for it, and this goes red.
func TestLeadStopStepChildPastTheDeadlineGoes(t *testing.T) {
	fx := newLeadStopFx(t, "hld big")
	leadStopShort(t)
	leadStopWrite(t, fx.root+"/bin/step_late", "30\n")
	start := time.Now()
	r := fx.run(t, leadStopStop)
	if took := time.Since(start); took > leadStopQuick {
		t.Errorf("the run took %v, past the deadline", took)
	}
	fx.check(t, r, []string{"config lead_stop", "_step"}, nil, []string{leadStopLine("-", "allowed")}, "")
	fx.leadStopGoneAll(t, "step_child")
}

// leadStopCase is one step and the fixture it runs over.
type leadStopCase struct {
	name, step string
	setup      func(t *testing.T, fx *leadStopFx)
	swarm      []string // the swarm.sh calls past config lead_stop and _step
	lookups    []string
	blocked    bool
}

// leadStopPane writes a tab record and has herdr list the agent in its pane with a known status.
func leadStopPane(t *testing.T, fx *leadStopFx, tab, record, agent string) {
	leadStopWrite(t, fx.project+"/.swarm/state/"+tab, record+"\n")
	fx.agents = `{"result": {"agents": [` + agent + `]}}`
}

// leadStopBoardCall is Started's board lookup.
var leadStopBoardCall = []string{"config board_dir"}

// leadStopCases are each step the hook knows, started and not, with the lookups each reads.
var leadStopCases = []leadStopCase{
	{name: "collect blocks with no lookup", step: "collect epic-a", blocked: true},
	{name: "hld not started", step: "hld big", blocked: true},
	{name: "hld finishing", step: "hld big", setup: func(t *testing.T, fx *leadStopFx) {
		if err := os.MkdirAll(filepath.Dir(fx.project)+"/"+filepath.Base(fx.project)+"-wt/_board-finish-big", 0o755); err != nil {
			t.Fatal(err)
		}
	}},
	{name: "plan-epic drafted by the critic", step: "plan-epic epic-a", swarm: leadStopBoardCall,
		lookups: []string{"git show-ref"}, setup: func(t *testing.T, fx *leadStopFx) {
			leadStopWrite(t, fx.project+"/.swarm/epic-a/critic.json", "{}\n")
		}},
	{name: "plan-epic drafted on its branch", step: "plan-epic epic-a",
		lookups: []string{"git show-ref", "git symbolic-ref", "git rev-list"}, setup: func(_ *testing.T, fx *leadStopFx) {
			fx.branch, fx.past = true, "abc123\n"
		}},
	{name: "plan-epic planner in its tab", step: "plan-epic epic-a", swarm: leadStopBoardCall,
		lookups: []string{"git show-ref", "herdr"}, setup: func(t *testing.T, fx *leadStopFx) {
			leadStopPane(t, fx, "scope-epic-a-2", "w1:p2", `{"pane_id": "w1:p2", "agent_status": "idle"}`)
		}},
	{name: "plan-epic not started", step: "plan-epic epic-a", swarm: leadStopBoardCall,
		lookups: []string{"git show-ref", "herdr"}, blocked: true},
	{name: "plan-hld drafted by the critic", step: "plan-hld big", swarm: leadStopBoardCall,
		lookups: []string{"git show-ref"}, setup: func(t *testing.T, fx *leadStopFx) {
			leadStopWrite(t, fx.project+"/.swarm/big/critic.json", "{}\n")
		}},
	{name: "plan-hld not started", step: "plan-hld big", swarm: leadStopBoardCall,
		lookups: []string{"git show-ref", "herdr"}, blocked: true},
	{name: "story after the backlog report", step: "story story-a", swarm: leadStopBoardCall,
		setup: func(t *testing.T, fx *leadStopFx) {
			leadStopWrite(t, fx.project+"/.swarm/conduct-backlog.report.md", "# report\n")
		}},
	{name: "story builder runs", step: "story story-a", lookups: []string{"herdr"},
		setup: func(t *testing.T, fx *leadStopFx) {
			leadStopPane(t, fx, "build", "w1:p3 story-a", `{"pane_id": "w1:p3", "agent_status": "working"}`)
		}},
	{name: "story not started", step: "story story-a", lookups: []string{"herdr"}, blocked: true},
	{name: "resume the report did not start", step: "resume story-a",
		setup: func(t *testing.T, fx *leadStopFx) {
			leadStopWrite(t, fx.project+"/.swarm/conduct-backlog.report.md", "not started: story-a (no slot)\n")
			leadStopAge(t, fx.project+"/.swarm/conduct-backlog.report.md", leadStopOld.Add(-time.Hour))
		}},
	{name: "resume not started", step: "resume story-a", lookups: []string{"herdr"}, blocked: true},
	{name: "conduct conductor runs", step: "conduct epic-a", lookups: []string{"herdr"},
		setup: func(t *testing.T, fx *leadStopFx) {
			leadStopPane(t, fx, "epic-a", "w1:p1", `{"pane_id": "w1:p1", "name": "conduct-epic-a", "agent_status": "idle"}`)
		}},
	{name: "conduct not started", step: "conduct epic-a", lookups: []string{"herdr"}, blocked: true},
	{name: "another step has started", step: "release v1.2.3"},
}

// If a step's branch reads a lookup it does not need (board, git or herdr), drops one it needs, or
// gives the wrong verdict, its case goes red. A blocked case's stdout is lead-stop.sh's JSON byte
// for byte, and every case logs exactly one line.
func TestLeadStopSteps(t *testing.T) {
	for _, tc := range leadStopCases {
		t.Run(tc.name, func(t *testing.T) {
			fx := newLeadStopFx(t, tc.step)
			if tc.setup != nil {
				tc.setup(t, fx)
			}
			r := fx.run(t, leadStopStop)
			step, _ := leadStopFields(tc.step)
			verdict, stdout := "allowed", ""
			if tc.blocked {
				verdict, stdout = "blocked", leadStopBlock(tc.step)
			}
			fx.check(t, r, append([]string{"config lead_stop", "_step"}, tc.swarm...), tc.lookups,
				[]string{leadStopLine(step, verdict)}, stdout)
		})
	}
}

// If the block stops escaping the line as python3's json.dumps does, this goes red.
func TestLeadStopBlockIsTheHooksJSON(t *testing.T) {
	fx := newLeadStopFx(t, `conduct epic-a "quoted"`)
	r := fx.run(t, leadStopStop)
	want := `{"decision": "block", "reason": "next says: conduct epic-a \"quoted\". Start it now, or tell the user why it cannot start."}` + "\n"
	fx.check(t, r, []string{"config lead_stop", "_step"}, []string{"herdr"}, []string{leadStopLine("conduct", "blocked")}, want)
}

// If a herdr list that fails, or a session outside herdr, stops allowing the stop, the conduct step
// blocks, and this goes red.
func TestLeadStopHerdrFailureAllows(t *testing.T) {
	fx := newLeadStopFx(t, "conduct epic-a")
	fx.agentsErr = errors.New("herdr: no server")
	r := fx.run(t, leadStopStop)
	fx.check(t, r, []string{"config lead_stop", "_step"}, []string{"herdr"}, []string{leadStopLine("conduct", "allowed")}, "")

	fx = newLeadStopFx(t, "conduct epic-a")
	fx.herdrEnv = ""
	r = fx.run(t, leadStopStop)
	fx.check(t, r, []string{"config lead_stop", "_step"}, nil, []string{leadStopLine("conduct", "allowed")}, "")
}

// If wrong arguments exit 2, which Claude Code reads as a block, or run anything, this goes red.
func TestLeadStopArguments(t *testing.T) {
	fx := newLeadStopFx(t, "conduct epic-a")
	var stdout, stderr bytes.Buffer
	c := &call{args: []string{fx.root}, stdin: strings.NewReader(leadStopStop), stdout: &stdout, stderr: &stderr, store: store.Files{}}
	h := leadStopHerdr{fx: fx}
	code := leadStop(c, leadStopDeps{store: store.Files{}, repo: leadStopGit{fx}, agents: h, herdr: h, getenv: os.Getenv})
	if code != leadStopUsageExit || stdout.Len() != 0 || !strings.Contains(stderr.String(), "_lead-stop takes <plugin root> <pwd>") {
		t.Errorf("code %d, stdout %q, stderr %q", code, stdout.String(), stderr.String())
	}
	if fx.swarmCalls(t) != nil {
		t.Errorf("wrong arguments ran swarm.sh")
	}
}

// The starts ps prints for sess-a's process (pid 4242) and sess-b's (pid 5151).
const (
	leadStopStartA = "Mon Dec 14 09:00:00 2026"
	leadStopStartB = "Tue Dec 15 08:00:00 2026"
)

// leadStopPs is ps -A -o pid=,lstart='s stdout with both processes running.
const leadStopPs = "  4242 " + leadStopStartA + "\n  5151 " + leadStopStartB + "\n"

// leadStopTakeOver is a lead file, in internal/leadfile's row format, in which sess-a took the lead
// and sess-b then took it over: sess-a is superseded by sess-b, whose row is the lead's.
const leadStopTakeOver = "claim\tsess-a\t4242\t" + leadStopStartA + "\t2026-12-15T09:00:00Z\n" +
	"claim\tsess-b\t5151\t" + leadStopStartB + "\t2026-12-15T10:00:00Z\n"

// leadStopRekeyed is a lead file in which sess-a's process claimed again as sess-a2 after a /clear:
// sess-a is superseded by a row of its own process.
const leadStopRekeyed = "claim\tsess-a\t4242\t" + leadStopStartA + "\t2026-12-15T09:00:00Z\n" +
	"claim\tsess-a2\t4242\t" + leadStopStartA + "\t2026-12-15T10:00:00Z\n"

// leadStopSession is the hook's input on a plain stop in session id, written into the JSON as it is.
func leadStopSession(id string) string {
	return `{"session_id": "` + id + `", "cwd": "/somewhere", "stop_hook_active": false}`
}

// leadStopLeads writes text as the project's lead file.
func (fx *leadStopFx) leadStopLeads(t *testing.T, text string) {
	t.Helper()
	leadStopWrite(t, leadfile.Path(fx.project), text)
}

// sess-a, superseded by sess-b, stops on a step that has not started. If the check comes after the
// kept step's read, _step runs (or config board_dir, for the kept step that is fresh), and this goes
// red. So it does if the stop writes a kept step, or changes the one there.
func TestLeadStopSupersededAllows(t *testing.T) {
	fx := newLeadStopFx(t, "conduct epic-a")
	fx.leadStopLeads(t, leadStopTakeOver)
	r := fx.run(t, leadStopSession("sess-a"))
	fx.check(t, r, []string{"config lead_stop"}, nil, []string{leadStopLine("superseded", "allowed")}, "")
	kept := leadstop.StepPath(fx.project)
	if _, err := os.Stat(kept); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a superseded stop wrote a kept step (%v)", err)
	}

	fx = newLeadStopFx(t, "conduct epic-a")
	fx.leadStopLeads(t, leadStopTakeOver)
	kept = leadstop.StepPath(fx.project)
	leadStopWrite(t, kept, "hld big\n")
	when := time.Now().Add(-5 * time.Second).Truncate(time.Second)
	leadStopAge(t, kept, when)
	r = fx.run(t, leadStopSession("sess-a"))
	fx.check(t, r, []string{"config lead_stop"}, nil, []string{leadStopLine("superseded", "allowed")}, "")
	data, err := os.ReadFile(kept)
	if err != nil || string(data) != "hld big\n" {
		t.Errorf("the kept step is %q (%v); want it as it was, %q", data, err, "hld big\n")
	}
	if info, err := os.Stat(kept); err != nil || !info.ModTime().Equal(when) {
		t.Errorf("the kept step's time changed (%v)", err)
	}
}

// Each of these stops goes on as today, so the step that has not started blocks. If the lead's own
// stop, an input with no session id, an id ValidID refuses, or a lead file that cannot be read
// allowed, its case goes red.
func TestLeadStopNotSupersededBlocks(t *testing.T) {
	for _, tc := range []struct{ name, leads, stdin string }{
		{"the lead, sess-b", leadStopTakeOver, leadStopSession("sess-b")},
		{"no session_id", leadStopTakeOver, `{"cwd": "/somewhere", "stop_hook_active": false}`},
		{"a session_id with a tab in it", leadStopTakeOver, leadStopSession(`sess\ta`)},
		{"sess-a, with a bad row in the lead file", leadStopTakeOver + "claim\tsess-c\n", leadStopSession("sess-a")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fx := newLeadStopFx(t, "conduct epic-a")
			fx.leadStopLeads(t, tc.leads)
			r := fx.run(t, tc.stdin)
			fx.check(t, r, []string{"config lead_stop", "_step"}, []string{"herdr"},
				[]string{leadStopLine("conduct", "blocked")}, leadStopBlock("conduct epic-a"))
		})
	}
}

// The check comes after stop_hook_active and lead_stop = off. If it moves before either, sess-a's stop
// logs its superseded line there, and this goes red.
func TestLeadStopSupersededOrder(t *testing.T) {
	fx := newLeadStopFx(t, "conduct epic-a")
	fx.leadStopLeads(t, leadStopTakeOver)
	r := fx.run(t, `{"session_id": "sess-a", "cwd": "/somewhere", "stop_hook_active": true}`)
	fx.check(t, r, nil, nil, nil, "")

	fx = newLeadStopFx(t, "conduct epic-a")
	fx.leadStopLeads(t, leadStopTakeOver)
	leadStopWrite(t, fx.root+"/bin/lead_stop", "off\n")
	r = fx.run(t, leadStopSession("sess-a"))
	fx.check(t, r, []string{"config lead_stop"}, nil, nil, "")
}

// leadStopPsCall is the one ps read the pair check makes.
var leadStopPsCall = "ps " + leadfile.PsColumns

// A session is the pair of its id and its process. If a superseded id whose CLAUDE_PID and start are
// the lead row's stops blocking, case (a) goes red; if a pid that matches with another start, a pid
// of 0 or a start of - counts as the lead's, or a ps read that fails or does not list the pid allows,
// their cases go red; and if the lead's stop or a superseded one with another pid (or none) changes,
// (b) or (c) does.
func TestLeadStopSupersededPair(t *testing.T) {
	for _, tc := range []struct {
		name, leads, session, pid, ps string
		psErr                         error
		lookups                       []string
		blocked                       bool
	}{
		{name: "(a) sess-a, superseded by its own process's row, with that pid and start",
			leads: leadStopRekeyed, session: "sess-a", pid: "4242", ps: leadStopPs,
			lookups: []string{leadStopPsCall, "herdr"}, blocked: true},
		{name: "sess-a, with that pid and another start (the pid reused)",
			leads: leadStopRekeyed, session: "sess-a", pid: "4242", ps: "  4242 Tue Dec 15 11:00:00 2026\n",
			lookups: []string{leadStopPsCall}},
		{name: "sess-a, with that pid and a ps read that fails",
			leads: leadStopRekeyed, session: "sess-a", pid: "4242", psErr: errors.New("ps: no"),
			lookups: []string{leadStopPsCall, "herdr"}, blocked: true},
		{name: "sess-a, with that pid and a ps list that does not name it",
			leads: leadStopRekeyed, session: "sess-a", pid: "4242", ps: "  5151 " + leadStopStartB + "\n",
			lookups: []string{leadStopPsCall, "herdr"}, blocked: true},
		{name: "sess-a, with CLAUDE_PID 0 and a lead row of pid 0",
			leads:   "claim\tsess-a\t0\t-\t2026-12-15T09:00:00Z\nclaim\tsess-a2\t0\t-\t2026-12-15T10:00:00Z\n",
			session: "sess-a", pid: "0", ps: "  0 " + leadStopStartA + "\n"},
		{name: "sess-a, with the lead row's pid and a start of -",
			leads:   "claim\tsess-a\t4242\t-\t2026-12-15T09:00:00Z\nclaim\tsess-a2\t4242\t-\t2026-12-15T10:00:00Z\n",
			session: "sess-a", pid: "4242", ps: leadStopPs},
		{name: "(b) sess-b, with another CLAUDE_PID", leads: leadStopTakeOver, session: "sess-b", pid: "6161",
			ps: leadStopPs, lookups: []string{"herdr"}, blocked: true},
		{name: "(c) sess-a, with a CLAUDE_PID that is not the lead row's", leads: leadStopTakeOver,
			session: "sess-a", pid: "6161", ps: leadStopPs},
		{name: "sess-a, with its own pid, not the lead row's", leads: leadStopTakeOver,
			session: "sess-a", pid: "4242", ps: leadStopPs},
		{name: "(c) sess-a, with CLAUDE_PID unset", leads: leadStopTakeOver, session: "sess-a", ps: leadStopPs},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fx := newLeadStopFx(t, "conduct epic-a")
			fx.leadStopLeads(t, tc.leads)
			fx.claudePid, fx.ps, fx.psErr = tc.pid, tc.ps, tc.psErr
			r := fx.run(t, leadStopSession(tc.session))
			if tc.blocked {
				fx.check(t, r, []string{"config lead_stop", "_step"}, tc.lookups,
					[]string{leadStopLine("conduct", "blocked")}, leadStopBlock("conduct epic-a"))
				return
			}
			fx.check(t, r, []string{"config lead_stop"}, tc.lookups, []string{leadStopLine("superseded", "allowed")}, "")
		})
	}
}

// The session folder the entry finds the project from: CLAUDE_PROJECT_DIR when it names a folder,
// else the input's cwd as read -r leaves it, else the pwd, and none in a plugin copy. In each case
// the sources the rule puts after the one it takes name no project, so if the entry stops reading
// that source, or reads a later one first, the stop that should block allows with no line, and this
// goes red. If the plugin-copy refusal goes, the copy's stop runs swarm.sh, and this goes red too.
func TestLeadStopSessionFolder(t *testing.T) {
	for _, tc := range []struct {
		name string
		set  func(t *testing.T, fx *leadStopFx) string // sets fx up and gives the hook's input
		lead bool
	}{
		{"CLAUDE_PROJECT_DIR, past the input's cwd and the pwd", func(*testing.T, *leadStopFx) string {
			return leadStopStop
		}, true},
		{"the input's cwd, its spaces trimmed, when CLAUDE_PROJECT_DIR names no folder", func(_ *testing.T, fx *leadStopFx) string {
			fx.projectDir = fx.root + "/gone"
			return `{"session_id": "s1", "cwd": " ` + fx.project + `/board\t", "stop_hook_active": false}`
		}, true},
		{"the pwd when the input has no cwd", func(_ *testing.T, fx *leadStopFx) string {
			fx.projectDir, fx.pwd = "", fx.project+"/board/stories"
			return `{"session_id": "s1", "stop_hook_active": false}`
		}, true},
		{"none when CLAUDE_PROJECT_DIR is a plugin copy", func(t *testing.T, fx *leadStopFx) string {
			copyDir := fx.home + "/.claude/plugins/cache/swarm-dev/swarm-dev/1.0.0"
			leadStopWrite(t, copyDir+"/.claude/swarm/config", "")
			fx.projectDir = copyDir
			return `{"session_id": "s1", "cwd": "` + fx.project + `", "stop_hook_active": false}`
		}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fx := newLeadStopFx(t, "hld big")
			r := fx.run(t, tc.set(t, fx))
			if !tc.lead {
				fx.check(t, r, nil, nil, nil, "")
				return
			}
			fx.check(t, r, []string{"config lead_stop", "_step"}, nil,
				[]string{leadStopLine("hld", "blocked")}, leadStopBlock("hld big"))
		})
	}
}

// herdr's agent list runs from the herdr HERDR_BIN_PATH names, and from herdr when it is unset, as the
// hook's ${HERDR_BIN_PATH:-herdr}: never through the runner's Agents, the herdr on PATH, which the stub
// fails on. If the entry runs another herdr, this goes red.
func TestLeadStopHerdrBinPath(t *testing.T) {
	for _, tc := range []struct{ set, want string }{
		{"/opt/herdr/bin/herdr", "/opt/herdr/bin/herdr"},
		{"", "herdr"},
	} {
		fx := newLeadStopFx(t, "conduct epic-a")
		fx.herdrBin = tc.set
		r := fx.run(t, leadStopStop)
		fx.check(t, r, []string{"config lead_stop", "_step"}, []string{"herdr"},
			[]string{leadStopLine("conduct", "blocked")}, leadStopBlock("conduct epic-a"))
		if !slices.Equal(fx.herdrRan, []string{tc.want}) {
			t.Errorf("with HERDR_BIN_PATH %q herdr ran from %q; want %q", tc.set, fx.herdrRan, tc.want)
		}
	}
}
