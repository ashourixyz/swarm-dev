// Package start is bash's start_agent (bin/lib/agents.sh): one agent in a fresh herdr pane with a clean
// environment (internal/startenv), started by herdr, reported with the command that resumes it, recorded
// in agents.tsv and sent its brief. The binary's agent and _start-agent entries (cmd/swarm/agent.go) run
// it.
package start

import (
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/agentenv"
	"github.com/redscaresu/swarm-dev/internal/agentnames"
	"github.com/redscaresu/swarm-dev/internal/agentrecord"
	"github.com/redscaresu/swarm-dev/internal/codexstart"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/nextpane"
	"github.com/redscaresu/swarm-dev/internal/prompt"
	"github.com/redscaresu/swarm-dev/internal/resumestart"
	"github.com/redscaresu/swarm-dev/internal/startcheck"
	"github.com/redscaresu/swarm-dev/internal/startenv"
	"github.com/redscaresu/swarm-dev/internal/trust"
)

// The kinds an agent runs as: the first word of policy's line.
const (
	kindClaude = "claude"
	kindCodex  = "codex"
)

const (
	// notFoundRetries is how many more times Start tries a herdr agent start that herdr refused because
	// it found no agent or pane yet (retryable), as it can under load (#688), and how many times the
	// brief goes again while herdr has sent nothing: bash's NOT_FOUND_RETRIES.
	notFoundRetries = 2
	// backoff is the seconds before the first such retry; each later one waits that much longer (3 s,
	// then 6 s): bash's START_BACKOFF.
	backoff = 3
	// closeBound bounds each herdr pane close, as startenv's does.
	closeBound = 10 * time.Second
	// gitBound bounds the git rev-parse that finds the repo a codex starts in.
	gitBound = 30 * time.Second
	// RetryEvent is the events.tsv command of the fresh-pane retry's line.
	RetryEvent = "start-retry"
	// notReady is herdr's code for a start whose agent did not get ready (it blocked on a dialog): its
	// pane may hold the name, so the next try is in a fresh pane.
	notReady = "agent_not_ready"
	// closeByHand ends a die line whose pane could not be closed.
	closeByHand = " could not be closed: close it by hand"
)

// ErrSaid is a failure Start has already said on stderr, as bash said it before its errexit ended the
// start: the caller exits 1 and writes no die line.
var ErrSaid = errors.New("start: said on stderr")

// Request is one start: start_agent's arguments and the caller's state it read.
type Request struct {
	Command                          string // the swarm.sh command that starts the agent, which a clash refusal names
	Tab, Name, Cwd, Role, PromptFile string
	PaneName                         string // the tab record's name for the pane; Name when empty
	Names                            string // the story's env: names, which the caller checked
	Model                            string // a step-up's rung, run in place of the policy's model; empty keeps it
	// OuterRetry is set by a caller that starts the agent again itself when a start runs nothing
	// (build_story and reviewagent's Start), so Start's own fresh-pane retry stays off and the two never nest.
	OuterRetry bool
	// PaneWorkspace is the workspace the pane opens in when the caller names one (internal/conduct's Start).
	PaneWorkspace string
	// ClaudeChecked and HerdrChecked say the caller's run already passed require_claude and
	// require_herdr_version, so Start checks neither again.
	ClaudeChecked, HerdrChecked bool
}

// Config is what the frame and swarm.sh's environment give a start.
type Config struct {
	Project, StateDir, LeadDir, PaneDir, ResumeDir string
	Shell, ClaudeJSON, CodexConfig, GhLog, GhShim  string
	Binary                                         string // the running swarm binary's absolute path, which the resume command starts
	Sep                                            string // WORKSPACE_SEP, between a project's label and the rest of a workspace label
	Pid, Pane, HerdrWorkspace                      string // the marker's pid, HERDR_PANE_ID and HERDR_WORKSPACE_ID
	Lead                                           bool   // the lead's own session asks for the pane (nextpane.LeadStarts)
	PerTab, NameMax, SettleReads                   int
	HerdrStart                                     time.Duration
	Timeouts                                       prompt.Timeouts
	AgentEnv, SubagentModel, CodexWeb              string // the agent_env, builder_subagent_model and codex_web settings
	BuilderRoles                                   []string
	Env                                            []string // swarm.sh's environment, as os.Environ gives it
	// Conductors tells whose a tab record's conductor line is, for the name clash check.
	Conductors agentnames.Conductors
}

