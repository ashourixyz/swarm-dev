package main

// The wait entry, swarm.sh wait in every form, its --lead form in lead_wait.go, and
// _wait-conductor <name> <ms> [<report>], which bash's wait_conductor runs (codex-review's fallback waits in process, codex_review.go). Both run
// internal/waitagent: Command and Conductor, and under them Agent, Settle and HerdrWait, each Deps
// filled here from the frame, the stall and pane reads' wiring (stall_reads.go, pane_check.go) and the
// adapters. Every herdr, gh and git call keeps the bound bash's wait gave it: paneCheckBound for herdr
// (on top of herdr agent wait's own --timeout), stallReadsGHBound for gh and stallReadsGitBound for git.
// wait runs exec'd in swarm.sh's place, so a TERM, HUP or INT reaches it; its catch
// (signalsWaitCatch) kills the calls in flight, drops a wait --stall's claim and exits 128+N.

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/gh"
	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/herdr"
	"github.com/redscaresu/swarm-dev/internal/agentnames"
	"github.com/redscaresu/swarm-dev/internal/base"
	"github.com/redscaresu/swarm-dev/internal/bgtasks"
	"github.com/redscaresu/swarm-dev/internal/boardstate"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/drive"
	"github.com/redscaresu/swarm-dev/internal/events"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/herdrwait"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/longestchild"
	"github.com/redscaresu/swarm-dev/internal/paneagent"
	"github.com/redscaresu/swarm-dev/internal/panecheck"
	"github.com/redscaresu/swarm-dev/internal/prompt"
	"github.com/redscaresu/swarm-dev/internal/report"
	"github.com/redscaresu/swarm-dev/internal/screen"
	"github.com/redscaresu/swarm-dev/internal/sections"
	"github.com/redscaresu/swarm-dev/internal/sessions"
	"github.com/redscaresu/swarm-dev/internal/sessiontail"
	"github.com/redscaresu/swarm-dev/internal/stall"
	"github.com/redscaresu/swarm-dev/internal/testrun"
	"github.com/redscaresu/swarm-dev/internal/waitagent"
)

// waitClaudeBound bounds each claude agents --json the wait reads a session's state from, as
// freeNameWait bounds it for read_state: bash put no bound on it.
const waitClaudeBound = 30 * time.Second

// waitWakeFloorMs is the shortest slice the wait sleeps out on herdr: one shorter is a pass due at
// once, with no herdr call. Bash's settle never waited one, as its now_ms (a python3 start) took
// longer, so the slice had ended by the time it read the clock; the Go's clock would have it start a
// herdr agent wait for a millisecond, or not, by where the millisecond turned.
const waitWakeFloorMs = 10

// waitConductorArgs are _wait-conductor's least and most arguments: <name> <ms> [<report>].
const (
	waitConductorLeast = 2
	waitConductorMost  = 3
)

// The agents.tsv fields the wait reads by name, counted from 0 (awk's $2 and $4), and the harness of
// a builder whose commands are not traced.
const (
	waitRoleField    = 1
	waitHarnessField = 3
	waitAgentName    = 2
	waitCodex        = "codex"
)

// What the wait reads beside the frame: whether it runs in a herdr pane, the pane it runs from, herdr's
// socket, and where Claude Code keeps its session files.
const (
	waitHerdrEnv     = "HERDR_ENV"
	waitPaneEnv      = "HERDR_PANE_ID"
	waitSocketEnv    = "HERDR_SOCKET_PATH"
	waitConfigEnv    = "CLAUDE_CONFIG_DIR"
	waitHomeEnv      = "HOME"
	waitSessionsDir  = "/sessions"
	waitClaudeFolder = "/.claude"
	waitNoPane       = "-"
	waitReviews      = "/.swarm/reviews"
	waitIncident     = "incident"
	waitDone         = "done"
	waitIdle         = "idle"
)

// waitAsked is what a wait --stall says of a builder that stopped on a question, after its name.
const waitAsked = ": its turn ended on a question, though its session still reads busy; read its last message"

// waitNoTarget is own_target's die, without its "swarm: ".
const waitNoTarget = ": no agent this project started holds this name now: it has exited or its pane was closed, or another project holds the name, which is never addressed"

// waitNoChild is longest_child's line when the binary's read gives none.
const waitNoChild = "longest-running: none named (its processes could not be read)"

func init() {
	register("wait", entry{needsFrame: true, run: waitRun})
	register("_wait-conductor", entry{needsFrame: true, run: waitConductorRun})
}

