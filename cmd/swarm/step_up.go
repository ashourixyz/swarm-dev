package main

// This file wires internal/stepup's StepUp and Resume, with internal/rung's Start as the rung they
// start, to the frame and the adapters: runStepUp is `step-up <slug> <trigger> [findings]` and
// `step-up --resume <slug>`, and runStepUpAuto is `_step-up`, ladder_step's form, whose failure
// partway exits STEP_UP_PARTWAY. The steps the story entry shares (trust, the /goal's preflight and
// send, env:, the base and the builder's brief) run through its storyWire (story.go). Both entries
// register here, beside their markers bin/ported/step-up and bin/ported/_step-up, with newStepUpNote
// (step_up_note.go) as their note.

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/gh"
	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/herdr"
	"github.com/redscaresu/swarm-dev/internal/agentnames"
	"github.com/redscaresu/swarm-dev/internal/boardlock"
	"github.com/redscaresu/swarm-dev/internal/boardstate"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/closeagent"
	"github.com/redscaresu/swarm-dev/internal/dirlock"
	"github.com/redscaresu/swarm-dev/internal/events"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/ladder"
	"github.com/redscaresu/swarm-dev/internal/policy"
	"github.com/redscaresu/swarm-dev/internal/prompt"
	"github.com/redscaresu/swarm-dev/internal/rung"
	"github.com/redscaresu/swarm-dev/internal/start"
	"github.com/redscaresu/swarm-dev/internal/stepup"
)

const (
	stepUpEntry      = "step-up"
	stepUpAutoEntry  = "_step-up"
	stepUpResumeFlag = "--resume"
	// stepUpReadsVar is the stalled reads wait_agent hands a _step-up through ladder_step. It is read
	// once, from the frame, and passed to nothing the run starts, as step_up unset it: SWARM_* reaches
	// every agent, so the rung must not get it.
	stepUpReadsVar = "SWARM_STALL_READS"
	// stepUpStallReads is the bridge's arm that runs stall_reads <name> <pane> (bin/swarm.sh).
	stepUpStallReads  = "_stall-reads"
	stepUpFindingsKey = "step_up_findings"
	stepUpLadderKey   = "escalate_ladder"
	stepUpBriefs      = "/.swarm/briefs"
	stepUpFailedEvent = "step-up:failed"
	stepUpRanEvent    = "escalate"
	// stepUpSaid starts a die's line on stderr, as bash's die does.
	stepUpSaid = "swarm: "
	// stepUpGitBound and stepUpHerdrBound bound the git and herdr reads step_up and start_rung ran bare.
	stepUpGitBound   = 30 * time.Second
	stepUpHerdrBound = 30 * time.Second
	// stepUpStopGrace is how long a close that did not close waits for a stop to land before it is read
	// as the pane kept, a refusal. ponytail: a fixed grace; a stop that lands later reads as a refusal, as
	// one that comes after bash's close_end did.
	stepUpStopGrace = time.Second
	// stepUpLateUsage is stepUpLate's exit for a frame it cannot use: 2 is rung.Late's unsure, which
	// the rung reads as a pane to keep.
	stepUpLateUsage = 3
)

func init() {
	// step-up is logged, so main runs it through binary_run in its background subshell. _step-up, ladder_step's,
	// is read-only, and dispatch execs it in swarm.sh's place (bin/swarm.sh), so a signal to its group ends
	// the binary alone and its STEP_UP_PARTWAY exit is swarm.sh's.
	register(stepUpEntry, entry{needsFrame: true, run: func(c *call) int { return runStepUp(c, newStepUpNote) }})
	register(stepUpAutoEntry, entry{needsFrame: true, run: func(c *call) int { return runStepUpAuto(c, newStepUpNote) }})
}

// stepUpNoter is the failed step-up's note to the story's conductor (newStepUpNote), which the entries pass in.
type stepUpNoter func(c *call) (stepup.NoteDeps, error)