// Deps is what Start runs through. Policy is the role's "<cli> <model> <effort>" line, or the error
// policy dies with; Session mints a Claude session id, or says why it cannot; FreeName, Record and Deliver are the steps whose
// reads the caller wires (agentnames' Deps, agentrecord's lock, deliver_prompt's session reads), each
// error a die line or ErrSaid.
type Deps struct {
	Store   iface.Store
	Repo    iface.Repo
	Runner  iface.AgentRunner
	Policy  func(role string) (string, error)
	Session func() (string, error)
	Names   agentnames.Deps
	Record  func(agentrecord.Agent) error
	Deliver func(name, line string) prompt.DeliverDeps
	Event   func(target, outcome string)
	// Quiet ignores SIGQUIT from here on when the run started from a background job, as each entry bash
	// ran after require_claude did (_require-herdr-version, _free-agent-name, _next-pane, _clean-env), so
	// the herdr each later step starts holds SIGINT and SIGQUIT ignored as it did. require_claude's own
	// herdr agent list kept SIGQUIT at its default, so Start calls it only after that check.
	Quiet  func()
	Now    func() time.Time
	Nap    func(seconds float64) error
	Sleep  func(time.Duration)
	Stdout io.Writer
	Stderr io.Writer
}

// agent is one start's state as it goes.
type agent struct {
	r                           Request
	name, kind, model, effort   string
	names, session, pane, brief string
	flags, resume, args         []string
}

// Start is start_agent: it prints "<name> <pane> <kind>:<model>:<effort>" on d.Stdout once the agent has
// its brief. Its error is the die line without "swarm: ", or ErrSaid.
func Start(d Deps, c Config, r Request) error {
	a := &agent{r: r, name: agentnames.Cut(r.Name, c.NameMax), session: "-", brief: r.PromptFile}
	if a.r.PaneName == "" {
		a.r.PaneName = r.Name
	}
	if !d.Store.IsFile(r.PromptFile) {
		return errors.New("no prompt file " + r.PromptFile)
	}
	steps := []func(Deps, Config, *agent) error{role, claudeCheck, quiet, claudeArgs, freeName, openPane, codexArgs, herdrStart,
		reportResume, record, deliver}
	for _, step := range steps {
		if err := step(d, c, a); err != nil {
			return err
		}
	}
	_, err := fmt.Fprintln(d.Stdout, a.name+" "+a.pane+" "+a.kind+":"+a.model+":"+a.effort)
	return err
}

// role reads the role's kind, model and effort (a rung's model in place), then the names every agent
// starts with: agent_env's that this session has, each it lacks warned of, then the caller's.
func role(d Deps, c Config, a *agent) error {
	line, err := d.Policy(a.r.Role)
	f := strings.Fields(line)
	if err != nil || len(f) != 3 {
		if err != nil {
			say(d, "swarm: "+err.Error())
		}
		return errors.New(a.name + ": swarm.sh policy " + a.r.Role + " gave no model and effort (see above); nothing was started")
	}
	a.kind, a.model, a.effort = f[0], f[1], f[2]
	if a.r.Model != "" {
		a.model = a.r.Model
	}
	names, missing := agentenv.AgentEnvNames(c.AgentEnv, c.Env)
	for _, n := range missing {
		say(d, "swarm: warning: agent_env: "+n+" is not set here, so the agent starts without it")
	}
	a.names = strings.Join(names, " ")
	if a.names != "" {
		a.names += " " // as bash's ${extra}${extra:+ }${names} joined them, a trailing blank and all
	}
	a.names += a.r.Names
	return nil
}