// waitRun is `wait [--stall] [--idle] [--past <sha>] <name> [timeout-ms] | --until-report <name>`:
// waitagent's Command. A refusal dies with its line and exit 1, outside a herdr pane with
// require_herdr's; otherwise the wait's stdout and stderr lines, and its exit code.
// An argv that starts with --lead is the --lead form's (lead_wait.go), which runs under its own signals
// and exit lines, and so is one with --lead elsewhere, which runs here under the --lead form's exit lines.
func waitRun(c *call) int {
	if code, ok := leadWaitArgv(c); ok {
		return code
	}
	return waitOther(c, os.Exit)
}

// waitOther is waitRun's every form but --lead's, with exit ending the run on a signal.
func waitOther(c *call, exit func(int)) int {
	return waitCaught(c, "wait", exit, func(w *waitWire) int {
		o, err := waitagent.Command(c.args, c.frame.env[waitHerdrEnv], w.commandDeps())
		switch {
		case errors.Is(err, waitagent.ErrCommandOutsideHerdr):
			return c.die(1, tellNoHerdr)
		case err != nil:
			return c.die(1, err.Error())
		}
		w.print(o.Out, o.Err)
		return o.Code
	})
}

// waitConductorRun is `_wait-conductor <name> <ms> [<report>]`, bash's wait_conductor, which
// codex_fallback ran: waitagent's Conductor on <name> for <ms>, with <report> as the file that settles it
// (else the conductor's own report). It prints the state it ended on and exits with its code. Other
// arguments exit exitUsage with one line.
func waitConductorRun(c *call) int {
	n := len(c.args)
	if n < waitConductorLeast || n > waitConductorMost {
		return c.die(exitUsage, "_wait-conductor takes <name> <ms> [<report>], and was given "+strconv.Itoa(n)+" argument(s)")
	}
	ms, err := strconv.Atoi(c.args[1])
	if err != nil || ms < 0 {
		return c.die(exitUsage, "_wait-conductor: <ms> is "+strconv.Quote(c.args[1])+", not a whole number of milliseconds")
	}
	report := ""
	if n == waitConductorMost {
		report = c.args[2]
	}
	return waitCaught(c, "_wait-conductor", os.Exit, func(w *waitWire) int {
		r := waitagent.Conductor(c.args[0], ms, report, false, w.conductorDeps())
		w.print(r.Out, "")
		return r.Code
	})
}

// waitWire is one wait's wiring: the frame's reads, the adapters under its signal catch, and what one
// part of the wait hands another.
type waitWire struct {
	c       *call
	env     waitEnv
	state   string // STATE_DIR
	minutes int    // stall_minutes
	runner  herdr.Runner
	host    iface.CodeHost
	repo    git.Repo
	panes   panecheck.Deps
	stalled stall.Stalled
	log     *events.Appender
	past    waitagent.PastTarget // what --past set; its Sha is empty on any other wait
	mu      sync.Mutex
	release func() // drops the wait --stall's claim; nil while it holds none
}

// waitCaught runs run under the wait's signal catch, its reads filled first: a frame they cannot read
// exits exitUsage with one line naming the entry. The claim run took is dropped on the way out, and on
// a signal, which then ends the run through exit with 128+N.
func waitCaught(c *call, name string, exit func(int), run func(*waitWire) int) int {
	w := &waitWire{c: c}
	ctx, stop := signalsWaitCatch(c.readCtx(), w.unclaim, exit)
	defer stop()
	c.ctx = ctx
	if err := w.fill(ctx); err != nil {
		return c.die(exitUsage, name+": "+err.Error())
	}
	defer w.unclaim()
	return run(w)
}

// fill reads the frame and makes the adapters, each run ended by ctx.
func (w *waitWire) fill(ctx context.Context) error {
	c := w.c
	env, err := waitEnvRead(c.frame.env)
	if err != nil {
		return err
	}
	state, err := c.frame.stateDir()
	if err != nil {
		return err
	}
	w.env, w.state = env, state
	w.runner = herdr.Runner{Group: true, Ctx: ctx}
	w.host = waitHost{host: gh.Host{Group: true}, stop: ctx}
	w.repo = git.Repo{Group: true, Stop: ctx}
	if w.panes, err = paneCheckDeps(c, os.LookupEnv); err != nil {
		return err
	}
	if w.stalled, err = stallReadsDeps(c, stallReadsIO{herdr: w.runner, host: w.host, repo: w.repo, now: clock.Real}); err != nil {
		return err
	}
	w.minutes = w.stalled.StallMinutes
	w.log = events.New(c.store, c.frame.project, c.frame.home, c.stderr)
	return nil
}

// print writes the wait's stdout and stderr; a stream that fails cannot change the exit code.
func (w *waitWire) print(out, errOut string) {
	_, _ = io.WriteString(w.c.stdout, out)
	_, _ = io.WriteString(w.c.stderr, errOut)
}

