package main

import (
	"cmp"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/gh"
	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/herdr"
	"github.com/redscaresu/swarm-dev/internal/agentenv"
	"github.com/redscaresu/swarm-dev/internal/agentnames"
	"github.com/redscaresu/swarm-dev/internal/base"
	"github.com/redscaresu/swarm-dev/internal/brief"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/events"
	"github.com/redscaresu/swarm-dev/internal/fixmain"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/goal"
	"github.com/redscaresu/swarm-dev/internal/graph"
	"github.com/redscaresu/swarm-dev/internal/hold"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/oldbuild"
	"github.com/redscaresu/swarm-dev/internal/stack"
	"github.com/redscaresu/swarm-dev/internal/start"
	"github.com/redscaresu/swarm-dev/internal/startretry"
	"github.com/redscaresu/swarm-dev/internal/story"
	"github.com/redscaresu/swarm-dev/internal/touchesrows"
	"github.com/redscaresu/swarm-dev/internal/trust"
	"github.com/redscaresu/swarm-dev/internal/unblock"
)

const (
	// storyEntry is `swarm.sh story`, the command its lines and the item lock's holder name.
	storyEntry = "story"
	// storyStrict is its flag, before or after the slug.
	storyStrict = "--strict"
	// storyArgsMax is how many arguments it takes: the slug and --strict.
	storyArgsMax = 2
	// storyNoSlug is its refusal with no slug, where bash's ${1:?slug} printed `1: slug`.
	storyNoSlug = "story: no slug (swarm.sh story [--strict] <slug>)"
	// storyGoalOff is the goal setting that sends no /goal.
	storyGoalOff = "off"
	// storySignKey is sign_commits, and storySignOn its value that signs a stacked start's merges.
	storySignKey = "sign_commits"
	storySignOn  = "true"
)

// The bounds of the runs the entry makes itself, where bash set none: each git (a stacked start's
// fetch of a parent's branch under storyNetBound) and each herdr list and close of the start loop.
const (
	storyGitBound   = 2 * time.Minute
	storyNetBound   = 5 * time.Minute
	storyHerdrBound = 10 * time.Second
)

// storySignalBase is the exit of a process a signal N ended: storySignalBase+N.
const storySignalBase = 128

// storyTmpVar is the folder mktemp -d makes its folder in, storyTmpDefault when it is unset or empty.
const (
	storyTmpVar     = "TMPDIR"
	storyTmpDefault = "/tmp"
)

func init() {
	// bin/swarm.sh's dispatch runs it for `swarm.sh story [--strict] <slug>` (marker bin/ported/story), in
	// place of its story arm and build_story. main still logs its events.tsv line.
	register(storyEntry, entry{needsFrame: true, run: func(c *call) int { return storyRun(c, os.Environ()) }})
}

// storyRun is the story entry: require_herdr's die, then the arguments as the story arm read them
// (storyArgs), then the refusal of a project that is a board PR's worktree (story.WorktreeGuard), then internal/story's Build over the frame (storyDeps). Build's error is its die line, an
// *story.Exit for a step that said its own words, or a stack.Refusal with no text for a git that stopped
// a stacked start, which exits with git's code after its stderr.
func storyRun(c *call, environ []string) int {
	if agentEnvMap(environ)[agentHerdrEnv] != "1" {
		return c.die(1, "not running inside a herdr pane (HERDR_ENV != 1)")
	}
	slug, strict, refusal := storyArgs(c.args)
	if refusal != "" {
		return c.die(1, refusal)
	}
	// The board worktree check, before anything is read: a SWARM_PROJECT naming a _board-* worktree.
	if err := story.WorktreeGuard(git.Repo{}, c.frame.project); err != nil {
		return c.die(1, storyEntry+": "+err.Error())
	}
	d, err := storyDeps(c, slug, environ)
	if err != nil {
		return c.die(exitUsage, storyEntry+": "+err.Error())
	}
	err = story.Build(d, slug, strict)
	var exit *story.Exit
	var r stack.Refusal
	switch {
	case err == nil:
		return 0
	case errors.As(err, &exit):
		return exit.Code
	case errors.As(err, &r) && r.Text == "":
		_, _ = io.WriteString(c.stderr, r.Stderr)
		return r.Code
	}
	return c.die(1, err.Error())
}

