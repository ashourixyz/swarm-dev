package main

// This file is the restart entry, `swarm.sh restart <slug>`, and _restart-check <slug>, the check bash's
// restart_build runs, as upgrade_one ran it before it stopped a builder with no session to resume: internal/
// restart's Restart and Check over the frame and the adapters. Both run under signalsKeptStopContext: a
// TERM or HUP (an INT too, unless the run started with it ignored, as main's background job starts its
// dispatch) kills the read or start in flight, frees the story's step-up lock and exits 128 plus the
// signal's number, saying nothing, as restart_build's and restart_run's traps did. The steps the story
// entry shares (trust, the /goal's preflight, env: and the base) run through its storyWire (story.go).

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/gh"
	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/herdr"
	"github.com/redscaresu/swarm-dev/internal/agentnames"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/dirlock"
	"github.com/redscaresu/swarm-dev/internal/events"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/goal"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/ladder"
	"github.com/redscaresu/swarm-dev/internal/prompt"
	"github.com/redscaresu/swarm-dev/internal/report"
	"github.com/redscaresu/swarm-dev/internal/restart"
	"github.com/redscaresu/swarm-dev/internal/resumestart"
	"github.com/redscaresu/swarm-dev/internal/rung"
	"github.com/redscaresu/swarm-dev/internal/sessions"
	"github.com/redscaresu/swarm-dev/internal/start"
	"github.com/redscaresu/swarm-dev/internal/startcheck"
	"github.com/redscaresu/swarm-dev/internal/startenv"
	"github.com/redscaresu/swarm-dev/internal/stepup"
)

const (
	restartEntry      = "restart"
	restartCheckEntry = "_restart-check"
	restartUsage      = "restart: takes one slug (swarm.sh restart <slug>)"
	restartCheckUsage = "_restart-check takes <slug>"
	// restartWaitVar is restart's read wait, HERDR_LIST_WAIT when unset or empty.
	restartWaitVar  = "SWARM_RESTART_READ_WAIT"
	restartPRFields = "state,url,autoMergeRequest"
	restartBranch   = "story/"
	// restartGitBound bounds the git read of origin's URL, which bash gave no bound but the PR read's.
	restartGitBound = 30 * time.Second
)

// errRestartPRs is a PR read that git or gh failed; the rules say why in their one line.
var errRestartPRs = errors.New("the PRs could not be read")

func init() {
	// bin/swarm.sh's dispatch runs restart (marker bin/ported/restart) in place of its restart arm, and
	// bash's restart_build runs _restart-check (marker bin/ported/_restart-check), as upgrade_one ran it. main
	// logs a restart's failure from the die file; its ok line is the Go's own (Restart and Fresh).
	register(restartEntry, entry{needsFrame: true, run: func(c *call) int { return restartRun(c, false) }})
	register(restartCheckEntry, entry{needsFrame: true, run: func(c *call) int { return restartRun(c, true) }})
}

// restartRun is `restart <slug>`, require_herdr's die and then the one-slug die first, or with check
// `_restart-check <slug>`. A stop exits 128 plus its signal's number, saying nothing; a step that said
// its own words (restartSaid) exits with its code; any other failure is the die line. A frame it cannot
// read exits exitUsage.
func restartRun(c *call, check bool) int {
	if !check && c.frame.env[agentHerdrEnv] != "1" {
		return c.die(1, tellNoHerdr)
	}
	switch {
	case len(c.args) != 1 && check:
		return c.die(exitUsage, restartCheckUsage+", and was given "+strconv.Itoa(len(c.args))+" argument(s)")
	case len(c.args) != 1:
		return c.die(1, restartUsage)
	}
	ctx, release := signalsKeptStopContext(c.readCtx())
	defer release()
	run := *c
	run.ctx = ctx
	w, err := newRestartWire(&run)
	if err != nil {
		return c.die(exitUsage, restartEntry+": "+err.Error())
	}
	rules := restart.Restart
	if check {
		rules = restart.Check
	}
	err = rules(ctx, w.deps(), c.args[0])
	if code, ok := stepup.FailedStatus(context.Cause(ctx)); ctx.Err() != nil && ok {
		return code
	}
	var said restartSaid
	switch {
	case err == nil:
		return 0
	case errors.As(err, &said):
		return said.code
	}
	return c.die(1, err.Error())
}

// restartSaid is a step's failure that said its own words, on stderr and where bash's did in the die
// file: the run exits with code and says nothing more.
type restartSaid struct{ code int }