// claudeCheck is a Claude agent's first checks, before any pane opens so a refusal leaves none: Claude
// Code trusts the folder, and is new enough (unless the caller's run checked).
func claudeCheck(d Deps, c Config, a *agent) error {
	if a.kind != kindClaude {
		return nil
	}
	if err := trust.Require(d.Repo, d.Store, a.r.Cwd, c.ClaudeJSON); err != nil {
		return err
	}
	if a.r.ClaudeChecked {
		return nil
	}
	return startcheck.RequireClaude(d.Runner, "", c.Pane)
}

// quiet is Deps.Quiet, once require_claude has run.
func quiet(d Deps, _ Config, _ *agent) error {
	d.Quiet()
	return nil
}

// claudeArgs is a Claude agent's other check and its arguments: herdr is new enough (unless the caller's
// run checked), then a session id minted once, so a retry reuses it and agents.tsv holds it from the
// start, the flags, and the command that resumes the agent, which herdr must take.
func claudeArgs(d Deps, c Config, a *agent) error {
	if a.kind != kindClaude {
		return nil
	}
	if !a.r.HerdrChecked {
		if err := startcheck.RequireHerdrVersion(d.Runner); err != nil {
			return err
		}
	}
	session, err := d.Session()
	if err != nil {
		return errors.New(a.name + ": could not work out its session id and start flags (" + err.Error() + ")")
	}
	a.session = session
	a.flags = agentenv.ClaudeFlags(agentenv.Claude{Name: a.name, Role: a.r.Role, Model: a.model, Effort: a.effort,
		SubagentModel: c.SubagentModel, BuilderRoles: c.BuilderRoles})
	a.resume = agentenv.ResumeArgv(c.Binary, agentenv.RestoreFile(c.ResumeDir, a.session), a.session, a.flags)
	if why := agentenv.ResumeRefusal(a.resume); why != "" {
		return errors.New(a.name + ": herdr would refuse the command that resumes the agent after a restart: " + why)
	}
	a.args = append([]string{"--session-id", a.session}, a.flags...)
	return nil
}

// freeName refuses a start whose cut name another of the project's agents holds under another full
// name (startClash), then frees the name (agentnames.FreeNameUnclashed, which adds no herdr call) and
// drops its last holder's pane record, then writes a Claude agent's resume files once the name is free,
// so a start refused there leaves none, and the plan mark before the pane opens, so an agent whose start
// fails is still one its plan's attempt expects.
func freeName(d Deps, c Config, a *agent) error {
	if err := agentnames.FreeNameUnclashed(d.Names, a.name, startClash(d, c, a), c.Conductors); err != nil {
		return err
	}
	_ = d.Store.Remove(c.PaneDir + "/" + a.name) // rm -f: a record that is not there is the usual case
	if a.kind == kindClaude {
		lists, err := agentenv.Load()
		if err != nil {
			return err
		}
		if err := WriteResume(d.Store, lists, ResumeFiles{Name: a.name, Session: a.session, Names: a.names, GhLog: c.GhLog,
			Dir: c.ResumeDir, Project: c.Project, Shell: c.Shell, GhShim: c.GhShim, Argv: a.resume}); err != nil {
			say(d, "swarm: "+err.Error())
			return errors.New(a.name + ": could not write its resume files in " + c.ResumeDir)
		}
	}
	if codexstart.Mark(d.Store, c.Project, a.r.Tab, a.r.PaneName) != nil {
		say(d, "swarm: could not write "+codexstart.MarkPath(c.Project, a.r.Tab, a.r.PaneName)+
			", so wait --lead will not say if "+a.r.PaneName+" ends without its output")
	}
	return nil
}