// stepUpWire is one step-up's run: the call, whose ctx is the stop's, the story entry's steps over the
// same story, and what step_up's shell kept as it went: STEP_SRC, STEP_PR, PREFLIGHT_GOAL,
// STEP_UP_LOGGED and STEP_UP_WHY, and the status Failed gave.
type stepUpWire struct {
	c          *call
	note       stepUpNoter
	auto       bool
	partway    int
	slug       string
	entry      string
	holder     string   // CALL_LINE: the command and its arguments
	environ    []string // swarm.sh's environment for the rung: less stepUpReadsVar and stateCallLineVar
	story      storyWire
	log        *events.Appender
	pr, goal   string
	logged     bool
	loggedWhy  string
	failedCode int
	failedRan  bool
	ran        bool // the rung logged its escalate line: start_rung's trap - EXIT
}

// runStepUp is the step-up entry: `step-up <slug> <trigger> [findings]`, or `step-up --resume <slug>`.
func runStepUp(c *call, note stepUpNoter) int { return stepUpRun(c, note, false) }

// runStepUpAuto is the _step-up entry, ladder_step's: as step-up, but a failure once the old builder
// is closed says so on stdout and exits STEP_UP_PARTWAY.
func runStepUpAuto(c *call, note stepUpNoter) int { return stepUpRun(c, note, true) }

// stepUpRun is require_herdr's die, then the step-up or the resume under stopContext: a TERM, HUP or
// INT ends it through Failed with 128 plus the signal's number, and every bridged call and herdr read
// runs under that context, so the stop kills it. A frame it cannot read exits exitUsage.
func stepUpRun(c *call, note stepUpNoter, auto bool) int {
	if c.frame.env[agentHerdrEnv] != "1" {
		return c.die(1, tellNoHerdr)
	}
	w, err := newStepUpWire(c, note, auto)
	if err != nil {
		return c.die(exitUsage, w.entry+": "+err.Error())
	}
	ctx, release := stopContext(c.readCtx())
	defer release()
	run := *c
	run.ctx, run.bridgeUnset = ctx, append(slices.Clone(c.bridgeUnset), stepUpReadsVar)
	w.c, w.story.c = &run, &run
	if len(c.args) > 0 && c.args[0] == stepUpResumeFlag {
		return w.resume(ctx)
	}
	return stepup.StepUp(ctx, w.deps(), w.input())
}

// newStepUpWire reads what both forms need from the frame, and the rung's environment: this process's,
// less stepUpReadsVar and stateCallLineVar.
func newStepUpWire(c *call, note stepUpNoter, auto bool) (*stepUpWire, error) {
	w := &stepUpWire{c: c, note: note, auto: auto, entry: stepUpEntry}
	if auto {
		w.entry = stepUpAutoEntry
	}
	w.holder = strings.Join(append([]string{w.entry}, c.args...), " ")
	if len(c.args) > 0 {
		w.slug = c.args[0]
	}
	if len(c.args) > 1 && c.args[0] == stepUpResumeFlag {
		w.slug = c.args[1]
	}
	var err error
	if w.partway, err = c.frame.stepUpPartway(); err != nil {
		return w, err
	}
	state, err := c.frame.stateDir()
	if err != nil {
		return w, err
	}
	limit, err := strconv.Atoi(c.frame.agentNameMax)
	if err != nil || limit < 0 {
		return w, errors.New("the frame's AGENT_NAME_MAX is " + strconv.Quote(c.frame.agentNameMax) + ", not a whole number")
	}
	// As step_up's unset: the rung does not get it (nor a bridged run: stepUpRun's bridgeUnset).
	w.environ = slices.DeleteFunc(os.Environ(), func(kv string) bool {
		name, _, _ := strings.Cut(kv, "=")
		return name == stepUpReadsVar || name == stateCallLineVar
	})
	w.log = events.New(c.store, c.frame.project, c.frame.home, c.stderr)
	w.story = storyWire{c: c, slug: w.slug, file: c.frame.board + "/stories/" + w.slug + ".md", env: agentEnvMap(w.environ),
		environ: w.environ, fm: frontmatter.Reader{Store: c.store, Board: c.frame.board, ProjectDir: c.frame.project},
		log: w.log, nameMax: limit, state: state, holder: w.holder}
	return w, nil
}

