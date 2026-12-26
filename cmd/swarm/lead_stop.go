package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/herdr"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/agentenv"
	"github.com/redscaresu/swarm-dev/internal/agentnames"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/events"
	"github.com/redscaresu/swarm-dev/internal/hookinput"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/leadfile"
	"github.com/redscaresu/swarm-dev/internal/leadsession"
	"github.com/redscaresu/swarm-dev/internal/leadstop"
	"github.com/redscaresu/swarm-dev/internal/panes"
)

// leadStopArgs is how many arguments _lead-stop takes: <plugin root> <pwd>.
const leadStopArgs = 2

// leadStopUsageExit is the exit code of a run given the wrong arguments. It is not exitUsage: Claude
// Code reads a Stop hook's exit 2 as a block, with stderr as the reason, so this entry never exits 2.
const leadStopUsageExit = 1

// The swarm.sh calls the entry makes, as the hook's swarm() makes them.
const (
	leadStopConfig     = "config"
	leadStopSetting    = "lead_stop"
	leadStopBoardKey   = "board_dir"
	leadStopStepForm   = "_step"
	leadStopSettingOff = "off" // lead_stop's value that allows every stop with no line
)

// leadStopNoStep is the step a verdict logs before the step was read, the hook's step=-.
const leadStopNoStep = "-"

// leadStopSuperseded is the step a superseded session's allowed line logs in place of next's step.
// internal/leadqueue's LeadPane skips a lead-stop line with this target.
const leadStopSuperseded = "superseded"

// leadStopScript is the plugin's swarm.sh under its root, the hook's ${sw}.
const leadStopScript = "/bin/swarm.sh"

// leadStopExecBits are the mode bits the hook's [[ -x ]] asks for, any one of them.
const leadStopExecBits = 0o111

// The hook's live() runs herdr only inside herdr, where HERDR_ENV is 1, and runs
// ${HERDR_BIN_PATH:-herdr}.
const (
	leadStopHerdrEnv     = "HERDR_ENV"
	leadStopHerdrOn      = "1"
	leadStopHerdrBinEnv  = "HERDR_BIN_PATH"
	leadStopHerdrProgram = "herdr"
)

// The environment the session folder is found from, as hooks/lead-session.sh's session_dir read it.
const (
	leadStopProjectDirEnv = "CLAUDE_PROJECT_DIR"
	leadStopConfigDirEnv  = "CLAUDE_CONFIG_DIR"
	leadStopHomeEnv       = "HOME"
)

var (
	errLeadStopOutsideHerdr = errors.New("_lead-stop: HERDR_ENV is not 1, so there is no herdr to ask")
	errLeadStopDeadline     = errors.New("_lead-stop: the deadline has passed")
	errLeadStopBoard        = errors.New("_lead-stop: swarm.sh config board_dir gave no folder")
)

// leadStopDeps are what the entry reaches outside the binary through, so a test can pass stubs.
type leadStopDeps struct {
	store  iface.StampStore
	repo   iface.Repo
	agents iface.AgentRunner
	herdr  iface.HookHerdr
	getenv func(string) string
}

func init() {
	// hooks/lead-stop.sh runs it, past the hook's gate.
	register("_lead-stop", entry{run: func(c *call) int {
		return leadStop(c, leadStopDeps{store: store.Files{}, repo: git.Repo{}, agents: herdr.Runner{},
			herdr: herdr.Runner{}, getenv: os.Getenv})
	}})
}