// unclaim drops the claim, once: the wait's own way out and its signal catch both call it.
func (w *waitWire) unclaim() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.release != nil {
		w.release()
		w.release = nil
	}
}

// commandDeps is Command's Deps: Conductor's, past_target and the role agents.tsv records.
func (w *waitWire) commandDeps() waitagent.CommandDeps {
	c := w.c
	return waitagent.CommandDeps{
		ConductorDeps: w.conductorDeps(),
		Past: func(slug, sha, name string) error {
			t, err := waitagent.Target(slug, sha, name, w.pastDeps())
			w.past = t
			return err
		},
		Role:    func(name string) string { return w.agentsField(name, waitRoleField) },
		Reviews: c.frame.project + waitReviews,
	}
}

// conductorDeps is Conductor's Deps, its wait_agent Agent.
func (w *waitWire) conductorDeps() waitagent.ConductorDeps {
	c := w.c
	return waitagent.ConductorDeps{
		Agent: w.agent,
		Report: func(name string) string {
			return boardstate.ConductorReport(c.frame.project, func(n string) string { return conductorEpic(c, n) }, name)
		},
		Exists:      c.store.IsFile,
		TurnStopped: func(name string) bool { _, ok := w.turnStopped(name); return ok },
		Now:         clock.Real,
		Sleep:       clock.Sleep,
		Poll:        w.env.poll,
		SliceMs:     w.env.sliceMs,
	}
}

// pastDeps is past_target's and past_pushed's reads.
func (w *waitWire) pastDeps() waitagent.PastDeps {
	c := w.c
	agents, _ := c.store.ReadFile(c.frame.agentsLog) // one that cannot be read holds no line, as awk's 2>/dev/null
	fm := frontmatter.Reader{Store: c.store, Board: c.frame.board, ProjectDir: c.frame.project}
	return waitagent.PastDeps{
		Board: c.frame.board, Agents: string(agents), IsFile: c.store.IsFile,
		StoryRepo: func(file string) string { return stallReadsField(fm, file, stallReadsRepoKey) },
		RepoDir: func(name string) (string, error) {
			return base.RepoDir(c.store, c.frame.project, c.frame.setting(reposDirKey), name)
		},
		WorktreeFor: boardstate.WorktreeFor,
		IsDir: func(path string) bool {
			fi, err := c.store.Stat(path)
			return err == nil && fi.IsDir()
		},
		Repo: w.repo, GitBound: stallReadsGitBound, Host: w.host, Now: clock.Real,
	}
}

// agentsField is field i of the newest agents.tsv line for name, "" with none.
func (w *waitWire) agentsField(name string, i int) string {
	data, _ := w.c.store.ReadFile(w.c.frame.agentsLog)
	v := ""
	for line := range strings.Lines(string(data)) {
		f := strings.Split(strings.TrimSuffix(line, "\n"), "\t")
		if len(f) > waitAgentName && f[waitAgentName] == name {
			v = ""
			if i < len(f) {
				v = f[i]
			}
		}
	}
	return v
}

// agent is wait_agent: waitagent's Agent for cw, what it printed and its exit code.
func (w *waitWire) agent(cw waitagent.CommandWait) waitagent.CommandResult {
	var out bytes.Buffer
	code := waitagent.Agent(w.agentDeps(cw, &out), cw.Name, int64(cw.Timeout), cw.Stall)
	return waitagent.CommandResult{Out: out.String(), Code: code}
}