// startClash is the start name_clash checks for this agent, naming the command in its refusal. A
// conductor's tab record holds the word conductor, not its name, so a conductor's start is checked under
// its full name, read from its tab as its holder's is (Conductors.Full).
func startClash(d Deps, c Config, a *agent) agentnames.Start {
	s := agentnames.Start{Command: a.r.Command, Name: a.r.Name, PaneName: a.r.PaneName, Max: c.NameMax}
	if s.PaneName == agentnames.ConductorRecord {
		s.Name, s.PaneName = c.Conductors.Full(d.Store, a.r.Tab), ""
	}
	return s
}

// openPane opens the agent's pane and sets its environment. With OuterRetry a shell that does not take
// it closes the pane and fails the start. Otherwise nothing starts this agent again, so a pane whose
// shell did not take it (a cold shell, runs herdr refused; #688) is closed and the start tried once more
// in a fresh pane, and a start-retry event says whether the fresh pane saved it. A pane that cannot be
// closed may still be open: no second pane then.
func openPane(d Deps, c Config, a *agent) error {
	if err := nextPaneFor(d, c, a); err != nil {
		return err
	}
	if a.r.OuterRetry {
		return cleanEnv(d, c, a)
	}
	first, err := tryEnv(d, c, a)
	if err != nil || first == "" {
		return err
	}
	first = strings.ReplaceAll(first, "\n", " ")
	if !closePane(d, a.pane) {
		return errors.New(first + " (and pane " + a.pane + closeByHand + ")")
	}
	say(d, "swarm: "+first+"; pane "+a.pane+" is closed, and the start is tried once more in a fresh pane")
	if nextPaneFor(d, c, a) != nil {
		d.Event(a.name, first+"; herdr could not open a fresh pane")
		return errors.New(a.name + ": the start was tried once more, but herdr could not open a fresh pane (see above)")
	}
	again, err := tryEnv(d, c, a)
	if err != nil {
		return err
	}
	if again != "" {
		if !closePane(d, a.pane) {
			again += " (and pane " + a.pane + closeByHand + ")"
		}
		d.Event(a.name, again)
		return errors.New(again)
	}
	d.Event(a.name, "ok ("+first+")")
	return nil
}

// nextPaneFor opens a fresh pane for the agent in its tab (next_pane), saying why on stderr when it
// cannot: ErrSaid then, as next_pane's die in a $(...) wrote no die line.
func nextPaneFor(d Deps, c Config, a *agent) error {
	deps := nextpane.Deps{Store: d.Store, Panes: d.Runner, Workspaces: d.Runner, Now: d.Now, Sleep: d.Sleep, Stderr: d.Stderr}
	pane, err := nextpane.NextPane(deps,
		nextpane.Request{Project: c.Project, StateDir: c.StateDir, LeadDir: c.LeadDir, Sep: c.Sep, PerTab: c.PerTab,
			PaneWorkspace: a.r.PaneWorkspace, HerdrWorkspace: c.HerdrWorkspace, Lead: c.Lead && a.r.PaneWorkspace == "",
			Tab: a.r.Tab, Cwd: a.r.Cwd, Name: a.r.PaneName})
	if err != nil {
		say(d, "swarm: "+err.Error())
		return ErrSaid
	}
	a.pane = pane
	return nil
}

// envStart is the agent's environment setup in its pane, in mode: swarm.sh's environment with
// SWARM_RESUME set to the Claude agent's resume command (empty for codex), which the launch wrapper
// passes on with every SWARM_ variable, so it is never on a command line.
func envStart(c Config, a *agent, mode string) startenv.Start {
	resume := ""
	if a.kind == kindClaude {
		resume = c.ResumeDir + "/" + a.session + ".argv"
	}
	env := make([]string, 0, len(c.Env)+1)
	for _, kv := range c.Env {
		if !strings.HasPrefix(kv, agentenv.SwarmResume+"=") {
			env = append(env, kv)
		}
	}
	return startenv.Start{Pid: c.Pid, Pane: a.pane, Name: a.name, Names: a.names, Mode: mode, Project: c.Project,
		Shell: c.Shell, Env: append(env, agentenv.SwarmResume+"="+resume)}
}