// leadStop is the _lead-stop entry: hooks/lead-stop.sh's decision from its JSON read to its verdict,
// run as `_lead-stop <plugin root> <pwd>` with the hook's JSON on stdin, <pwd> the hook's folder. It
// needs no frame. The hook runs it past its agent gate, and the entry finds the project itself
// (leadStopProject), as the hook's lead_project "$(session_dir <cwd>)" found it. It runs the root's
// swarm.sh through the bridge, so the frame it makes names the root as its home and the project as its
// project. The hook's functions these comments name (swarm(), within, allow(), board(), fresh_step,
// live() and the rest) are the bash hooks/lead-stop.sh of v0.40.0, the last before the hook ran this
// entry.
//
// It does what that hook did, in order:
//   - stdin as the hook's python3 reads it (hookinput.Fields). An input that python3 would fail
//     on, or a stop_hook_active of true, allows the stop with no line.
//   - The project (leadStopProject). A session that is no lead's allows with no line.
//   - The root's swarm.sh not executable allows with no line.
//   - The deadline (leadstop.Deadline). A sleep scale bin/swarm.sh refuses gets the 1 s floor, as
//     the hook's perl read it, and the swarm.sh call after it refuses that scale, which allows,
//     logging step -. One too large to count allows, logging step -.
//   - `swarm.sh config lead_stop`. off allows with no line.
//   - The lead file (internal/leadfile), read for the hook input's session_id: a session it marks
//     superseded, whose process is not the current lead's, allows, logging step superseded. That
//     stop reads no kept step, runs no _step and writes no stop-step (superseded).
//   - The kept step when leadstop.Cache's Fresh gives one, else the first line of `swarm.sh _step`,
//     kept with Keep and dated to when the read started. A _step that fails, or that prints an
//     empty first line, allows, logging step -.
//   - leadstop.Check's Started, its lookups as functions it calls only in the branch that needs
//     them: `swarm.sh config board_dir` (read at most once, and shared with Fresh), git through the
//     repo adapter, and herdr's agent list through the herdr adapter, with panes.Listed and
//     agentnames.Cut. A lookup that fails allows.
//   - The verdict line (leadstop.LogVerdict), and for a step that has not started, leadstop.Block's
//     JSON on stdout.
//
// Every swarm.sh, git and herdr call runs under the deadline, and one past it allows. At the deadline
// the bridge kills swarm.sh's process group, as the hook's within does, so no swarm.sh of a turn
// end runs on. The project lookup's git runs before the deadline is set, under leadsession's own bound.
//
// It exits 0 on every path but wrong arguments, which exit leadStopUsageExit with one line.
func leadStop(c *call, d leadStopDeps) int {
	if len(c.args) != leadStopArgs {
		return c.die(leadStopUsageExit, "_lead-stop takes <plugin root> <pwd>, and was given "+
			strconv.Itoa(len(c.args))+" argument(s)")
	}
	in, err := io.ReadAll(c.stdin)
	if err != nil {
		return 0
	}
	v := hookinput.Fields(in)
	if v.Fails(hookinput.KeyCwd) || v.StopHookActive {
		return 0
	}
	project, ok := leadStopProject(d, hookinput.ShellRead(v.Cwd), c.args[1])
	if !ok {
		return 0
	}
	r := &leadStopRun{c: c, d: d, root: c.args[0], project: project, session: v.SessionID}
	if info, err := d.store.Stat(r.root + leadStopScript); err != nil || info.Mode().Perm()&leadStopExecBits == 0 {
		return 0
	}
	r.log = events.New(d.store, r.project, r.root, io.Discard)
	deadline, err := leadstop.Deadline(clock.Real())
	if err != nil {
		return r.allow(leadStopNoStep)
	}
	r.deadline = deadline
	return r.decide()
}