// agentDeps is Agent's Deps for one wait_agent run, its stdout to out.
func (w *waitWire) agentDeps(cw waitagent.CommandWait, out io.Writer) waitagent.AgentDeps {
	c := w.c
	settle := w.settleDeps(cw)
	return waitagent.AgentDeps{
		Out: out, Err: c.stderr,
		NowMs: waitNowMs, Sleep: waitSleep, Began: w.env.started, Slice: cw.Slice,
		StallPollMs: w.env.stallPollMs, Goal: c.frame.setting("goal"),
		Target: w.target, Claim: w.claim,
		StoryOf:      func(name string) string { return stall.StoryFor(name, w.rows()) },
		Settle:       settle.Settle,
		Ends:         w.ends,
		LongestChild: w.longestChild,
		Incident:     w.incident,
		LadderStep:   w.ladderStep,
		ReadState:    w.readState,
		Activity:     func(name, target string, began int64) string { return w.stall().Activity(name, target, began) },
		UsageState:   w.usageState,
		SendKeys: func(target, keys string) bool {
			r := w.runner.SendKeys(target, keys, paneCheckBound)
			return r.Err == nil && r.Exit == 0
		},
		UsageEvent: func(name string) {
			waitagent.UsageEvent(w.events(), name, w.event)
		},
		LoginIncident: func(name string) {
			waitagent.LoginIncident(w.events(), name, drive.BacklogConductor(c.frame.project), func(n, line string) {
				w.incident(n, line, "", nil)
			})
		},
		ModelStuck:   waitagent.ModelStuck,
		LoginExpired: w.loginExpired,
		PaneCheck: func(name, target string) (string, string) {
			p := w.paneCheck(waitagent.AgentSettle{Name: name, Target: target}, waitagent.SettleWake{})
			return p.Kind, p.Line
		},
		PaneSum:      func(target string) string { return screen.Sum(w.paneText(target)) },
		IsBuilder:    w.isBuilder,
		SessionState: w.sessionState,
		Deliver: func(name, target, text string) bool {
			return prompt.DeliverOnce(w.runner, name, target, text) == nil
		},
		Event:       w.event,
		NudgeReason: w.nudgeReason,
		Prompt: func(target, msg string) bool {
			r := w.runner.AgentPrompt(target, msg, 0)
			return r.Err == nil && r.Exit == 0
		},
	}
}

// settleDeps is settle's Deps for cw: turn_stopped on a conductor's wait --idle and on any other agent's
// plain wait, turn_idle on a builder's wait --idle, turnAsked on a wait --stall with no --idle, past_pushed on a wait --past, and wake_action_floor's hold of a conductor's busy end.
func (w *waitWire) settleDeps(cw waitagent.CommandWait) waitagent.SettleDeps {
	d := waitagent.SettleDeps{
		Err: w.c.stderr, NowMs: waitNowMs, Sleep: waitSleep, StallPollMs: w.env.stallPollMs,
		Session: w.sessionState,
		Herdr: func(s waitagent.AgentSettle) waitagent.HerdrResult {
			return w.herdrDeps(s).HerdrWait(s.Target, time.Duration(s.Timeout)*time.Millisecond)
		},
		Ends: func(s waitagent.AgentSettle) (string, bool) { return w.ends(s.Name, s.Target, s.Story) },
		Wake: func(s waitagent.AgentSettle, ms, deadline int64) (waitagent.SettleWake, bool) {
			return w.wake(s, ms, deadline, cw.Idle)
		},
		AgentWait: func(target string, ms int64) (string, error) {
			_, stderr, err := w.agentWait(target, ms)
			return stderr, err
		},
		UsageState: w.usageState,
		PaneCheck:  w.paneCheck,
		Stalled:    func(s waitagent.AgentSettle) (string, bool) { return w.agentStalled(s.Name, s.Since, s.Target) },
		PaneQuiet:  func(s waitagent.AgentSettle, at int64) (string, bool) { return w.paneQuiet(s.Name, s.Target, at) },
	}
	if w.past.Sha != "" {
		d.Pushed = func(endMs int64) (string, bool) { return w.pushed(time.UnixMilli(endMs)) }
	}
	if cw.Stopped {
		d.Stopped = w.turnStopped
	}
	switch {
	case cw.Idle:
		d.Idle = w.turnIdle
	case cw.Stall:
		d.Idle = w.turnAsked
	}
	d.Floor, d.Conductor, d.Hold, d.Held = wakeFloor(w.c), w.conductorCaller, w.busyHold, w.busyHeld
	return d
}

// conductorCaller is the cut name of the conductor whose pane (HERDR_PANE_ID) runs this wait, by exact
// record (paneagent's Name), or "" for any other wait: the lead's, a review agent's or one run by hand.
func (w *waitWire) conductorCaller() string {
	c := w.c
	list := func() []byte {
		data, _ := w.runner.Agents(paneCheckBound) // a list that cannot be read holds no conductor
		return data
	}
	full := redScanPane(c, c.frame.env[waitPaneEnv], report.AgentName).Name(paneagent.Conduct, list)
	if full == "" {
		return ""
	}
	return report.AgentName(full)
}

// busyHold is wake_action_floor's hold of a conductor's wait that reached its deadline busy, ran seconds
// in: wakeDelay's seconds for a wait:busy wake, rounded, and 0 when the clock cannot be read.
func (w *waitWire) busyHold(ran int64) int64 {
	delay, err := wakeDelay(w.c, sections.WaitBusy, float64(ran))
	if err != nil {
		return 0
	}
	return int64(math.Round(delay))
}