// storyArgs is the story arm's reading of `<slug>`, `--strict <slug>` and `<slug> --strict`: the slug,
// whether it is strict, or the refusal. A slug before --strict may be empty, as bash's "$1" let it be,
// and Build then finds no story.
func storyArgs(args []string) (slug string, strict bool, refusal string) {
	if len(args) > storyArgsMax {
		return "", false, "story: too many arguments: " + strings.Join(args, " ")
	}
	a := make([]string, storyArgsMax)
	copy(a, args)
	switch {
	case a[0] == storyStrict:
		slug, strict = a[1], true
	case a[1] == storyStrict:
		return a[0], true, ""
	case a[1] != "":
		return "", false, "story: unknown argument '" + a[1] + "'"
	default:
		slug = a[0]
	}
	if slug == "" {
		return "", false, storyNoSlug
	}
	return slug, strict, ""
}

// storyWire is what Build's steps read for one story: the call, the story's slug and file, the
// environment swarm.sh runs in, and the readers the steps share. The steps step-up shares (trusted,
// goal, storyBoard, base) run their git and herdr under the call's context: nil for the story entry,
// the stop's for step-up (step_up.go).
type storyWire struct {
	c       *call
	slug    string
	file    string
	env     map[string]string
	environ []string
	fm      frontmatter.Reader
	board   unblock.Board
	old     oldbuild.Deps
	log     *events.Appender
	nameMax int
	state   string
	holder  string
}

// storyDeps is Build's deps over the frame: each step the bash ran, as storyWire's method of its name.
// A frame it cannot read, as only a run outside binary_run leaves it, is the error.
func storyDeps(c *call, slug string, environ []string) (story.BuildDeps, error) {
	w := storyWire{c: c, slug: slug, file: c.frame.board + "/stories/" + slug + ".md", env: agentEnvMap(environ), environ: environ,
		fm:     frontmatter.Reader{Store: c.store, Board: c.frame.board, ProjectDir: c.frame.project},
		old:    oldbuild.Deps{Herdr: herdr.Runner{}, Host: gh.Host{}, Repo: git.Repo{}, Store: c.store},
		log:    events.New(c.store, c.frame.project, c.frame.home, c.stderr),
		holder: strings.Join(append([]string{storyEntry}, c.args...), " ")}
	starts, err := c.frame.startsPerReview()
	if err != nil {
		return story.BuildDeps{}, err
	}
	if w.state, err = c.frame.stateDir(); err != nil {
		return story.BuildDeps{}, err
	}
	if w.nameMax, err = strconv.Atoi(c.frame.agentNameMax); err != nil || w.nameMax < 0 {
		return story.BuildDeps{}, errors.New("the frame's AGENT_NAME_MAX is " + strconv.Quote(c.frame.agentNameMax) + ", not a whole number")
	}
	if w.board, err = c.unblockBoard(); err != nil {
		return story.BuildDeps{}, err
	}
	return story.BuildDeps{FM: w.fm, Starts: starts, Out: c.stdout, Err: c.stderr,
		FixMainWrote: w.fixMainWrote, FixMainWhy: func() string { return fixmain.Why(slug) }, LeadHold: w.leadHold, LoadHold: w.loadHold,
		ClashParent: w.clashParent, Overlap: w.overlap, Role: w.role, Env: w.storyEnv, Policy: w.policy, Logins: w.logins, RepoDir: w.repoDir,
		Trusted: w.trusted, Goal: w.goal, Base: w.base, Unpushed: w.unpushed,
		WorktreeFor:      func(src string) string { return unblockWorktreeFor(src, slug) },
		BuildExists:      func(src string) bool { return w.board.BuildExists(src, slug) },
		StartedElsewhere: func(src string) bool { return w.board.StartedElsewhere(src, slug) },
		OldBuild:         func(src, on string) string { return oldbuild.Why(w.old, w.oldBuild(src, on)) },
		ClearOld:         func(src string) (string, error) { return oldbuild.Clear(w.old, w.oldBuild(src, "")) },
		SetState:         w.setState, OpenParents: w.openParents, Stack: w.stack, StackAllow: w.stackAllow, WorktreeAdd: w.worktreeAdd,
		Brief: w.brief, SendGoal: w.sendGoal,
		StartLoopDeps: story.StartLoopDeps{Start: w.start, Retryable: func(said string) (string, bool) { return startretry.Retryable(said, "") },
			Listed: w.listed, AgentPane: w.agentPane, TabPane: func(tab string) string { return startretry.TabPane(c.store, herdr.Runner{}, w.state, tab, slug) },
			ClosePane: func(pane string) error { _, _, err := (herdr.Runner{}).PaneClose(pane, storyHerdrBound); return err },
			Event:     func(cmd, outcome string) { _ = w.log.Append(clock.Real(), cmd, slug, outcome) }, // record_event: a log that cannot be written fails nothing
			Nap:       clock.Nap, Now: clock.Real},
	}, nil
}