// leadStopProject is the project whose lead's session this is, and true; or "" and false for a
// session that is no lead's. The session folder is leadsession.SessionDir's: CLAUDE_PROJECT_DIR when it
// names a folder, else cwd (the input's, as the hook's read -r left it), else pwd, refused in a plugin
// copy. The project is leadsession.Project's from that folder and the agent, gh caller and project
// settings.
func leadStopProject(d leadStopDeps, cwd, pwd string) (string, bool) {
	if cwd == "" {
		cwd = pwd
	}
	dir, ok := leadsession.SessionDir(d.store, leadsession.Dirs{Cwd: cwd, ProjectDir: d.getenv(leadStopProjectDirEnv),
		ConfigDir: d.getenv(leadStopConfigDirEnv), Home: d.getenv(leadStopHomeEnv)})
	if !ok {
		return "", false
	}
	return leadsession.Project(d.repo, d.store, leadsession.Session{Dir: dir, Agent: d.getenv(agentenv.SwarmAgent),
		GhCaller: d.getenv(agentenv.SwarmGhCaller), Project: d.getenv(agentenv.SwarmProject)})
}

// leadStopRun is one run of the entry past its gate.
type leadStopRun struct {
	c             *call
	d             leadStopDeps
	root, project string
	session       string // the hook input's session_id, "" when it has none
	deadline      time.Time
	log           *events.Appender
	board         string // config board_dir once a read of it gave a folder
}

// decide reads the setting and the step, then gives the verdict.
func (r *leadStopRun) decide() int {
	mode, ok := r.swarmOut(leadStopConfig, leadStopSetting)
	if !ok {
		return r.allow(leadStopNoStep)
	}
	if strings.TrimRight(mode, "\n") == leadStopSettingOff {
		return 0
	}
	if r.superseded() {
		return r.allow(leadStopSuperseded)
	}
	cache := leadstop.Cache{Store: r.d.store, Path: leadstop.StepPath(r.project), Forbidden: r.log.Forbidden()}
	line, fresh := cache.Fresh(clock.Real(), r.boardNewer)
	if !fresh {
		start := clock.Real()
		out, ok := r.swarmOut(leadStopStepForm)
		line, _, _ = strings.Cut(out, "\n")
		if !ok || line == "" {
			return r.allow(leadStopNoStep)
		}
		// A step that cannot be kept changes nothing, as keep_step's failures change nothing.
		_ = cache.Keep(line, start)
	}
	step, subject := leadStopFields(line)
	check := leadstop.Check{
		Store: r.d.store, Repo: r.d.repo, Project: r.project,
		GitBound: r.left, Board: r.boardDir, Agents: r.herdrAgents,
		Listed: panes.Listed, Cut: agentnames.Cut,
	}
	started, err := check.Started(step, subject)
	if err != nil || started {
		return r.allow(step)
	}
	block, err := leadstop.Block(line)
	if err != nil {
		return r.allow(step)
	}
	// The hook drops a log that cannot be written, and a stdout that fails leaves the stop allowed.
	_ = leadstop.LogVerdict(r.log, clock.Real(), step, leadstop.Blocked)
	_, _ = r.c.stdout.Write(block)
	return 0
}

// superseded reports whether the lead file marks the session superseded and its process is not the
// current lead's (leadProcess). An id ValidID refuses, no lead file and a file that cannot be read are
// not superseded, so a bad read never allows. It reads the file itself: _step's cache has no session
// in its key.
func (r *leadStopRun) superseded() bool {
	if !leadfile.ValidID(r.session) {
		return false
	}
	rows, err := leadfile.File{Store: r.d.store, Path: leadfile.Path(r.project)}.Read()
	if err != nil {
		return false
	}
	state := leadfile.Replay(rows)
	if _, ok := state.Superseded(r.session); !ok {
		return false
	}
	return !r.leadProcess(state.LeadRow)
}

// leadProcess reports whether the hook's CLAUDE_PID is the process of row, the current lead's: the
// row's pid, not 0, written out the same, and ps giving that pid the start row recorded, not -. So a
// session whose id changed on /clear, while its process stayed the lead's, is the lead. CLAUDE_PID
// unset matches nothing, and the check is by id alone. A ps read that fails or does not list the pid
// (the hook's own Claude Code, so a list that cannot be whole), or a deadline already past, counts as
// the lead's, so a bad read never allows.
func (r *leadStopRun) leadProcess(row leadfile.Row) bool {
	if row.Pid <= 0 || row.Start == leadfile.NoStart || r.d.getenv(leadfile.EnvPid) != strconv.Itoa(row.Pid) {
		return false
	}
	bound := r.left()
	if bound <= 0 {
		return true
	}
	out, err := r.d.agents.Processes(leadfile.PsColumns, bound)
	if err != nil {
		return true
	}
	start, ok := leadfile.StartOf(out, row.Pid)
	return !ok || start == row.Start
}

