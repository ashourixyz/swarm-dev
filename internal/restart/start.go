// Package restart is swarm.sh restart: a builder whose pane is gone started again, by its Claude
// session reopened or as a fresh builder, as bin/lib/lifecycle.sh's restart_build did. The restart entry
// (cmd/swarm/restart.go) runs it.
package restart

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/boardstate"
	"github.com/redscaresu/swarm-dev/internal/resumestart"
)

const (
	// startReopenTimeout is herdr's --timeout for a resumed session's start, restart_resume's 60000 ms.
	startReopenTimeout = 60 * time.Second
	// startTurnWarning is in deliver_prompt's stderr when herdr sent a prompt but did not show the turn
	// start, the one case Settle reads the builder again.
	startTurnWarning = "herdr did not show the turn start"
	// startResumeVar is the variable the clean environment sets to the resume command's file, so the
	// new pane's hooks know the session was resumed.
	startResumeVar = "SWARM_RESUME"
)

// StartRun is a start's end: its stderr, kept in memory as restart_run kept it in RESTART_ERR, and its
// failure (RESTART_RC not 0), nil once it exited 0.
type StartRun struct {
	Stderr string
	Err    error
}

// StartDeps is what Resume, Fresh and FreshReady run, each one of bash's helpers. A func that refuses
// returns its die line, without the "swarm: " the wiring adds, and the caller returns it as it is.
type StartDeps struct {
	Trusted   func(wt string) error                      // require_trusted
	Claude    func() error                               // require_claude
	Herdr     func() error                               // require_herdr_version
	DropPane  func(name string) error                    // rm -f PANE_DIR/<name>
	Pane      func(tab, wt, slug string) (string, error) // next_pane
	EnvNames  func() ([]string, error)                   // agent_env_names
	CleanEnv  func(pane, name string, names []string, set map[string]string) error
	ReadFile  func(path string) ([]byte, error)
	Reopen    func(r resumestart.Reopen) error // resumestart's Restart, its Deps bound
	Deliver   func(name, text, pane string) StartRun
	Late      func(slug, model, stderr string) int   // rung_late <slug> <model> <stderr> restart: 0, 1 or 2
	Model     func(slug string) string               // builder_model
	Policy    func(role string) (string, error)      // swarm.sh policy <role>'s line
	Goal      func(slug, src string) (string, error) // goal_preflight's PREFLIGHT_GOAL
	Base      func(src string) (string, error)       // base_for
	Brief     func(b StartBrief) error               // handover_brief > <prompt>
	Start     func(s StartArgs) StartRun             // start_agent
	SendGoal  func(slug, goal, file string, since time.Time) error
	Record    func(kind, target, outcome string) // record_event
	Now       func() time.Time
	Out, Warn func(line string)
}

// StartResumed is restart_resume's input: the story, its builder's agent name, the tab its pane goes in,
// its worktree, the agents.tsv session (the resume command's file is <ResumeDir>/<Session>.argv), the
// Claude session id to reopen and the story's env: names.
type StartResumed struct {
	Slug, Name, Tab, Worktree, ResumeDir, Session, ID string
	Names                                             []string
}

// StartFresh is restart_fresh's input: the story, its builder's agent name, the tab, the repo, the role and
// model the last build ran on, manual for a restart out of manual mode, the brief's path
// (.swarm/briefs/<slug>.md) and the story's env: names.
type StartFresh struct {
	Slug, Name, Tab, Src, Role, Model, Prompt string
	Manual                                    bool
	Names                                     []string
}

// StartBrief is handover_brief's arguments, and the file it goes to.
type StartBrief struct{ Slug, Src, Base, Trigger, From, To, Prompt string }

// StartArgs is start_agent's arguments: <tab> <slug> <wt> <role> <prompt> <slug> <names> <model>.
type StartArgs struct {
	Tab, Slug, Worktree, Role, Prompt, Model string
	Names                                    []string
}

// StartReady is what FreshReady read: the /goal goal_preflight made (empty with goal off) and the base.
type StartReady struct{ Goal, Base string }