// sub is the call for an entry the bash ran nested, in a $( ): its arguments and streams, and it keeps no
// die line or fields, as binary_run gave a nested run none.
func (w storyWire) sub(stdout, stderr io.Writer, args ...string) *call {
	s := *w.c
	s.args, s.stdin, s.stdout, s.stderr = args, nil, stdout, stderr
	s.kept = nil
	return &s
}

// say writes each line of err on stderr after `swarm: <who>: `, as a nested entry's die or a graph
// form's read errors said them; a nil err says nothing.
func (w storyWire) say(who string, err error) {
	if err == nil {
		return
	}
	for _, l := range strings.Split(err.Error(), "\n") {
		_, _ = fmt.Fprintln(w.c.stderr, "swarm: "+who+": "+l)
	}
}

// fixMainWrote is fix_main_wrote: events.tsv, unread as empty, holds the fix-main story's write.
func (w storyWire) fixMainWrote() bool {
	data, err := w.c.store.ReadFile(w.c.frame.eventsLog)
	if err != nil {
		data = nil
	}
	return fixmain.Wrote(w.slug, data)
}

// leadHold is under_lead_hold <slug> story, a missing events.tsv holding none.
func (w storyWire) leadHold() (string, bool, error) {
	data, err := w.c.store.ReadFile(w.c.frame.project + "/" + events.LogFile)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return "", false, errors.New(storyEntry + ": the lead's holds in " + w.c.frame.eventsLog + " could not be read (exit " +
			strconv.Itoa(holdFailed) + "), so whether " + w.slug + " is held is not known; nothing was done")
	}
	why, held := hold.Why(data, w.slug)
	return why, held, nil
}

// loadHold is load_hold: _load-hold's run, which with max_load off runs nothing; its die is the command's.
func (w storyWire) loadHold() error {
	l := *w.c
	l.args = []string{w.slug, w.c.frame.setting("max_load")}
	if code := loadHold(&l); code != 0 {
		return &story.Exit{Code: code}
	}
	return nil
}

// clashParent is clash_parent, a read that fails said as _reader clash-parent said it.
func (w storyWire) clashParent() (string, error) {
	on, err := w.board.ClashParent(w.file)
	w.say("_reader "+readerClashParent, err)
	return on, err
}

// overlap is touches_overlap: touches_rows' rows, builder_state of a ready one, and money_walk.
func (w storyWire) overlap(s touchesrows.OverlapStart) touchesrows.OverlapResult {
	return touchesrows.OverlapCheck(touchesrows.OverlapDeps{Rows: w.rows, Builder: w.builderState, CostsMoney: w.costsMoney}, s)
}

// rows is touches_rows, a failure said after the name the user has always seen.
func (w storyWire) rows() ([]touchesrows.Row, error) {
	f := w.c.frame
	rows, err := touchesrows.Rows(w.c.store, touchesrows.Board{Stories: f.board + "/stories", State: f.project + "/.swarm/board-state/stories",
		Project: f.project, Repos: f.setting(reposDirKey)}, w.slug)
	w.say("_touches-rows", err)
	return rows, err
}

// builderState is builder_state <slug>: open, none or unknown, over herdr's agent list.
func (w storyWire) builderState(slug string) string {
	list := func() ([]byte, error) { return herdr.Runner{}.Agents(builderStateBound) }
	return agentnames.BuilderState(w.c.store, agentnames.Builder{InHerdr: w.env[agentHerdrEnv] == "1", List: list, State: w.state,
		Name: agentnames.Cut(slug, w.nameMax)})
}

// costsMoney is whether money_walk <slug> printed a line, its read errors said as the form said them.
func (w storyWire) costsMoney(slug string) bool {
	_, m := readerGraphBoards(w.c, git.Repo{})
	why, err := graph.MoneyWalk(m, slug)
	w.say("_reader "+readerGraphMoneyWalk, err)
	return why != ""
}

// role is story_role: _role --reason's role, or its line.
func (w storyWire) role() (string, error) {
	in, err := roleIn(w.c)
	if err != nil {
		return "", errors.New("_role: " + err.Error())
	}
	return story.Role(in, w.slug)
}