func (s restartSaid) Error() string { return "exit " + strconv.Itoa(s.code) }

// restartWire is one restart's run: the call, whose ctx is the stop's, the story entry's steps over the
// same story, the open PR the fresh builder's brief names (STEP_PR) and whether herdr's version passed
// (HERDR_CHECKED), which the fresh start then skips.
type restartWire struct {
	c            *call
	story        storyWire
	pr           string
	herdrChecked bool
	resumeDir    string
	leadManual   string
	listWait     int
}

// newRestartWire reads what both forms need from the frame.
func newRestartWire(c *call) (*restartWire, error) {
	f := c.frame
	limit, err := strconv.Atoi(f.agentNameMax)
	if err != nil || limit < 0 {
		return nil, errors.New("the frame's AGENT_NAME_MAX is " + strconv.Quote(f.agentNameMax) + ", not a whole number")
	}
	state, err := f.stateDir()
	if err != nil {
		return nil, err
	}
	w := &restartWire{c: c}
	if w.resumeDir, err = f.resumeDir(); err != nil {
		return nil, err
	}
	if w.leadManual, err = f.leadManual(); err != nil {
		return nil, err
	}
	if w.listWait, err = f.herdrListWait(); err != nil {
		return nil, err
	}
	environ := os.Environ()
	w.story = storyWire{c: c, slug: c.args[0], file: f.board + "/stories/" + c.args[0] + ".md", env: agentEnvMap(environ), environ: environ,
		fm:  frontmatter.Reader{Store: c.store, Board: f.board, ProjectDir: f.project},
		log: events.New(c.store, f.project, f.home, c.stderr), nameMax: limit, state: state,
		holder: strings.Join(append([]string{restartEntry}, c.args...), " ")}
	return w, nil
}

// deps is Restart's and Check's deps: each step restart_build ran.
func (w *restartWire) deps() restart.Deps {
	c, f := w.c, w.c.frame
	wait := restart.ReadWait(f.env[restartWaitVar], w.listWait)
	bound := restartBound(wait)
	lock := ladder.LockDir(f.project, w.story.slug)
	return restart.Deps{FM: w.story.fm, ReposDir: f.setting(reposDirKey), Kinds: f.agentKinds, NameMax: w.story.nameMax,
		EventsLog: f.eventsLog, HoldExit: holdFailed, AgentsLog: f.agentsLog, ResumeDir: w.resumeDir, LeadManual: w.leadManual,
		Wait: wait, Bound: bound, Repo: git.Repo{Stop: c.ctx}, Stderr: c.stderr,
		Lock:     func() bool { return dirlock.TakePid(c.store, lock, os.Getppid()) == nil },
		Unlock:   func() { _ = dirlock.ReleasePid(c.store, lock) },
		List:     func(ctx context.Context) ([]byte, error) { return herdr.Runner{Ctx: ctx, Group: true}.Agents(bound) },
		PRs:      restartPRs,
		StoryEnv: func(string) ([]string, error) { names, err := w.story.storyEnv(); return strings.Fields(names), err },
		Took:     w.took,
		Ready: func(slug, src, role string) error {
			_, err := restart.FreshReady(w.startDeps(), slug, src, role)
			return err
		},
		Resume: func(ctx context.Context, r restart.StartResumed) error { return restart.Resume(ctx, w.startDeps(), r) },
		Fresh: func(ctx context.Context, s restart.StartFresh, pr string) error {
			w.pr = pr
			return restart.Fresh(ctx, w.startDeps(), s)
		},
		Record: w.record, Out: w.out}
}

// restartBound is within's reading of wait: its seconds, a fraction too, and at least a second.
func restartBound(wait string) time.Duration {
	d, err := leadBasesSeconds(wait)
	if err != nil || d < time.Second {
		return time.Second
	}
	return d
}

// restartPRs is the PRs' read, as step_up_story makes it: origin's URL in src, then `gh pr list -R
// <url> --head story/<slug> --state all --json state,url,autoMergeRequest`, both under ctx, which the
// rules bound by the read wait. Their stderr is dropped, as bash's 2>/dev/null dropped it.
func restartPRs(ctx context.Context, src, slug string) ([]byte, error) {
	url, err := git.Repo{Stop: ctx}.Run(iface.GitCall{Dir: src, Bound: restartGitBound, Args: []string{"remote", "get-url", "origin"}})
	if err != nil || url.TimedOut || url.Code != 0 {
		return nil, errRestartPRs
	}
	got := gh.Host{Group: true}.Run(ctx, "pr", "list", "-R", strings.TrimRight(url.Stdout, "\n"), "--head", restartBranch+slug,
		"--state", "all", "--json", restartPRFields)
	if got.NoStart != nil || got.CutShort || got.Signal != 0 || got.Exit != 0 {
		return nil, errRestartPRs
	}
	return got.Stdout, nil
}