// Resume is restart_resume: reopen r's Claude session in a new pane in its tab, tell it why, and
// Settle. A stop during the prompt's delivery is returned as the failure.
func Resume(ctx context.Context, d StartDeps, r StartResumed) error {
	argv := r.ResumeDir + "/" + r.Session + ".argv"
	for _, check := range []func() error{func() error { return d.Trusted(r.Worktree) }, d.Claude, d.Herdr,
		func() error { return d.DropPane(r.Name) }} {
		if err := check(); err != nil {
			return err
		}
	}
	pane, err := d.Pane(r.Tab, r.Worktree, r.Slug)
	if err != nil {
		return err
	}
	names, err := d.EnvNames()
	if err != nil {
		return err
	}
	if err := d.CleanEnv(pane, r.Name, append(names, r.Names...), map[string]string{startResumeVar: argv}); err != nil {
		return err
	}
	data, err := d.ReadFile(argv)
	if err != nil {
		return errors.New("_resume-start: reading the resume command: " + err.Error())
	}
	if err := d.Reopen(resumestart.Reopen{Name: r.Name, Pane: pane, Session: r.ID, Timeout: startReopenTimeout,
		Argv: strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")}); err != nil {
		return err
	}
	run := d.Deliver(r.Name, startCarryOn(r), pane)
	if err := context.Cause(ctx); err != nil {
		return err
	}
	if run.Err != nil {
		return errors.New("restart: " + r.Name + "'s session " + r.ID + " is open in pane " + pane +
			", but it was not told to carry on: tell it (swarm.sh tell " + r.Slug + " resume <file>)")
	}
	return Settle(d, r.Slug, d.Model(r.Slug), run.Stderr, "it may not have taken up the prompt to carry on: read it (herdr agent read "+
		r.Name+") and, if it sits idle, tell it to carry on (swarm.sh tell "+r.Slug+" resume <file>)")
}

// startCarryOn is the prompt a resumed builder gets, word for word as restart_resume's.
func startCarryOn(r StartResumed) string {
	return "swarm.sh restart reopened this session in a new pane: your last one was gone, and with it any background command, " +
		"subagent or monitor you had running (a wait-pr, a codex-review). You are in the same worktree, " + r.Worktree +
		", on story/" + r.Slug + ". Check git status and your PR, start again any wait you still need, and carry on where you stopped.\n"
}

// Fresh is restart_fresh: FreshReady, the brief, the start, Settle, then the restart line, the
// stdout line and the /goal. A stop during the start is returned as the failure, with nothing logged.
func Fresh(ctx context.Context, d StartDeps, f StartFresh) error {
	how, trigger, tail := "no session to resume", "restart", ""
	if f.Manual {
		how, trigger, tail = "out of manual mode", "restart-manual", ", out of manual mode"
	}
	ready, err := FreshReady(d, f.Slug, f.Src, f.Role)
	if err != nil {
		return err
	}
	wt := boardstate.WorktreeFor(f.Src, f.Slug)
	if err := d.Brief(StartBrief{Slug: f.Slug, Src: f.Src, Base: ready.Base, Trigger: trigger, From: f.Model, To: f.Model, Prompt: f.Prompt}); err != nil {
		return err
	}
	since := d.Now()
	run := d.Start(StartArgs{Tab: f.Tab, Slug: f.Slug, Worktree: wt, Role: f.Role, Prompt: f.Prompt, Model: f.Model, Names: f.Names})
	if err := context.Cause(ctx); err != nil {
		return err
	}
	if run.Err != nil {
		return errors.New("restart: " + f.Slug + "'s fresh builder did not start cleanly (see above); if herdr lists it, read it (herdr agent read " +
			f.Name + ") and, with no brief taken up, send " + f.Prompt + " (swarm.sh tell " + f.Slug + " nudge " + f.Prompt + ")")
	}
	if err := Settle(d, f.Slug, f.Model, run.Stderr, "read it (herdr agent read "+f.Name+") and, if it sits idle with no brief, send it (swarm.sh tell "+
		f.Slug+" nudge "+f.Prompt+")"); err != nil {
		return err
	}
	d.Record("restart", f.Slug, "ok (fresh on "+f.Model+": "+how+")")
	d.Out("restarted: " + f.Slug + ", a fresh " + f.Role + " builder on " + f.Model + " in " + wt + tail)
	if ready.Goal == "" {
		return nil
	}
	file := strings.TrimSuffix(f.Prompt, ".md") + ".goal.md"
	if d.SendGoal(f.Slug, ready.Goal, file, since) != nil {
		d.Warn("swarm: " + f.Slug + ": restarted, and its builder runs, but its /goal did not set (see above): send " + file + " as its /goal by hand")
	}
	return nil
}

// FreshReady is restart_fresh_ready: Fresh's refusals, before anything starts, which restart's
// check mode runs too. A role nothing starts now, a /goal Claude Code cannot run, for a Claude builder a
// worktree Claude Code does not trust or a herdr too old, and a base that cannot be read.
func FreshReady(d StartDeps, slug, src, role string) (StartReady, error) {
	line, err := d.Policy(role)
	if err != nil {
		return StartReady{}, errors.New("restart: " + slug + "'s last build ran as " + role + ", a role nothing starts now; nothing was started")
	}
	goal, err := d.Goal(slug, src)
	if err != nil {
		return StartReady{}, err
	}
	if kind, _, _ := strings.Cut(line, " "); kind == "claude" {
		if err := d.Trusted(boardstate.WorktreeFor(src, slug)); err != nil {
			return StartReady{}, err
		}
		if err := d.Herdr(); err != nil {
			return StartReady{}, err
		}
	}
	base, err := d.Base(src)
	if err != nil {
		return StartReady{}, errors.New("restart: origin's default branch could not be read (see above); nothing was started")
	}
	return StartReady{Goal: goal, Base: base}, nil
}

// Settle is restart_settle: after a start or prompt that exited 0 with deliver_prompt's warning that
// herdr did not show the turn start in stderr, read the builder once more (Late). Unless it took the
// prompt up after all, give the die line with what to do; its pane is kept.
func Settle(d StartDeps, slug, model, stderr, what string) error {
	if !strings.Contains(stderr, startTurnWarning) {
		return nil
	}
	late := d.Late(slug, model, stderr)
	if late == 0 {
		d.Out("restart: " + slug + "'s builder took up its prompt after all")
		return nil
	}
	unsure := ""
	if late == 2 {
		unsure = " (herdr could not say)"
	}
	return errors.New("restart: " + slug + "'s builder runs in its pane, but herdr does not show that it took up its prompt" + unsure + "; " + what)
}