// input is step_up's arguments and the frame's settings, the marker's pid the dispatching swarm.sh's
// (stepUpPid).
func (w *stepUpWire) input() stepup.StepUpInput {
	a := make([]string, 3)
	copy(a, w.c.args)
	f := w.c.frame
	return stepup.StepUpInput{Slug: a[0], Trigger: a[1], Findings: a[2], Auto: w.auto, Reads: f.env[stepUpReadsVar], Pid: w.stepUpPid(),
		Ladder: f.setting(stepUpLadderKey), Rounds: f.setting(stepUpFindingsKey), Models: strings.Join(policy.Ladder(), " "),
		BuilderRoles: strings.Fields(f.builderRoles), Policy: w.policy(), AgentsLog: f.agentsLog, Briefs: f.project + stepUpBriefs}
}

// stepUpPid is the swarm.sh the marker names, which the lead's poll reads as the step-up under way while
// it runs as `swarm.sh step-up` or `swarm.sh _step-up` (internal/noagent's StepUpRunning): for _step-up
// this process, which dispatch's binary_exec made that swarm.sh; for step-up its parent, binary_run's.
func (w *stepUpWire) stepUpPid() int {
	if w.auto {
		return os.Getpid()
	}
	return os.Getppid()
}

// policy is the settings `swarm.sh policy` reads.
func (w *stepUpWire) policy() policy.Settings {
	f := w.c.frame
	return policy.Settings{MinModel: f.setting(policyMinModelKey), RiskyEffort: f.setting(policyRiskyKey), FallbackReviewer: f.setting(policyFallbackKey)}
}

// deps is StepUp's deps: each step step_up ran, the story entry's where it shares them.
func (w *stepUpWire) deps() stepup.StepUpDeps {
	c := w.c
	return stepup.StepUpDeps{Store: c.store, Story: func(string) (string, error) { return w.storyCheck() },
		Worktree: boardstate.WorktreeFor, Rank: ladder.Rank,
		Next: func(m string) (string, bool) {
			return ladder.Next(m, c.frame.setting(stepUpLadderKey), c.frame.setting(policyMinModelKey))
		},
		StoryEnv:   func(string) error { _, err := w.story.storyEnv(); return err },
		Trusted:    w.story.trusted,
		Goal:       func(_, src string) (err error) { w.goal, err = w.story.goal(src); return err },
		GitDir:     func(wt string) error { _, err := w.git(wt, "--git-dir"); return err },
		StallReads: w.stallReads, Marker: w.marker,
		Shut: func(ctx context.Context, _ string) (closeagent.ShutResult, error) {
			p, err := newClosePanes(c, false)
			if err != nil {
				return closeagent.ShutKept, err
			}
			shut, err := p.Shut(w.slug)
			if shut != closeagent.ShutClosed || err != nil {
				// The group's stop kills the close's herdr call, which can end before this process's catch
				// (signals.go) cancels ctx, so a close that did not close waits up to stepUpStopGrace for it.
				grace, done := context.WithTimeout(ctx, stepUpStopGrace)
				<-grace.Done()
				done()
			}
			// A close the stop cut short says nothing of the pane: bash's trap ran before close_end could set
			// CLOSE_PANE_KEPT, so step_up_failed read it as a failure partway, never a refusal.
			if code, ok := stepup.FailedStatus(context.Cause(ctx)); ctx.Err() != nil && ok {
				return shut, &stepup.StepUpExit{Code: code}
			}
			return shut, err
		},
		Start:  func(ctx context.Context, _ string) error { return w.rung(ctx) },
		Failed: w.stepUpFailed, Err: stepUpDies{c: c}}
}

// host is gh, each read cut too when the stop's context ends, though the rules give it a context of
// their own.
func (w *stepUpWire) host() iface.CodeHost {
	return watchHost{host: gh.Host{Group: true}, ctx: w.c.readCtx()}
}