// cleanEnv sets the environment in the agent's pane, closing it and failing when the shell never takes it.
func cleanEnv(d Deps, c Config, a *agent) error {
	_, err := startenv.CleanEnv(startenv.Deps{Store: d.Store, Shells: d.Runner, Panes: d.Runner, Nap: napped(d)}, envStart(c, a, startenv.Close))
	return err
}

// tryEnv is cleanEnv's try mode: why the shell did not take the environment, or "" once it did. Any
// other failure is said on stderr (ErrSaid), as bash's try ran in a $(...) that wrote no die line.
func tryEnv(d Deps, c Config, a *agent) (string, error) {
	why, err := startenv.CleanEnv(startenv.Deps{Store: d.Store, Shells: d.Runner, Panes: d.Runner, Nap: napped(d)}, envStart(c, a, startenv.Try))
	if err != nil {
		say(d, "swarm: "+err.Error())
		return "", ErrSaid
	}
	return why, nil
}

// codexArgs is a pane codex's arguments, worked out once per start, so the web search line is said once:
// its sandbox (agentenv's CodexArgs: workspace-write rooted at a planning tab's output dir, made here, or
// read-only, with the repo it starts in trusted unless codex's config marks it untrusted), then the
// settings codexstart's Args gives, with the web search codex_web and the provider allow.
func codexArgs(d Deps, c Config, a *agent) error {
	if a.kind != kindCodex {
		return nil
	}
	dir := codexstart.OutDir(c.Project, a.r.Tab)
	if dir != "" {
		if err := d.Store.MkdirAll(dir); err != nil {
			say(d, "swarm: "+a.name+": could not make "+dir+": "+err.Error())
			return ErrSaid
		}
	}
	at := dir
	if at == "" {
		at = a.r.Cwd
	}
	root := ""
	res, err := d.Repo.Run(iface.GitCall{Dir: at, Bound: gitBound, Args: []string{"rev-parse", "--show-toplevel"}})
	if err == nil && res.Code == 0 && !res.TimedOut {
		root = strings.TrimRight(res.Stdout, "\n")
	}
	config, err := d.Store.ReadFile(c.CodexConfig)
	if err != nil {
		config = nil // no config marks nothing untrusted and names no provider
	}
	a.args = agentenv.CodexArgs(dir, root, root != "" && codexstart.Distrusts(string(config), root))
	provider := codexstart.Provider(string(config))
	if codexstart.SaysWhy(c.CodexWeb, provider) {
		say(d, "swarm: "+a.name+": codex starts with web search off, as its provider ("+provider+") cannot run it")
	}
	a.args = append(a.args, codexstart.Args(codexstart.WebSearch(c.CodexWeb, provider), a.effort)...)
	return nil
}

// herdrStart runs herdr agent start in the pane. A freshly split pane is not always an available shell
// yet (agent_pane_busy): it tries once more. A refusal that found no agent or pane (retryable) gets
// notFoundRetries in all, each after a longer nap and said on stderr in words that hold none of herdr's
// codes, as build_story and reviewagent's Start read those codes from this stderr. A start refused as not ready
// still holds the name in its pane, so that pane is closed and the next try opens a fresh one.
func herdrStart(d Deps, c Config, a *agent) error {
	out := ""
	for try := 1; ; try++ {
		if try > 1 && strings.Contains(out, notReady) {
			if !closePane(d, a.pane) {
				return errors.New(a.name + ": herdr refused the start as not ready (" + out + "), and pane " + a.pane +
					", which may hold the name," + closeByHand)
			}
			if err := nextPaneFor(d, c, a); err != nil {
				return err
			}
			if err := cleanEnv(d, c, a); err != nil {
				return err
			}
		}
		call := d.Runner.AgentStart(iface.AgentStartArgs{Name: a.name, Kind: a.kind, Pane: a.pane, Timeout: c.HerdrStart, Args: a.args})
		if call.Err == nil {
			return nil
		}
		out = said(call)
		if try > notFoundRetries || try > 1 && !retryable(out) {
			if !closePane(d, a.pane) {
				out += " (and pane " + a.pane + closeByHand + ")"
			}
			return errors.New(a.name + ": herdr could not start the agent: " + out)
		}
		if retryable(out) {
			say(d, fmt.Sprintf("swarm: %s: herdr found no agent or pane to start it in; trying again in %d s (try %d of %d)",
				a.name, backoff*try, try+1, notFoundRetries+1))
		}
		_ = d.Nap(float64(backoff * try)) // bin/swarm.sh checked the scale at startup
	}
}