// took is restart_took: the session's log under CLAUDE_PROJECTS holds a user prompt. A log it cannot
// read or scan took none, as the subshell's 2>/dev/null and failure left it.
func (w *restartWire) took(session string) bool {
	p := w.c.frame.claudeProjects
	took, err := sessions.Sessions{Store: w.c.store, Projects: p}.TookPrompt(report.Logs{Store: w.c.store}.SessionLog(p, session, ""))
	return err == nil && took
}

// startDeps is Resume's, Fresh's and FreshReady's deps: each helper restart_resume and restart_fresh ran.
func (w *restartWire) startDeps() restart.StartDeps {
	c := w.c
	h := herdr.Runner{Ctx: c.ctx}
	return restart.StartDeps{Trusted: w.story.trusted,
		Claude: func() error { return startcheck.RequireClaude(h, "", w.story.env[startcheckPaneVar]) },
		Herdr:  w.herdrVersion, DropPane: w.dropPane, Pane: w.pane, EnvNames: w.envNames, CleanEnv: w.cleanEnv, ReadFile: c.store.ReadFile,
		Reopen: func(r resumestart.Reopen) error {
			signalsJobQuit() // as the _resume-start entry ran it for bash, so its herdr holds the signals bash's did
			return resumestart.Restart(resumestart.Deps{Starts: h, Panes: h, Nap: clock.Nap, Now: clock.Real, Warn: w.warn}, r)
		},
		Deliver: w.deliver, Late: w.late, Model: w.model,
		Policy: func(role string) (string, error) { return agentPolicy(c, role) },
		Goal:   func(_, src string) (string, error) { return w.story.goal(src) },
		Base:   w.story.base, Brief: w.brief, Start: w.start, SendGoal: w.sendGoal,
		Record: w.record, Now: clock.Real, Out: w.out, Warn: w.warn}
}

// herdrVersion is require_herdr_version, which once passed spares the fresh start its own check.
func (w *restartWire) herdrVersion() error {
	signalsJobQuit() // as _require-herdr-version ran it
	err := startcheck.RequireHerdrVersion(herdr.Runner{Ctx: w.c.ctx})
	w.herdrChecked = w.herdrChecked || err == nil
	return err
}