// storyCheck is step_up_story: the story's repo dir, its open PR kept for the brief (STEP_PR).
func (w *stepUpWire) storyCheck() (string, error) {
	c := w.c
	b, err := stepup.Story(stepup.StoryDeps{FM: w.story.fm, ReposDir: c.frame.setting(reposDirKey), Kinds: c.frame.agentKinds,
		EventsLog: c.frame.eventsLog, HoldExit: holdFailed, Repo: git.Repo{Stop: c.ctx}, Host: w.host(), Stderr: c.stderr}, w.slug)
	w.pr = b.PR
	return b.Src, err
}

// git is `git -C <wt> rev-parse <flag>`: its line, or git's own stderr said and its exit, as set -e
// ended step_up with it.
func (w *stepUpWire) git(wt, flag string) (string, error) {
	got, err := git.Repo{Stop: w.c.ctx}.Run(iface.GitCall{Dir: wt, Bound: stepUpGitBound, Args: []string{"rev-parse", flag}})
	if err != nil {
		return "", err
	}
	_, _ = io.WriteString(w.c.stderr, got.Stderr)
	if got.TimedOut {
		return "", errors.New("step-up: " + w.slug + ": git rev-parse in " + wt + " ran past its " + stepUpGitBound.String() + " bound")
	}
	if got.Code < 0 {
		return "", &stepup.StepUpExit{Code: storySignalBase - got.Code}
	}
	if got.Code != 0 {
		return "", &stepup.StepUpExit{Code: got.Code}
	}
	return strings.TrimRight(got.Stdout, "\n"), nil
}

// stallReads is `stall_reads <name> "$(agent_field <name> pane_id)"`, through the bridge's _stall-reads.
func (w *stepUpWire) stallReads(slug string) string {
	name := agentnames.Cut(slug, w.story.nameMax)
	list, _ := herdr.Runner{Ctx: w.c.ctx}.Agents(stepUpHerdrBound)
	pane, _ := agentnames.Field(list, agentnames.OwnPanes(w.c.store, w.story.state), agentnames.Query{Name: name, Field: agentnames.FieldPane})
	var out strings.Builder
	w.c.swarm(&out, stepUpStallReads, name, pane)
	return strings.TrimRight(out.String(), "\n")
}

// marker is step_up_marker.
func (w *stepUpWire) marker(file, first string, pid int, closed bool) error {
	return stepup.Marker(w.c.store, file, first, pid, closed)
}

// stepUpFailed is step_up's exit trap once the marker is written: step_up_failed, the why its
// DIE_FILE held, which only a logged step-up has.
func (w *stepUpWire) stepUpFailed(f stepup.StepUpFailure) int {
	return w.failed(stepup.FailedRun{Status: f.Status, Closed: f.Closed, PaneKept: f.Kept, Died: w.died(f.Why)})
}

// died is the why the die file holds: none for a run with no die file (_step-up, which main does not log).
func (w *stepUpWire) died(why string) string {
	if w.c.frame.dieFile == "" {
		return ""
	}
	return why
}

// failed runs step_up_failed with TERM, HUP and INT ignored, as its first line's trap did, so a second signal
// cuts neither its line nor its note, and gives the status the step-up exits with. Once the rung has
// logged its escalate line it runs nothing and keeps the status: start_rung cleared the trap there, so
// a stop or a failure after the rung runs is no failed step-up.
func (w *stepUpWire) failed(r stepup.FailedRun) int {
	c := w.c
	if w.ran {
		w.failedCode, w.failedRan = r.Status, true
		return r.Status
	}
	r.ProjectDir, r.Slug, r.Logged, r.LoggedWhy, r.Auto, r.Partway = c.frame.project, w.slug, w.logged, w.loggedWhy, w.auto, w.partway
	var err error
	ignoreStops(func() {
		w.failedCode, err = stepup.Failed(stepup.FailedDeps{Store: c.store, Out: c.stdout, Note: w.noteFailed,
			Record: func(kind, slug, outcome string) { w.record(kind, slug, outcome) }}, r)
	})
	if err != nil {
		_, _ = fmt.Fprintln(c.stderr, stepUpSaid+w.entry+": "+err.Error())
	}
	w.failedRan = true
	return w.failedCode
}