// reportResume reports a Claude agent's whole resume command to herdr as soon as herdr has started it:
// herdr resumes a Claude pane with `claude --resume <id>` alone, which drops every flag, the guards
// included. The agent has done nothing yet, so a refusal closes its pane and stops the start.
func reportResume(d Deps, _ Config, a *agent) error {
	if a.kind != kindClaude {
		return nil
	}
	call := resumestart.Report(d.Runner, d.Now, a.pane, a.session, a.resume)
	if call.Err == nil {
		return nil
	}
	out := said(call)
	if !closePane(d, a.pane) {
		out += " (and pane " + a.pane + closeByHand + ")"
	}
	return errors.New(a.name + ": herdr did not take the command that resumes the agent, so a restart would drop its guards: " + out)
}

// record writes the agent's agents.tsv line before the brief, so an agent whose brief is not taken up
// is still on record. A planning codex works in its output dir, so its brief is rewritten under
// STATE_DIR to say where the brief's relative paths start.
func record(d Deps, c Config, a *agent) error {
	rec := agentrecord.Agent{Role: a.r.Role, Name: a.name, Kind: a.kind, Model: a.model, Effort: a.effort, Session: a.session}
	if err := d.Record(rec); err != nil {
		return err
	}
	dir := codexstart.OutDir(c.Project, a.r.Tab)
	if a.kind != kindCodex || dir == "" {
		return nil
	}
	text, err := d.Store.ReadFile(a.r.PromptFile)
	if err == nil {
		err = d.Store.MkdirAll(c.StateDir)
	}
	a.brief = c.StateDir + "/brief-" + a.name + ".md"
	if err == nil {
		head := "The project is " + c.Project + "; every relative path below is relative to it. You can write only in " + dir + ".\n\n"
		err = d.Store.WriteFile(a.brief, append([]byte(head), text...))
	}
	if err != nil {
		say(d, "swarm: "+a.name+": could not write its brief "+a.brief+": "+err.Error())
		return ErrSaid
	}
	return nil
}

// deliver sends the brief and waits for the agent to take it up (prompt.Deliver), with notFoundRetries
// for a send herdr refused as finding no agent. Fable's brief gets SLOW_PROMPT_TIMEOUT_MS in all
// (prompt.FableReads).
func deliver(d Deps, c Config, a *agent) error {
	data, err := d.Store.ReadFile(a.brief)
	if err != nil {
		return errors.New("_deliver-prompt: reading the prompt: " + err.Error())
	}
	// bash's $(cat) dropped a NUL with a warning, and herdr's argv could not hold one.
	text := strings.TrimRight(strings.ReplaceAll(string(data), "\x00", ""), "\n")
	return prompt.Deliver(d.Deliver(a.name, prompt.FirstLine(data)), prompt.DeliverArgs{Name: a.name, Target: a.pane, Text: text,
		Timeout: time.Duration(c.Timeouts.PromptMs) * time.Millisecond, Reads: prompt.FableReads(a.model, c.SettleReads, c.Timeouts),
		Retries: notFoundRetries, Backoff: backoff})
}