// busyHeld logs a busy hold that ran out, as the watch logs its hold (heldLogged): wake-held for the
// conductor, with reason=wait:busy and the seconds held.
func (w *waitWire) busyHeld(conductor string, secs int64) {
	_ = w.log.Append(clock.Real(), watchHeld, conductor, watchHeldOK, "reason="+sections.WaitBusy, "seconds="+strconv.FormatInt(secs, 10))
}

// herdrDeps is herdr_wait's Deps for s: with s.Since the stall's checks, on a wait --past the push.
func (w *waitWire) herdrDeps(s waitagent.AgentSettle) waitagent.HerdrDeps {
	var at int64 // pane_check's pane_at, for pane_quiet
	d := waitagent.HerdrDeps{
		Stream: w.stream,
		AgentWait: func(target string, dur time.Duration) ([]byte, string, error) {
			return w.agentWait(target, int64(dur/time.Millisecond))
		},
		PaneCheck: func() { at = w.paneCheck(s, waitagent.SettleWake{}).At },
		PaneQuiet: func() (string, bool) { return w.paneQuiet(s.Name, s.Target, at) },
		Now:       clock.Real,
		Poll:      time.Duration(w.env.stallPollMs) * time.Millisecond,
	}
	if s.Since != 0 {
		d.WaitEnds = func() (string, bool) { return w.ends(s.Name, s.Target, s.Story) }
		d.Stalled = func() (string, bool) { return w.agentStalled(s.Name, s.Since, s.Target) }
	}
	if w.past.Sha != "" {
		d.Pushed = w.pushed
	}
	return d
}

// target is own_target: the pane of this project's agent called name; false, the die said on stderr,
// when none holds the name.
func (w *waitWire) target(name string) (string, bool) {
	if pane := w.field(name, agentnames.FieldPane); pane != "" {
		return pane, true
	}
	_, _ = fmt.Fprintln(w.c.stderr, "swarm: "+name+waitNoTarget)
	return "", false
}

// field is agent_field <name> <field>: of this project's agent called name, in herdr's list read now;
// "" for none, or a list that cannot be read.
func (w *waitWire) field(name, field string) string {
	list, _ := w.runner.Agents(paneCheckBound)
	v, _ := agentnames.Field(list, agentnames.OwnPanes(w.c.store, w.state), agentnames.Query{Name: name, Field: field})
	return v
}

// claim is wait_claim: this run the one wait --stall on name from its pane, its release kept for the
// way out; the `already waiting:` line and true when another holds it. A claim it cannot make is said
// on stderr, and the wait runs unclaimed.
func (w *waitWire) claim(name string) (string, bool) {
	c := w.c
	caller := c.frame.env[waitPaneEnv]
	if caller == "" {
		caller = waitNoPane
	}
	cl := stall.WaitEndsClaimer{Store: c.store, Dir: c.frame.project + waitEndsDir, Caller: caller, Pid: os.Getpid(), Now: clock.Real()}
	held, err := cl.Claim(name)
	switch {
	case err != nil:
		_, _ = io.WriteString(c.stderr, "swarm: wait --stall on "+name+" runs unclaimed: "+err.Error()+"\n")
	case held != 0:
		return stall.WaitEndsHeldLine(name, held), true
	default:
		w.mu.Lock()
		w.release = func() { _ = cl.Release(name) } // one it cannot remove is the next claim's to take over
		w.mu.Unlock()
	}
	return "", false
}

// ends is wait_ends: the line a wait --stall ends on, false while it waits on.
func (w *waitWire) ends(name, target, story string) (string, bool) {
	c := w.c
	line := waitEndsLine(c, w.runner, name, target, story, c.frame.agentsLog, c.frame.claudeProjects)
	return line, line != ""
}

// longestChild is longest_child: what a builder's foreground Bash call runs, or why none is named.
func (w *waitWire) longestChild(name, target string) string {
	c := w.c
	if w.agentsField(name, waitHarnessField) == waitCodex {
		return "longest-running: none named (a codex builder)"
	}
	last := ""
	if t, ok := sessionNewest(c, c.frame.agentsLog, name, c.frame.claudeProjects); ok {
		last = strconv.FormatInt(t, 10)
	}
	line, err := longestchild.Line(w.runner, w.runner.ProcessInfo(target, paneCheckBound).Stdout, last, clock.Real)
	if err != nil || line == "" {
		if err != nil {
			_, _ = fmt.Fprintln(c.stderr, "swarm: _longest-child: "+err.Error())
		}
		return waitNoChild
	}
	return line
}

// incident is record_incident: an incident line on name, with agent_fields' slug= and role= (story
// the slug when the caller knows it) and fields after them. A line that cannot be written holds no wait.
func (w *waitWire) incident(name, line, story string, fields []string) {
	f := append(strings.Fields(w.panes.Fields.Fields(name, story, false)), fields...)
	_ = w.log.Append(clock.Real(), waitIncident, name, line, f...)
}