// storyEnv is story_env: the story's env: names, or the line _story-env printed.
func (w storyWire) storyEnv() (string, error) {
	l, err := agentenv.Load()
	if err != nil {
		return "", err
	}
	return storyEnvNames(w.c, l, w.file, w.environ)
}

// policy is `policy <role>`, its line unprinted.
func (w storyWire) policy(role string) error {
	_, err := agentPolicy(w.c, role)
	return err
}

// repoDir is repo_dir <repo>.
func (w storyWire) repoDir(repo string) (string, error) {
	return base.RepoDir(w.c.store, w.c.frame.project, w.c.frame.setting(reposDirKey), repo)
}

// trusted is require_trusted <src>, over the .claude.json the frame names.
func (w storyWire) trusted(src string) error {
	cfg, err := w.c.frame.claudeJSON()
	if err != nil {
		return err
	}
	return trust.Require(git.Repo{Stop: w.c.ctx}, w.c.store, src, cfg)
}

// goal is goal_preflight <slug> <src>: the story's goal condition, "" with goal off.
func (w storyWire) goal(src string) (string, error) {
	turns, path := w.c.frame.setting("goal"), ""
	if turns != storyGoalOff {
		path = story.Path(w.storyBoard(), w.slug, src)
	}
	text, _ := w.c.store.ReadFile(w.file) // an unread story has no Done when
	return goal.Preflight(goal.PreflightIn{Goal: goal.Goal{Slug: w.slug, Path: path, Text: string(text), Reply: brief.ReplySentence(), Turns: turns},
		Pane: w.env[startcheckPaneVar], Claude: herdr.Runner{Ctx: w.c.ctx}})
}

// storyBoard is the board story_path and story_unpushed read, the unpushed copies in TMPDIR, as
// story_unpushed's mktemp -d made them: not under .swarm/, which a fresh project may not have yet.
func (w storyWire) storyBoard() story.Board {
	f := w.c.frame
	return story.Board{Store: w.c.store, Repo: git.Repo{Stop: w.c.ctx}, Board: f.board, ProjectDir: f.project, BoardRel: f.boardRel, InRepo: f.boardInRepo,
		Tmp: cmp.Or(w.env[storyTmpVar], storyTmpDefault)}
}

// base is `base="$(base_for <src>)"`: what fetch printed and the base, or set -e's exit 1 after _base's die.
func (w storyWire) base(src string) (string, error) {
	var out strings.Builder
	b, err := base.Pick(base.Input{Repo: git.Repo{Stop: w.c.ctx}, Dir: src, Branches: w.c.frame.setting(baseBranchesKey), Stdout: &out, Stderr: w.c.stderr})
	if err != nil {
		_, _ = fmt.Fprintln(w.c.stderr, "swarm: "+err.Error())
		return "", &story.Exit{Code: 1}
	}
	return strings.TrimRight(out.String()+b, "\n"), nil
}

// unpushed is story_unpushed <slug> <src> <base>.
func (w storyWire) unpushed(src, on string) error {
	return story.Unpushed(w.storyBoard(), w.slug, src, on)
}

// oldBuild is the old build oldbuild checks and clears.
func (w storyWire) oldBuild(src, on string) oldbuild.Build {
	return oldbuild.Build{Slug: w.slug, Src: src, Base: on, NameMax: w.nameMax}
}

// setState is state_set <story> <pairs>: _state-set's write under the item's lock, its holder file naming
// this command, with TERM, HUP and INT held while it runs. One that came then ends the command once the
// write is done, as it ended bash's.
func (w storyWire) setState(pairs ...string) error {
	wait, waitErr := stateLockWait()
	wr := frontmatter.Writer{Reader: w.fm, Lock: w.c.stateLockAs(waitErr, w.holder), Wait: wait}
	var err error
	sig := holdStops(func() { err = wr.Set(w.file, statePairs(pairs)) })
	if err != nil {
		w.c.stateCause(stateSetName, err)
		return err
	}
	for _, s := range stops {
		if s.sig == sig {
			return &story.Exit{Code: storySignalBase + int(s.sig)}
		}
	}
	return nil
}

// openParents is open_parents <story>: its read errors are said, and its answer stands, as the form
// exited 0 after them.
func (w storyWire) openParents() (string, error) {
	g, _ := readerGraphBoards(w.c, git.Repo{})
	parents, err := g.OpenParents(w.file)
	w.say("_reader "+readerGraphOpenParents, err)
	return parents, nil
}