// noteFailed is step_up_note: run outside the stop's context, which a signal has ended, as bash's
// trap ran the note's tell fresh.
func (w *stepUpWire) noteFailed(slug, why string) {
	free := *w.c
	free.ctx = nil
	d, err := w.note(&free)
	if err != nil {
		_, _ = fmt.Fprintln(w.c.stderr, "warning: the conductor was not noted that "+slug+"'s step-up failed ("+err.Error()+"); wait --lead still tells the lead")
		return
	}
	stepup.Note(d, slug, why)
}

// record is record_event: a log that cannot be written fails nothing.
func (w *stepUpWire) record(kind, target, outcome string, fields ...string) {
	_ = w.log.Append(clock.Real(), kind, target, outcome, fields...)
}

// resume is step_up_resume: its refusals die; once it rewrote the marker, a failure goes through
// step_up_failed (its die said first, as bash's die came before its trap), and the lock goes on every exit.
func (w *stepUpWire) resume(ctx context.Context) int {
	c := w.c
	lock := ladder.LockDir(c.frame.project, w.slug)
	d := stepup.ResumeDeps{Store: c.store, ProjectDir: c.frame.project, Pid: w.stepUpPid(),
		Lock:    func() bool { return dirlock.TakePid(c.store, lock, w.stepUpPid()) == nil },
		Unlock:  func() { _ = dirlock.ReleasePid(c.store, lock) },
		Marker:  w.marker,
		Story:   func(context.Context) (string, error) { return w.storyCheck() },
		Trusted: func(_ context.Context, src string) error { return w.story.trusted(boardstate.WorktreeFor(src, w.slug)) },
		Goal:    func(_ context.Context, src string) (string, error) { return w.story.goal(src) },
		Rung:    func(ctx context.Context, goal string) error { w.goal = goal; return w.rung(ctx) },
		Failed: func(f stepup.ResumeFailure) {
			status, died := w.resumeEnd(ctx, f.Err)
			w.failed(stepup.FailedRun{Status: status, Closed: f.Closed, Resuming: f.Resuming, Died: w.died(died)})
		}}
	err := stepup.Resume(ctx, d, w.slug)
	switch {
	case err == nil:
		// A stop once the rung ran (its /goal's send, say) is no failure, but still the exit, as bash's
		// TERM trap gave it with start_rung's EXIT trap cleared.
		if code, ok := stepup.FailedStatus(context.Cause(ctx)); ctx.Err() != nil && ok {
			return code
		}
		return 0
	case w.failedRan:
		return w.failedCode
	}
	return c.die(1, err.Error())
}

// resumeEnd is how a resume that failed once the marker was rewritten ends: a stop's status, said by
// nothing; a step's own exit, its words said already; else a die, said now, with its first line.
func (w *stepUpWire) resumeEnd(ctx context.Context, err error) (int, string) {
	if code, ok := stepup.FailedStatus(context.Cause(ctx)); ctx.Err() != nil && ok {
		return code, ""
	}
	var exit *stepup.StepUpExit
	if errors.As(err, &exit) {
		return exit.Code, ""
	}
	stepUpDies{c: w.c}.say(err.Error())
	why, _, _ := strings.Cut(err.Error(), "\n")
	return 1, why
}

// rung is start_rung over the marker step_up wrote, with PREFLIGHT_GOAL as its /goal.
func (w *stepUpWire) rung(ctx context.Context) error {
	c := w.c
	wait, waitErr := stateLockWait()
	pid := os.Getpid()
	d := rung.StartDeps{Store: c.store, LockWait: wait, Held: c.boardLockHeldNote, Now: clock.Real, Out: c.stdout, Err: c.stderr,
		Lock:   boardlock.Deps{Store: c.store, Now: clock.Real, Sleep: clock.Sleep, Pid: pid, Command: w.holder, Self: pid, Broke: c.boardLockBroke},
		Briefs: c.frame.project + stepUpBriefs, AgentsLog: c.frame.agentsLog,
		Story: func(string) (rung.StartStory, error) {
			if waitErr != nil {
				return rung.StartStory{}, errors.New("step-up: " + w.slug + ": " + waitErr.Error())
			}
			return w.rungStory()
		},
		GitDir: func(wt string) (string, error) { return w.git(wt, "--absolute-git-dir") },
		Base:   w.story.base, Brief: func(a rung.StartBriefArgs) ([]byte, error) { return w.brief(ctx, a) },
		Start: w.start, Late: w.late, Shut: w.shutQuiet,
		Event: func(kind, target, outcome string, fields ...string) {
			w.ran = w.ran || kind == stepUpRanEvent
			w.record(kind, target, outcome, fields...)
		},
		SendGoal: func(_, file string, since int64) error { return w.story.sendGoal(file, since) },
		Die:      w.die}
	return rung.Start(ctx, d, rung.StartRung{Slug: w.slug, Agent: agentnames.Cut(w.slug, w.story.nameMax), Goal: w.goal})
}