// dropPane is `rm -f PANE_DIR/<name>`: the last holder's pane record.
func (w *restartWire) dropPane(name string) error {
	dir, err := w.c.frame.paneDir()
	if err != nil {
		return err
	}
	if err := w.c.store.Remove(dir + "/" + name); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// pane is `pane="$(next_pane <tab> <wt> <slug>)"`: _next-pane's run, whose die, in that $( ), went to
// stderr alone, and set -e then ended restart with its exit.
func (w *restartWire) pane(tab, wt, slug string) (string, error) {
	f := w.c.frame
	lead, err := f.leadDir()
	if err != nil {
		return "", err
	}
	perTab, err := f.panesPerTab()
	if err != nil {
		return "", err
	}
	var out strings.Builder
	sub := w.story.sub(&out, w.c.stderr, f.project, w.story.state, lead, swarmsSep, perTab, "", tab, wt, slug)
	if code := nextPaneRun(sub, herdr.Runner{Ctx: w.c.ctx}, git.Repo{Stop: w.c.ctx}); code != 0 {
		return "", restartSaid{code: code}
	}
	return strings.TrimRight(out.String(), "\n"), nil
}

// envNames is `a="$(agent_env_names)"`, its warnings on stderr.
func (w *restartWire) envNames() ([]string, error) {
	var out strings.Builder
	if code := storyEnvAgentNames(w.story.sub(&out, w.c.stderr), w.story.environ); code != 0 {
		return nil, restartSaid{code: code}
	}
	return strings.Fields(out.String()), nil
}

// cleanEnv is `clean_env <pane> <name> <names> || exit 1`, with set exported first as local -x did:
// _clean-env's run, its die the command's.
func (w *restartWire) cleanEnv(pane, name string, names []string, set map[string]string) error {
	env := slices.Clone(w.story.environ)
	for k, v := range set {
		env = append(slices.DeleteFunc(env, func(kv string) bool { return strings.HasPrefix(kv, k+"=") }), k+"="+v)
	}
	s := *w.c
	s.args = []string{strconv.Itoa(os.Getpid()), pane, name, strings.Join(names, " ")}
	h := herdr.Runner{Ctx: w.c.ctx}
	if cleanEnvCmd(&s, startenv.Deps{Store: w.c.store, Shells: h, Panes: h, Nap: cleanEnvNap}, env) != 0 {
		return restartSaid{code: 1}
	}
	return nil
}

// deliver is `restart_run deliver_prompt <name> <file> <pane>`: the prompt sent and confirmed as
// _deliver-prompt sends it, its stderr shown as it comes and kept, a failure said there as its die
// was, in restart_run's subshell, which gave it no die file.
func (w *restartWire) deliver(name, text, pane string) restart.StartRun {
	signalsKeepBackground() // as _deliver-prompt ran it
	kept := &restartKept{to: w.c.stderr}
	err := w.prompt(w.story.sub(w.c.stdout, kept), name, text, pane)
	if err != nil {
		_, _ = fmt.Fprintln(kept, "swarm: "+err.Error())
	}
	return restart.StartRun{Stderr: kept.text(), Err: err}
}

// prompt is restartPrompt over herdr bound by the call's context.
func (w *restartWire) prompt(c *call, name, text, pane string) error {
	return restartPrompt(c, herdr.Runner{Ctx: c.ctx}, clock.Nap, name, text, pane)
}

// restartPrompt is prompt.Deliver of text to pane through h, with PROMPT_TIMEOUT_MS and SETTLE_READS
// from the frame and deliver_prompt's BRIEF_RETRIES and START_BACKOFF, confirmed by the text's first
// line. upgrade (upgrade.go) sends its prompts through it with the runner of its rounds.
func restartPrompt(c *call, h herdr.Runner, nap func(float64) error, name, text, pane string) error {
	ms, err := c.frame.promptTimeoutMs()
	if err != nil {
		return err
	}
	reads, err := c.frame.settleReads()
	if err != nil {
		return err
	}
	n, ok := deliverPromptNums(ms, reads)
	if !ok {
		return errors.New("restart: the prompt timeout " + ms + " and reads " + reads + " are not whole numbers, the timeout over 0")
	}
	d := deliverPromptDeps{agents: h, nap: nap, claude: func() ([]byte, error) { return h.ClaudeAgents(c.readCtx()) }}
	text = strings.TrimRight(text, "\n")
	return prompt.Deliver(deliverPromptWith(c, d, name, prompt.FirstLine([]byte(text))), prompt.DeliverArgs{Name: name, Target: pane,
		Text: text, Timeout: time.Duration(n[0]) * time.Millisecond, Reads: n[1], Retries: tellBriefRetries, Backoff: tellStartBackoff})
}

// late is `rung_late <slug> <model> <err> restart`, in process (step_up.go's stepUpLate).
func (w *restartWire) late(slug, model, stderr string) int {
	return stepUpLate(w.story.sub(w.c.stdout, w.c.stderr), rung.LateArgs{Slug: slug, Model: model, Stderr: stderr, Who: restartEntry})
}

// model is builder_model: the newest agents.tsv line's model for slug's builder, "" for none.
func (w *restartWire) model(slug string) string {
	data, _ := w.c.store.ReadFile(w.c.frame.agentsLog) // as the awk's 2>/dev/null: an unread log has no line
	return ladder.BuilderModel(string(data), slug, w.story.nameMax)
}

// brief is `handover_brief <slug> <src> <base> <trigger> <from> <to> > <prompt>`, STEP_PR its PR, at the
// command's own level, as the _handover-brief entry ran it: the builder's brief first (_brief's run, whose
// die is the command's), then internal/rung's Brief into the file, its folder made first. An events.tsv
// it cannot read, or a HEAD git cannot read, dies with exit 1 and one line.
func (w *restartWire) brief(b restart.StartBrief) error {
	c := w.c
	board, err := c.unblockBoard()
	if err != nil {
		return restartSaid{code: c.die(exitUsage, restartEntry+": "+err.Error())}
	}
	rows, err := stackedParentsRows(c)
	if err != nil {
		return errors.New(restartEntry + ": reading " + c.frame.eventsLog + ": " + err.Error())
	}
	var story bytes.Buffer
	s := *c
	s.args, s.stdin, s.stdout = []string{b.Slug, b.Src, b.Base}, nil, &story
	if code := briefEntry(&s); code != 0 {
		return restartSaid{code: code}
	}
	repo := git.Repo{Stop: c.ctx}
	step, _ := strconv.Atoi(c.frame.setting(stepUpFindingsKey)) // the setting's check holds it to a number
	d := rung.BriefDeps{Store: c.store, Repo: repo, Host: gh.Host{}, OpenPR: board.OpenPR,
		Story:   func(string, string, string) string { return story.String() },
		Diff:    func(wt, from, tree string) (string, string) { return rung.Diff(repo, wt, from, tree) },
		Project: c.frame.project, Board: c.frame.board, AgentsLog: c.frame.agentsLog, Events: rows, StepUpFindings: step}
	text, err := d.Brief(rung.BriefArgs{Slug: b.Slug, Src: b.Src, Base: b.Base, Trigger: b.Trigger, From: b.From, To: b.To,
		PR: w.pr, Agent: agentnames.Cut(b.Slug, w.story.nameMax)})
	if err != nil {
		return errors.New(restartEntry + ": " + err.Error())
	}
	if err := c.store.MkdirAll(filepath.Dir(b.Prompt)); err != nil {
		return err
	}
	return c.store.WriteFile(b.Prompt, []byte(text))
}

// start is `restart_run start_agent <tab> <slug> <wt> <role> <prompt> <slug> <names> <model>`: the
// agent entry's start, CLAUDE_CHECKED set by goal_preflight and HERDR_CHECKED as FreshReady left it,
// its stdout the command's and its stderr shown and kept, with no die file, as restart_run's subshell
// gave it none. stateCallLineVar is set while it runs, so the agents.tsv lock's holder names this command.
func (w *restartWire) start(a restart.StartArgs) restart.StartRun {
	r := start.Request{Command: restartEntry, Tab: a.Tab, Name: a.Slug, Cwd: a.Worktree, Role: a.Role, PromptFile: a.Prompt,
		PaneName: a.Slug, Names: strings.Join(a.Names, " "), Model: a.Model, ClaudeChecked: true, HerdrChecked: w.herdrChecked}
	was := os.Getenv(stateCallLineVar)
	_ = os.Setenv(stateCallLineVar, w.story.holder) // a name and a value Go accepts, so it cannot fail
	defer func() { _ = os.Setenv(stateCallLineVar, was) }()
	kept := &restartKept{to: w.c.stderr}
	var err error
	if code := agentStart(w.story.sub(w.c.stdout, kept), r, w.story.environ); code != 0 {
		err = errors.New("restart: " + a.Slug + ": start_agent exited " + strconv.Itoa(code))
	}
	return restart.StartRun{Stderr: kept.text(), Err: err}
}

// sendGoal is `printf '%s\n' <goal> > <file>` and then `(set -e; send_goal <slug> <file> brief <since>)`:
// its die goes to stderr alone, and Fresh warns of it. A goal file it cannot write is said there too.
func (w *restartWire) sendGoal(slug, cond, file string, since time.Time) error {
	if err := w.c.store.WriteFile(file, []byte(cond+"\n")); err != nil {
		_, _ = fmt.Fprintln(w.c.stderr, "swarm: restart: "+err.Error())
		return err
	}
	if sendGoal(w.story.sub(w.c.stdout, w.c.stderr, slug, file, goal.KindBrief, strconv.FormatInt(since.Unix(), 10), "")) != 0 {
		return errors.New("restart: " + slug + "'s /goal did not set")
	}
	return nil
}

// record is record_event: a log that cannot be written fails nothing.
func (w *restartWire) record(kind, target, outcome string) {
	_ = w.story.log.Append(clock.Real(), kind, target, outcome)
}

func (w *restartWire) out(line string)  { _, _ = fmt.Fprintln(w.c.stdout, line) }
func (w *restartWire) warn(line string) { _, _ = fmt.Fprintln(w.c.stderr, line) }

// restartKept passes each write on to its stderr, whatever that write does, and keeps a copy, as
// restart_run's tee kept RESTART_ERR.
type restartKept struct {
	to  io.Writer
	buf bytes.Buffer
}

func (k *restartKept) Write(p []byte) (int, error) {
	_, _ = k.to.Write(p)
	return k.buf.Write(p)
}

// text is what was kept, its trailing newlines cut as $(cat) cut them.
func (k *restartKept) text() string { return strings.TrimRight(k.buf.String(), "\n") }