// allow logs step's allowed line and allows the stop, as the hook's allow() and its started path do.
func (r *leadStopRun) allow(step string) int {
	_ = leadstop.LogVerdict(r.log, clock.Real(), step, leadstop.Allowed)
	return 0
}

// left is the time before the deadline, which bounds each git call.
func (r *leadStopRun) left() time.Duration {
	return r.deadline.Sub(clock.Real())
}

// swarmOut runs the root's swarm.sh with args through the bridge's bounded form, stdin empty and
// stderr dropped, as the hook's swarm() runs it under within, and gives its stdout and whether it
// exited 0 before the deadline. A deadline already past starts nothing, and at the deadline the
// bridge kills swarm.sh with everything it started.
func (r *leadStopRun) swarmOut(args ...string) (string, bool) {
	ctx, cancel := context.WithDeadline(context.Background(), r.deadline)
	defer cancel()
	out := &bytes.Buffer{}
	sub := &call{
		stdin: bytes.NewReader(nil), stdout: out, stderr: io.Discard,
		frame: frame{home: r.root, project: r.project}, store: r.c.store,
	}
	if sub.bridgeWithin(ctx, out, args[0], args[1:]...) != 0 {
		return "", false
	}
	return out.String(), true
}

// boardDir is the hook's board(): the folder `swarm.sh config board_dir` names, once that is a folder.
// A read that gave one is kept, so it runs at most once; one that failed runs again when asked, as
// the hook's fresh_step clears board_dir on a failure.
func (r *leadStopRun) boardDir() (string, error) {
	if r.board != "" {
		return r.board, nil
	}
	out, ok := r.swarmOut(leadStopConfig, leadStopBoardKey)
	b := strings.TrimRight(out, "\n")
	if !ok {
		return "", errLeadStopBoard
	}
	if info, err := r.d.store.Stat(b); err != nil || !info.IsDir() {
		return "", errLeadStopBoard
	}
	r.board = b
	return b, nil
}

// boardNewer is Fresh's board check: a story or epic is newer than file.
func (r *leadStopRun) boardNewer(file string) (bool, error) {
	b, err := r.boardDir()
	if err != nil {
		return false, err
	}
	return leadstop.BoardNewer(r.d.store, b, file), nil
}

// herdrAgents is herdr's agent list, as the hook's live() reads it: from ${HERDR_BIN_PATH:-herdr}, only
// with HERDR_ENV 1, and under the deadline.
func (r *leadStopRun) herdrAgents() ([]byte, error) {
	if r.d.getenv(leadStopHerdrEnv) != leadStopHerdrOn {
		return nil, errLeadStopOutsideHerdr
	}
	bound := r.left()
	if bound <= 0 {
		return nil, errLeadStopDeadline
	}
	program := r.d.getenv(leadStopHerdrBinEnv)
	if program == "" {
		program = leadStopHerdrProgram
	}
	return r.d.herdr.AgentsFrom(program, bound)
}

// leadStopFields is the hook's `read -r step subject _ <<< "${line}"` under bash's default IFS: the
// line's first two words split at spaces and tabs, "" for a word that is missing.
func leadStopFields(line string) (step, subject string) {
	f := strings.FieldsFunc(line, func(r rune) bool { return r == ' ' || r == '\t' })
	if len(f) > 0 {
		step = f[0]
	}
	if len(f) > 1 {
		subject = f[1]
	}
	return step, subject
}