// rungStory is start_rung's reads of the story: repo_dir of its repo:, story_env, its epic: and worktree_for.
func (w *stepUpWire) rungStory() (rung.StartStory, error) {
	src, err := w.story.repoDir(w.fm("repo"))
	if err != nil {
		return rung.StartStory{}, errors.New("step-up: " + w.slug + ": " + err.Error())
	}
	names, err := w.story.storyEnv()
	if err != nil {
		return rung.StartStory{}, err
	}
	return rung.StartStory{Src: src, Names: names, Epic: w.fm("epic"), Worktree: boardstate.WorktreeFor(src, w.slug)}, nil
}

// fm is `fm <story> <key>`, "" for none.
func (w *stepUpWire) fm(key string) string {
	out, _, _ := w.story.fm.FM(w.story.file, key)
	return strings.TrimRight(string(out), "\n")
}

// brief is handover_brief, its story_brief's words on stderr and the diff rung.Diff's.
func (w *stepUpWire) brief(ctx context.Context, a rung.StartBriefArgs) ([]byte, error) {
	c := w.c
	rows, _ := eventRows(c.store, c.frame.eventsLog) // as stacked_parents read it: none from a log it cannot read
	n, _ := strconv.Atoi(c.frame.setting(stepUpFindingsKey))
	b, err := c.unblockBoard()
	if err != nil {
		return nil, err
	}
	repo := git.Repo{Stop: ctx}
	b.Repo, b.Host, b.Ctx = repo, w.host(), ctx
	d := rung.BriefDeps{Store: c.store, Repo: repo, Host: w.host(), OpenPR: b.OpenPR,
		Story: func(_, src, on string) string {
			text, warn := w.story.brief(src, on)
			_, _ = io.WriteString(c.stderr, warn)
			return text
		},
		Diff:    func(wt, from, tree string) (string, string) { return rung.Diff(repo, wt, from, tree) },
		Project: c.frame.project, Board: c.frame.board, AgentsLog: c.frame.agentsLog, Events: rows, StepUpFindings: n}
	text, err := d.Brief(rung.BriefArgs{Slug: a.Slug, Src: a.Src, Base: a.Base, Trigger: a.Trigger, From: a.From, To: a.To,
		Findings: a.Findings, PR: w.pr, Agent: agentnames.Cut(a.Slug, w.story.nameMax)})
	return []byte(text), err
}

// start is start_agent, as start_rung ran it: CLAUDE_CHECKED set by goal_preflight, and
// stateCallLineVar set while it runs, so the agents.tsv lock's holder names this command.
func (w *stepUpWire) start(_ context.Context, a rung.StartArgs) error {
	r := start.Request{ClaudeChecked: true, Tab: a.Group, Name: a.Slug, Cwd: a.Worktree, Role: a.Role, PromptFile: a.Brief,
		PaneName: a.Slug, Names: a.Names, Model: a.Model, Command: w.entry}
	was := os.Getenv(stateCallLineVar)
	_ = os.Setenv(stateCallLineVar, w.holder) // a name and a value Go accepts, so it cannot fail
	defer func() { _ = os.Setenv(stateCallLineVar, was) }()
	if agentStart(w.story.sub(a.Out, a.Err), r, w.environ) != 0 {
		return errors.New("step-up: " + a.Slug + ": the " + a.Model + " builder did not start")
	}
	return nil
}