// event is record_event <kind> <name>: an ok line, never failing the wait.
func (w *waitWire) event(kind, name string) { _ = w.log.Append(clock.Real(), kind, name, "") }

// events is events.tsv's text, empty when it cannot be read.
func (w *waitWire) events() string {
	data, _ := w.c.store.ReadFile(w.c.frame.eventsLog)
	return string(data)
}

// ladderStep is ladder_step <story> <trigger> in process, through newLadderStep as close, tell and the
// red scan run it, with the stall's reads in waitEnvStallReads for the _step-up it starts: that step-up's
// stdout and the exit code. With escalate_ladder empty nothing is due and nothing starts; nor for no
// story, which no step-up builds.
func (w *waitWire) ladderStep(story, trigger string, reads []string) (string, int) {
	if story == "" {
		return "", 1
	}
	var out bytes.Buffer
	b := w.c.bridgeWith(bridgeVars{set: []string{waitEnvReads(reads)}})
	b.stdout = &out
	step, err := newLadderStep(b)
	if err != nil {
		_, _ = fmt.Fprintln(w.c.stderr, "swarm: _ladder-step: "+err.Error())
		return "", 1
	}
	code := step(story, trigger, "")
	return strings.TrimRight(out.String(), "\n"), code
}

// readState is read_state: agentnames' ReadState, unknown when the frame lacks its paths.
func (w *waitWire) readState(name string) string {
	d, err := freeNameDeps(w.c)
	if err != nil {
		return "unknown"
	}
	return agentnames.ReadState(d, name)
}

// paneText is pane_text: the pane's recent text, empty when herdr cannot read it within its bound.
func (w *waitWire) paneText(target string) string {
	text, _, _ := w.runner.ReadPane(target, paneCheckBound)
	return text
}

// usageState is usage_state: `dialog <option>` or `waiting` when the pane is on Claude Code's usage
// limit, false when not.
func (w *waitWire) usageState(target string) (string, bool) {
	kind, option := screen.UsageLimit(w.paneText(target))
	if kind == "" {
		return "", false
	}
	if option != "" {
		kind += " " + option
	}
	return kind, true
}

// loginExpired is login_expired: name's session stopped on an expired login. A log it cannot read
// through is said on stderr, and is not expired.
func (w *waitWire) loginExpired(name string) bool {
	c := w.c
	s := sessions.Sessions{Store: c.store, Projects: c.frame.claudeProjects}
	expired, err := s.LoginExpired(s.SessionID(c.frame.agentsLog, name))
	if err != nil {
		_, _ = fmt.Fprintln(c.stderr, "swarm: _login-expired: "+err.Error())
		return false
	}
	return expired
}

// paneCheck is pane_check: panecheck's Check of s's pane, past s.ResumedSum, with the wake's clock for
// it, and waitEnvStarted's time as that of a pane with no record yet.
func (w *waitWire) paneCheck(s waitagent.AgentSettle, k waitagent.SettleWake) waitagent.SettlePane {
	seen, _ := strconv.ParseInt(k.Seen, 10, 64) // the loop prints epoch seconds, or nothing
	p := w.panes.Check(panecheck.Read{Name: s.Name, Target: s.Target, ResumedSum: s.ResumedSum, Started: w.env.started, Seen: seen, SeenSum: k.Sum})
	return waitagent.SettlePane{Kind: p.Kind, Line: p.Line, At: p.At}
}

// paneQuiet is pane_quiet after pane_check's at: `stuck: no output ...` when the pane has shown nothing
// new for stall_minutes and the agent runs neither a background task nor a test suite.
func (w *waitWire) paneQuiet(name, target string, at int64) (string, bool) {
	q := panecheck.QuietDeps{Now: clock.Real, StallMinutes: w.minutes, Background: w.background, Testing: w.testing}
	return q.Quiet(name, target, at)
}

// background is bg_running: name's session waits on a background task whose process runs, launched
// under TEST_RUN_STALLS times stall_minutes ago, or a swarm.sh wait at any age.
func (w *waitWire) background(name string) bool {
	tasks, err := bgtasks.Scan(w.stalled.Session(name))
	if err != nil {
		return false
	}
	running, err := tasks.Running(strconv.Itoa(w.minutes), "", float64(clock.Real().UnixNano())/float64(time.Second), w.runner)
	return err == nil && running
}

// testing is test_running: a test suite runs under pane target's shell, at any age.
func (w *waitWire) testing(target string) bool {
	return testrun.Running(w.runner.ProcessInfo(target, paneCheckBound).Stdout, w.runner)
}