// retryable is start_retryable with no state: a line of out holds one of herdr's texts for a start that
// found nothing to start in (pane_not_found or `pane <id> not found`, a shell that did not take the
// environment, agent_not_found), so another try loses nothing. Line by line, so words from two lines
// never make one of them.
func retryable(out string) bool {
	if strings.Contains(out, "may or may not have the brief") || strings.Contains(out, "herdr sent it the brief") ||
		strings.Contains(out, "reply to the brief could not be read") {
		return false
	}
	for _, l := range strings.Split(out, "\n") {
		if strings.Contains(l, "pane_not_found") || paneNotFound(l) || strings.Contains(l, "agent_not_found") ||
			strings.Contains(l, "the pane's shell did not take the agent's environment") {
			return true
		}
	}
	return false
}

// paneNotFound is start_retryable's `(^|[^[:alnum:]_])pane [^[:space:]]+ not found` over one line.
func paneNotFound(l string) bool {
	for i := 0; ; {
		j := strings.Index(l[i:], "pane ")
		if j < 0 {
			return false
		}
		at := i + j
		i = at + 1
		if at > 0 && isWord(l[at-1]) {
			continue
		}
		id, rest, ok := strings.Cut(l[at+len("pane "):], " ")
		if ok && id != "" && !strings.ContainsAny(id, "\t\v\f\r") && strings.HasPrefix(rest, "not found") {
			return true
		}
	}
}

// isWord is [[:alnum:]_] for one byte.
func isWord(b byte) bool {
	return b == '_' || b >= '0' && b <= '9' || b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z'
}

// said is what herdr printed, its streams as bash's 2>&1 kept them (resumestart.Out), or, when it printed
// nothing, its exit, so a die line never ends on an empty reason.
func said(call iface.HerdrCall) string {
	if out := resumestart.Out(call); out != "" {
		return out
	}
	return fmt.Sprintf("herdr exited %d and printed nothing", call.Exit)
}

// closePane closes pane, reporting whether herdr did.
func closePane(d Deps, pane string) bool {
	_, _, err := d.Runner.PaneClose(pane, closeBound)
	return err == nil
}

// napped is d.Nap with its error dropped, as startenv takes it: bin/swarm.sh checked the scale at startup.
func napped(d Deps) func(float64) {
	return func(s float64) { _ = d.Nap(s) }
}

// say writes line to stderr; a stderr that fails to take it leaves the start as it is, as bash's echo did.
func say(d Deps, line string) { _, _ = fmt.Fprintln(d.Stderr, line) }

// ResumeFiles are the two files WriteResume writes for one Claude session: what herdr runs to resume the
// agent after a restart, and the restore data that command reads.
type ResumeFiles struct {
	Name, Session, Names, GhLog, Dir, Project, Shell, GhShim string
	Argv                                                     []string
}

// WriteResume makes f.Dir, as mkdir -p makes it, then writes the session's restore data (agentenv's
// RestoreFile, EncodeRestore's text) and then <session>.argv, f.Argv one argument a line, each through
// WritePrivate, so 0600 whatever the umask. The data goes first, so no .argv names a file that is not
// there. The paths are joined as bash joined them, never cleaned, so RESUME_DIR's own spelling stays.
func WriteResume(st iface.Store, lists agentenv.Lists, f ResumeFiles) error {
	base := f.Dir + "/" + f.Session
	data, err := agentenv.EncodeRestore(lists.RestoreData(agentenv.Restore{Names: f.Names, Project: f.Project, Resume: base + ".argv",
		Shell: f.Shell, Zdotdir: base + ".zdotdir", Name: f.Name, GhLog: f.GhLog, GhShim: f.GhShim}))
	if err != nil {
		return err
	}
	if err := st.MkdirAll(f.Dir); err != nil {
		return err
	}
	if err := st.WritePrivate(agentenv.RestoreFile(f.Dir, f.Session), data); err != nil {
		return err
	}
	return st.WritePrivate(base+".argv", []byte(strings.Join(f.Argv, "\n")+"\n"))
}