// late is rung_late <slug> <model> <err>, as the _rung-late entry ran it.
func (w *stepUpWire) late(slug, model, stderr string) int {
	return stepUpLate(w.story.sub(w.c.stdout, w.c.stderr), rung.LateArgs{Slug: slug, Model: model, Stderr: stderr})
}

// stepUpLate is rung_late in process, as the _rung-late entry ran it, for the step-up's rung and for
// restart's Settle (restart.go): rung.Late over the pane herdr's agent list gives a's agent (named as
// agent_name names it, among the frame's STATE_DIR's own panes) and the frame's SLOW_PROMPT_TIMEOUT_MS,
// its messages on c's stderr, and Late's code: 0 taken, 1 not taken, 2 unsure. A frame AGENT_NAME_MAX,
// STATE_DIR or SLOW_PROMPT_TIMEOUT_MS it cannot use exits stepUpLateUsage with one line, which names
// a.Who, the step-up when it is empty. Its herdr runs under c's context.
func stepUpLate(c *call, a rung.LateArgs) int {
	who := a.Who
	if who == "" {
		who = stepUpEntry
	}
	limit, err := strconv.Atoi(c.frame.agentNameMax)
	if err != nil || limit < 0 {
		return c.die(stepUpLateUsage, who+": the frame's AGENT_NAME_MAX is "+strconv.Quote(c.frame.agentNameMax)+", not a whole number")
	}
	state, err := c.frame.stateDir()
	if err != nil {
		return c.die(stepUpLateUsage, who+": "+err.Error())
	}
	v, err := c.frame.slowPromptTimeoutMs()
	if err != nil {
		return c.die(stepUpLateUsage, who+": "+err.Error())
	}
	slow, err := strconv.Atoi(v)
	if err != nil || slow < 0 {
		return c.die(stepUpLateUsage, who+": the frame's SLOW_PROMPT_TIMEOUT_MS is "+strconv.Quote(v)+", not a whole number")
	}
	signalsKeepBackground()
	pane := func(slug string) string {
		list, _ := herdr.Runner{Ctx: c.ctx}.Agents(stepUpHerdrBound)
		p, _ := agentnames.Field(list, agentnames.OwnPanes(c.store, state), agentnames.Query{Name: agentnames.Cut(slug, limit), Field: agentnames.FieldPane})
		return p
	}
	d := rung.LateDeps{Settle: prompt.SettleDeps{Agents: herdr.Runner{Ctx: c.ctx}, Nap: clock.Nap}, Pane: pane, SlowMs: slow, Err: c.stderr}
	return rung.Late(d, a)
}

// shutQuiet is `shut_agent <slug> >/dev/null 2>&1 || true`, then CLOSE_PANE_KEPT: the pane is kept
// unless the close closed it.
func (w *stepUpWire) shutQuiet(slug string) bool {
	p, err := newClosePanes(w.story.sub(io.Discard, io.Discard), false)
	if err != nil {
		return true
	}
	shut, err := p.Shut(slug)
	return err != nil || shut != closeagent.ShutClosed
}

// die is step_up_die: TERM, HUP and INT ignored from here, its step-up:failed line logged, and msg as
// the error StepUp says.
func (w *stepUpWire) die(why, msg string) error {
	ignoreStops(func() {
		w.logged, w.loggedWhy = true, why
		w.record(stepUpFailedEvent, w.slug, "ok ("+why+")")
	})
	return errors.New(msg)
}

// stepUpDies is StepUp's stderr: each line passes on, and a die's (stepUpSaid first) becomes the die
// file's line too, as die() writes it.
type stepUpDies struct{ c *call }

func (d stepUpDies) Write(p []byte) (int, error) {
	if msg, ok := strings.CutPrefix(string(p), stepUpSaid); ok {
		d.c.dieQuiet(0, msg)
	}
	return d.c.stderr.Write(p)
}

// say is a die's line, on stderr and in the die file.
func (d stepUpDies) say(msg string) { _, _ = io.WriteString(d, stepUpSaid+msg+"\n") }