// rows is the board's story rows, read now: a wait runs for hours, and each bash read of them ran fresh.
func (w *waitWire) rows() [][]string { return stallReadsRows(w.c, w.panes.Fields.Max) }

// stall is the stall reads over the story rows read now.
func (w *waitWire) stall() stall.Stalled {
	s := w.stalled
	s.Stories = w.rows()
	return s
}

// agentStalled is agent_stalled, then stalled_state: the state a stalled builder ends the wait on.
func (w *waitWire) agentStalled(name string, since int64, target string) (string, bool) {
	out, ok := w.stall().AgentStalled(name, strconv.FormatInt(since, 10), target)
	if !ok {
		return "", false
	}
	return stall.StalledState(out), true
}

// isBuilder is is_builder: the role on name's newest agents.tsv line is a building one.
func (w *waitWire) isBuilder(name string) bool {
	data, _ := w.c.store.ReadFile(w.c.frame.agentsLog)
	return waitagent.IsBuilder(string(data), name, w.c.frame.builderRoles)
}

// sessionState is session_state: Claude Code's state for name's session (busy, idle, waiting[:
// <why>], unknown or gone), over one claude agents --json, or herdr when no session is recorded. A
// listing that cannot be read is unknown.
func (w *waitWire) sessionState(name string) string {
	c := w.c
	// In a process group of its own, which the bound and the signal catch kill whole.
	r := w.runner.ClaudeAgentsWithin(waitClaudeBound)
	listing := ""
	if r.Err == nil && r.Exit == 0 {
		listing = r.Stdout
	}
	st, ok := sessions.SessionState(sessions.Sessions{Store: c.store}.SessionID(c.frame.agentsLog, name), listing)
	switch {
	case !ok:
		return sessionHerdr
	case st.Status == "":
		return sessions.StateUnknown
	case st.Why != "":
		return st.Status + ": " + st.Why
	}
	return st.Status
}

// nudgeReason is nudge_reason: why an idle builder is nudged, false when it is not.
func (w *waitWire) nudgeReason(name string) (string, bool) {
	c := w.c
	fm := frontmatter.Reader{Store: c.store, Board: c.frame.board, ProjectDir: c.frame.project}
	return waitagent.NudgeReason(name, waitagent.RulesNudgeDeps{
		Stories: w.rows(), Board: c.frame.board,
		FM: func(file, key string) string { return stallReadsField(fm, file, key) },
		RepoDir: func(repo string) (string, error) {
			return base.RepoDir(c.store, c.frame.project, c.frame.setting(reposDirKey), repo)
		},
		Repo: w.repo, GitBound: stallReadsGitBound, Host: w.host, GhBound: stallReadsGHBound,
	})
}

// turnStopped is turn_stopped: herdr's done or idle for name, and true, once its session's log shows
// its turn over with nothing live to wake it.
func (w *waitWire) turnStopped(name string) (string, bool) {
	st := w.field(name, agentnames.FieldStatus)
	if st != waitDone && st != waitIdle {
		return "", false
	}
	s := sessions.Sessions{Store: w.c.store, Projects: w.c.frame.claudeProjects}
	lines, ok := s.Log(s.SessionID(w.c.frame.agentsLog, name))
	if !ok {
		return "", false
	}
	stopped, err := bgtasks.Stopped(lines, st, w.runner)
	if err != nil {
		_, _ = fmt.Fprintln(w.c.stderr, "swarm: _turn-stopped: "+err.Error())
		return "", false
	}
	return st, stopped
}

// turnIdle is turn_idle: name's session log ends on a reply that ended its turn, or herdr reads it done
// or idle with only swarm.sh waits live (tell's between, as between_turns).
func (w *waitWire) turnIdle(name string) bool {
	tw := &tellWire{c: w.c, state: w.state, runner: w.runner}
	r := tw.reads(nil, "")
	if sid := r.Session(name); sid != "" && r.Ended(sid) {
		return true
	}
	return tw.between(nil, "", name, "", false)
}

// turnAsked says name's turn ended on a question (sessiontail.Asked over its session's log), and names
// it on stderr. A background shell keeps such a session busy, so nothing else ends a wait --stall on it.
func (w *waitWire) turnAsked(name string) bool {
	c := w.c
	id := sessions.Sessions{Store: c.store}.SessionID(c.frame.agentsLog, name)
	path := report.Logs{Store: c.store}.SessionLog(c.frame.claudeProjects, id, "")
	if path == "" || !sessiontail.Asked(c.store, path) {
		return false
	}
	_, _ = fmt.Fprintln(c.stderr, "swarm: "+name+waitAsked)
	return true
}