// stack is stack_start's made part: each parent's open PR through _reader parent-branch's read.
func (w storyWire) stack(src, wt string, parents []string) (stack.Started, error) {
	d := stack.Deps{Repo: git.Repo{}, Parent: w.board.ParentBranch, Events: w.log, Now: clock.Real, NetBound: storyNetBound,
		LocalBound: storyGitBound, Sign: w.c.frame.setting(storySignKey) == storySignOn}
	return d.Start(w.slug, src, wt, parents)
}

// stackAllow is `_stack-allow set <slug> <branches>`, its error what that run printed.
func (w storyWire) stackAllow(branches []string) error {
	var said strings.Builder
	if stackAllow(w.sub(io.Discard, &said, append([]string{stackAllowSet, w.slug}, branches...)...)) != 0 {
		return errors.New(said.String())
	}
	return nil
}

// worktreeAdd is `git -C <src> worktree add -q -b story/<slug> <wt> origin/<base>`: one that fails ends the
// command with git's exit, after its words, as set -e ended bash's.
func (w storyWire) worktreeAdd(src, wt, on string) error {
	got, err := git.Repo{}.Run(iface.GitCall{Dir: src, Bound: storyGitBound,
		Args: []string{"worktree", "add", "-q", "-b", "story/" + w.slug, wt, "origin/" + on}})
	if err != nil {
		return err
	}
	_, _ = io.WriteString(w.c.stdout, got.Stdout)
	_, _ = io.WriteString(w.c.stderr, got.Stderr)
	switch {
	case got.TimedOut:
		return errors.New(w.slug + ": git worktree add ran past its " + storyGitBound.String() + " bound; nothing was started")
	case got.Code < 0:
		return &story.Exit{Code: storySignalBase - got.Code}
	case got.Code != 0:
		return &story.Exit{Code: got.Code}
	}
	return nil
}

// brief is story_brief <slug> <src> <base>: _brief's text, and what it said on stderr.
func (w storyWire) brief(src, on string) (string, string) {
	var text, warn strings.Builder
	briefEntry(w.sub(&text, &warn, w.slug, src, on))
	return text.String(), warn.String()
}

// start is start_agent in the story's frame, as build_story ran it: SWARM_CALL_LINE's command story,
// CLAUDE_CHECKED set by goal_preflight and OUTER_START_RETRY by r. SWARM_CALL_LINE is set while it runs,
// as start_agent set it for _start-agent, so the agents.tsv lock's holder file names this command; the
// agent's environment, environ, never has it. It gives what the start said on stderr, its die line
// included, and its exit; its stdout is the command's.
func (w storyWire) start(r start.Request) (string, int) {
	var said strings.Builder
	r.Command, r.ClaudeChecked = storyEntry, true
	was := os.Getenv(stateCallLineVar)
	_ = os.Setenv(stateCallLineVar, w.holder) // a name and a value Go accepts, so it cannot fail
	defer func() { _ = os.Setenv(stateCallLineVar, was) }()
	code := agentStart(w.sub(w.c.stdout, &said), r, w.environ)
	return said.String(), code
}

// listed is true when herdr lists its agents and then its panes.
func (w storyWire) listed() bool {
	h := herdr.Runner{}
	if _, err := h.Agents(storyHerdrBound); err != nil {
		return false
	}
	_, err := h.Panes(storyHerdrBound)
	return err == nil
}

// agentPane is agent_field <the builder's agent name> pane_id: "" when herdr gives no list.
func (w storyWire) agentPane() string {
	list, err := herdr.Runner{}.Agents(storyHerdrBound)
	if err != nil {
		return ""
	}
	pane, _ := agentnames.Field(list, agentnames.OwnPanes(w.c.store, w.state), agentnames.Query{Name: agentnames.Cut(w.slug, w.nameMax),
		Field: agentnames.FieldPane})
	return pane
}

// sendGoal is send_goal <slug> <goal file> brief <since>, at the command's own level: its die is the
// command's, and it exits 1, as `|| exit 1` did.
func (w storyWire) sendGoal(file string, since int64) error {
	g := *w.c
	g.args = []string{w.slug, file, goal.KindBrief, strconv.FormatInt(since, 10), ""}
	if sendGoal(&g) != 0 {
		return &story.Exit{Code: 1}
	}
	return nil
}