// wake is poll_loop: the binary's quiet slices on herdr's event stream for ms, none past deadline,
// true when a pass is due; idle on a builder's wait --idle. With no socket, on a wait --past, or a
// stream that fails, false, with how long herdr agent wait is to wait in its place. A slice under
// waitWakeFloorMs is a pass due at once.
func (w *waitWire) wake(s waitagent.AgentSettle, ms, deadline int64, idle bool) (waitagent.SettleWake, bool) {
	c := w.c
	if ms < waitWakeFloorMs {
		return waitagent.SettleWake{}, true
	}
	socket := c.frame.env[waitSocketEnv]
	if w.past.Sha != "" || !w.isSocket(socket) {
		return waitagent.SettleWake{Wait: ms}, false
	}
	ask := pollLoopAsk{name: s.Name, log: c.frame.agentsLog, projects: c.frame.claudeProjects, sessions: w.sessionsDir(),
		stallMinutes: w.minutes, slug: s.Story, idle: idle}
	if s.Since != 0 {
		ask.since = strconv.FormatInt(s.Since, 10)
	}
	loop := herdrwait.PollLoop{
		Runner: w.runner, Store: c.store, Socket: socket, Pane: s.Target,
		Slice: time.Duration(w.env.stallPollMs) * time.Millisecond, Deadline: time.UnixMilli(deadline), Watch: pollLoopWatch(c, ask),
	}
	end, err := loop.Run(time.Duration(ms) * time.Millisecond)
	k := waitagent.SettleWake{Sum: end.Sum}
	if !end.Seen.IsZero() {
		k.Seen = strconv.FormatInt(end.Seen.Unix(), 10)
	}
	if err != nil {
		k.Wait = end.Left
		return k, false
	}
	return k, true
}

// isSocket is [[ -S <path> ]].
func (w *waitWire) isSocket(path string) bool {
	if path == "" {
		return false
	}
	fi, err := w.c.store.Stat(path)
	return err == nil && fi.Mode()&fs.ModeSocket != 0
}

// sessionsDir is Claude Code's folder of live session files, ${CLAUDE_CONFIG_DIR:-$HOME/.claude}/sessions.
func (w *waitWire) sessionsDir() string {
	dir := w.c.frame.env[waitConfigEnv]
	if dir == "" {
		dir = w.c.frame.env[waitHomeEnv] + waitClaudeFolder
	}
	return dir + waitSessionsDir
}

// stream is herdr_events: herdr's event stream for target for d: idle, blocked, done or gone; "" at the
// timeout; an error, with what is left of d, on any other failure, no socket included.
func (w *waitWire) stream(target string, d time.Duration) (string, time.Duration, error) {
	socket := w.c.frame.env[waitSocketEnv]
	if !w.isSocket(socket) {
		return "", 0, errors.New("herdr has no event stream at " + strconv.Quote(socket))
	}
	deadline := clock.Real().Add(d)
	word, err := herdrwait.Wait(w.runner, socket, target, deadline)
	if err != nil {
		return "", time.Duration(herdrwait.MillisLeft(deadline)) * time.Millisecond, err
	}
	return word, 0, nil
}

// agentWait is herdr agent wait <target> --timeout <ms>, cut paneCheckBound past its own timeout: its
// stdout, its stderr, and an error when it failed or was cut.
func (w *waitWire) agentWait(target string, ms int64) ([]byte, string, error) {
	bound := time.Duration((ms+999)/1000)*time.Second + paneCheckBound
	r := w.runner.AgentWait(target, int(ms), bound)
	err := r.Err
	if err == nil && r.Exit != 0 {
		err = fmt.Errorf("herdr agent wait exited %d", r.Exit)
	}
	return []byte(r.Stdout), r.Stderr, err
}

// pushed is past_pushed with the wait's end.
func (w *waitWire) pushed(end time.Time) (string, bool) {
	return waitagent.Pushed(w.past, end, w.pastDeps())
}

// waitNowMs is now_ms.
func waitNowMs() int64 { return clock.Real().UnixMilli() }

// waitSleep is sleep_ms: that long, unscaled; nothing for zero or less.
func waitSleep(ms int64) {
	if ms > 0 {
		clock.Sleep(time.Duration(ms) * time.Millisecond)
	}
}

// waitHost is gh under the wait's signal catch: a run ends at its own context's end, or the catch's.
type waitHost struct {
	host iface.CodeHost
	stop context.Context
}

// Run is host's Run, its context ended by the catch's too.
func (h waitHost) Run(ctx context.Context, args ...string) iface.GhResult {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	defer context.AfterFunc(h.stop, cancel)()
	return h.host.Run(ctx, args...)
}
