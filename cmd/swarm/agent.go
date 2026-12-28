package main

import (
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/herdr"
	"github.com/redscaresu/swarm-dev/internal/agentenv"
	"github.com/redscaresu/swarm-dev/internal/agentnames"
	"github.com/redscaresu/swarm-dev/internal/agentrecord"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/events"
	"github.com/redscaresu/swarm-dev/internal/nextpane"
	"github.com/redscaresu/swarm-dev/internal/policy"
	"github.com/redscaresu/swarm-dev/internal/prompt"
	"github.com/redscaresu/swarm-dev/internal/start"
)

const (
	// agentEntry is `swarm.sh agent`, the command its clash refusal names.
	agentEntry = "agent"
	// agentStartEntry is the entry bash's start_agent runs, which a clash refusal names when no call line
	// names the command.
	agentStartEntry = "_start-agent"
	// agentUsage starts the line a _start-agent run with the wrong arguments dies with.
	agentUsage = "_start-agent takes <claude-checked> <herdr-checked> <outer-retry> <pane-workspace> <tab> <name> <cwd> <role> <prompt-file> [pane-name] [env-names] [model]"
	// agentFixedArgs is how many arguments _start-agent takes before its three optional ones.
	agentFixedArgs = 9
	// agentOptionalArgs is how many it may take after them.
	agentOptionalArgs = 3
	// agentCmdArgs is how many arguments `swarm.sh agent` reads: <tab> <name> <cwd> <role> <prompt-file>
	// [pane-name]. bash's agent_cmd read no more, and left any others unread.
	agentCmdArgs = 6
	// agentHerdrEnv is the variable herdr sets to 1 in its panes, which require_herdr reads.
	agentHerdrEnv = "HERDR_ENV"
	// agentPinVar names the seam a test sets to give every Claude start one session id. Only tests set it.
	agentPinVar = "SWARM_SESSION_PIN"
	// agentCodexHome is codex's own folder, ~/.codex when unset, which holds its config.toml.
	agentCodexHome = "CODEX_HOME"
)

// agentUUIDRE is a session id's form: a UUID in lower case, as python3's str(uuid.uuid4()) wrote it. A
// pin of another form, which could name a file outside RESUME_DIR, is refused.
var agentUUIDRE = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

func init() {
	// `swarm.sh agent`, in place of bash's agent_cmd.
	register(agentEntry, entry{needsFrame: true, run: func(c *call) int { return agentCmd(c, os.Environ()) }})
	// bash's start_agent (bin/lib/agents.sh) runs it; its two callers, start_rung and codex_fallback, are Go now.
	// The story, review-agent, conduct and restart entries run agentStart in process.
	register(agentStartEntry, entry{needsFrame: true, run: func(c *call) int { return agentStartCmd(c, os.Environ()) }})
}

// agentCmd is `swarm.sh agent <tab> <name> <cwd> <role> <prompt-file> [pane-name]`, bash's agent_cmd: it
// dies unless it runs in a herdr pane (require_herdr), takes the story's env: names (storyEnvNames) when
// it starts a builder of a story on the board (<name> the story's slug and <role> one of BUILDER_ROLES),
// as a conductor's restart of a stacked child does, and refuses, starting nothing, when another agent of
// this project runs under <name>'s agent name (name_clash). Then it starts the agent (agentStart).
func agentCmd(c *call, environ []string) int {
	a := make([]string, agentCmdArgs)
	copy(a, c.args)
	if os.Getenv(agentHerdrEnv) != "1" {
		return c.die(1, "not running inside a herdr pane (HERDR_ENV != 1)")
	}
	r := start.Request{Command: agentEntry, Tab: a[0], Name: a[1], Cwd: a[2], Role: a[3], PromptFile: a[4], PaneName: a[5]} // outcome-scan: ok the entry's arguments; this line reads no file's columns
	if r.PaneName == "" {
		r.PaneName = r.Name
	}
	story := c.frame.board + "/stories/" + r.Name + ".md"
	if c.store.IsFile(story) && slices.Contains(strings.Fields(c.frame.builderRoles), r.Role) {
		l, err := agentenv.Load()
		if err == nil {
			r.Names, err = storyEnvNames(c, l, story, environ)
		}
		if err != nil {
			return c.die(1, err.Error())
		}
	}
	if r.Name != "" {
		if code, ok := agentClash(c, r); !ok {
			return code
		}
	}
	return agentStart(c, r, environ)
}

// agentClash is name_clash agent <name> <pane-name>: false with the run's exit code once it has died
// with the refusal, or an AGENT_NAME_MAX that is no whole number.
func agentClash(c *call, r start.Request) (int, bool) {
	state, err := c.frame.stateDir()
	if err != nil {
		return c.die(exitUsage, "agent: "+err.Error()), false
	}
	limit, err := strconv.Atoi(c.frame.agentNameMax)
	if err != nil || limit < 0 {
		return c.die(exitUsage, "agent: the frame's AGENT_NAME_MAX is "+strconv.Quote(c.frame.agentNameMax)+", not a whole number"), false
	}
	list, _ := herdr.Runner{}.Agents(freeNameWait) // a failed list reads as none, as name_clash's || true did
	s := agentnames.Start{Command: agentEntry, Name: r.Name, PaneName: r.PaneName, Max: limit}
	if line := agentnamesClashLine(c, state, s, list); line != "" {
		return c.die(1, line), false
	}
	return 0, true
}

// agentStartCmd is the _start-agent entry, which bash's start_agent runs as `binary_run _start-agent
// <claude-checked> <herdr-checked> <outer-retry> <pane-workspace> <tab> <name> <cwd> <role>
// <prompt-file> [pane-name] [env-names] [model]`: the first three are CLAUDE_CHECKED, HERDR_CHECKED and
// OUTER_START_RETRY, each 1 or empty, and <pane-workspace> is PANE_WORKSPACE, so the start sees its
// caller's as start_agent did. An empty [pane-name] is <name>. Other arguments exit exitUsage.
// SWARM_CALL_LINE, which start_agent sets to its CALL_LINE, names the agents.tsv lock's holder.
func agentStartCmd(c *call, environ []string) int {
	n := len(c.args)
	if n < agentFixedArgs || n > agentFixedArgs+agentOptionalArgs {
		return c.die(exitUsage, agentUsage+", and was given "+strconv.Itoa(n)+" argument(s)")
	}
	a := make([]string, agentFixedArgs+agentOptionalArgs)
	copy(a, c.args)
	r := start.Request{ClaudeChecked: a[0] != "", HerdrChecked: a[1] != "", OuterRetry: a[2] != "", PaneWorkspace: a[3],
		Tab: a[4], Name: a[5], Cwd: a[6], Role: a[7], PromptFile: a[8], PaneName: a[9], Names: a[10], Model: a[11]} // outcome-scan: ok the entry's arguments; this line reads no file's columns
	if r.PaneName == "" {
		r.PaneName = r.Name
	}
	// SWARM_CALL_LINE hands the record's lock its holder's command (stateHolderCommand), as record_agent
	// handed it to _record-agent alone: the agent's environment never had it. Its first word is the
	// swarm.sh command a clash refusal names.
	kept := environ[:0:0]
	for _, kv := range environ {
		if line, ok := strings.CutPrefix(kv, stateCallLineVar+"="); ok {
			r.Command = agentCommand(line)
			continue
		}
		kept = append(kept, kv)
	}
	if r.Command == "" {
		r.Command = agentCommand("")
	}
	return agentStart(c, r, kept)
}

// agentCommand is the swarm.sh command a call line runs, its first word, or agentStartEntry when it
// names none (a _start-agent run with no SWARM_CALL_LINE).
func agentCommand(line string) string {
	if f := strings.Fields(line); len(f) > 0 {
		return f[0]
	}
	return agentStartEntry
}

// agentStart runs start.Start for r over herdr, git and the store, with the frame's paths and limits
// and environ, swarm.sh's environment. It exits 0 once the agent has its brief; 1 on a failure, after its
// die line (none for start.ErrSaid, already said); exitUsage for a frame it cannot read. Started with SIGINT
// ignored (codex-review's fallback, as codex_fallback's background job was), it ignores SIGQUIT too (signalsJobQuit, start.Deps' Quiet) once
// the Claude Code check has run, so each herdr it starts holds the signals bash's did. Its herdr and
// claude calls run under the call's context, when it has one (step-up's stop), so its end kills the
// call in flight and starts no other.
func agentStart(c *call, r start.Request, environ []string) int {
	cfg, err := agentConfig(c, r, environ)
	if err != nil {
		return c.die(exitUsage, "agent: "+err.Error())
	}
	names, err := freeNameDeps(c)
	if err != nil {
		return c.die(exitUsage, "agent: "+err.Error())
	}
	h := herdr.Runner{Ctx: c.ctx}
	log := events.New(c.store, c.frame.project, c.frame.home, c.stderr)
	promptDeps := deliverPromptDeps{agents: h, nap: clock.Nap, claude: func() ([]byte, error) {
		return h.ClaudeAgents(c.readCtx())
	}}
	d := start.Deps{Store: c.store, Repo: git.Repo{}, Runner: h, Names: names,
		Policy:  func(role string) (string, error) { return agentPolicy(c, role) },
		Session: func() (string, error) { return agentSession(environ) },
		Record:  func(a agentrecord.Agent) error { return recordAgentFor(c, a) },
		Deliver: func(name, line string) prompt.DeliverDeps { return deliverPromptWith(c, promptDeps, name, line) },
		Event: func(target, outcome string) {
			_ = log.Append(clock.Real(), start.RetryEvent, target, outcome) // as record_event: a log that cannot be written fails nothing
		},
		Quiet: signalsJobQuit, Now: clock.Real, Nap: clock.Nap, Sleep: clock.Sleep, Stdout: c.stdout, Stderr: c.stderr}
	err = start.Start(d, cfg, r)
	switch {
	case err == nil:
		return 0
	case errors.Is(err, start.ErrSaid):
		return 1
	}
	return c.die(1, err.Error())
}

// agentConfig is start.Config from the frame and environ.
func agentConfig(c *call, r start.Request, environ []string) (start.Config, error) {
	f := c.frame
	cfg := start.Config{Project: f.project, GhShim: f.home + "/bin/gh-shim", Sep: swarmsSep, Pid: strconv.Itoa(os.Getpid()),
		AgentEnv: f.setting("agent_env"), SubagentModel: f.setting("builder_subagent_model"), CodexWeb: f.setting(codexWebSetting),
		BuilderRoles: strings.Fields(f.builderRoles), Env: environ, Conductors: agentnamesConductors(c)}
	env := agentEnvMap(environ)
	cfg.GhLog, cfg.Pane, cfg.HerdrWorkspace = env[agentenv.SwarmGhLog], env["HERDR_PANE_ID"], env["HERDR_WORKSPACE_ID"]
	codexHome := env[agentCodexHome]
	if codexHome == "" {
		codexHome = env["HOME"] + "/.codex"
	}
	cfg.CodexConfig = codexHome + "/config.toml"
	var err error
	for _, s := range []struct {
		to  *string
		get func() (string, error)
	}{{&cfg.StateDir, f.stateDir}, {&cfg.LeadDir, f.leadDir}, {&cfg.PaneDir, f.paneDir}, {&cfg.ResumeDir, f.resumeDir}, {&cfg.Binary, os.Executable},
		{&cfg.Shell, f.agentShell}, {&cfg.ClaudeJSON, f.claudeJSON}} {
		if *s.to, err = s.get(); err != nil {
			return cfg, err
		}
	}
	if err := agentNumbers(f, &cfg); err != nil {
		return cfg, err
	}
	if r.PaneWorkspace == "" {
		cfg.Lead = nextpane.LeadStarts(git.Repo{}, c.store, nextpane.LeadEnv{HerdrEnv: env[agentHerdrEnv], Socket: env["HERDR_SOCKET_PATH"],
			Home: f.home, Cwd: env["PWD"], Agent: env[agentenv.SwarmAgent], GhCaller: env[agentenv.SwarmGhCaller], Project: env[agentenv.SwarmProject]})
	}
	return cfg, nil
}

// agentNumbers reads the frame's whole numbers into cfg: PANES_PER_TAB and PROMPT_TIMEOUT_MS (each over
// 0), AGENT_NAME_MAX, SETTLE_READS, HERDR_START_MS and SLOW_PROMPT_TIMEOUT_MS, and PROMPT_TIMEOUT_SET.
func agentNumbers(f frame, cfg *start.Config) error {
	var startMs, promptMs, slow int
	for _, n := range []struct {
		name string
		to   *int
		get  func() (string, error)
		min  int
	}{{"PANES_PER_TAB", &cfg.PerTab, f.panesPerTab, 1}, {"PROMPT_TIMEOUT_MS", &promptMs, f.promptTimeoutMs, 1},
		{"AGENT_NAME_MAX", &cfg.NameMax, func() (string, error) { return f.agentNameMax, nil }, 0},
		{"SETTLE_READS", &cfg.SettleReads, f.settleReads, 0}, {"HERDR_START_MS", &startMs, f.herdrStartMs, 0},
		{"SLOW_PROMPT_TIMEOUT_MS", &slow, f.slowPromptTimeoutMs, 0}} {
		v, err := n.get()
		if err != nil {
			return err
		}
		if *n.to, err = strconv.Atoi(v); err != nil || *n.to < n.min {
			return fmt.Errorf("the frame's %s is %q, not a whole number of at least %d", n.name, v, n.min)
		}
	}
	set, err := f.promptTimeoutSet()
	cfg.HerdrStart = time.Duration(startMs) * time.Millisecond
	cfg.Timeouts = prompt.Timeouts{PromptMs: promptMs, SlowMs: slow, Set: set}
	return err
}

// agentPolicy is `swarm.sh policy <role>`'s line (policyCmd's rule), or the error it dies with.
func agentPolicy(c *call, role string) (string, error) {
	if role == "" {
		return "", errors.New(policyUsage)
	}
	return policy.Line(role, policy.Settings{MinModel: c.frame.setting(policyMinModelKey),
		RiskyEffort: c.frame.setting(policyRiskyKey), FallbackReviewer: c.frame.setting(policyFallbackKey)})
}

// agentSession mints a Claude session id: a random (version 4) UUID in lower case, as python3's
// str(uuid.uuid4()) gave it, or agentPinVar's value in environ when a test sets it, refused unless
// agentUUIDRE matches it. crypto/rand's Read never fails: past an error from the system it ends the process.
func agentSession(environ []string) (string, error) {
	if pin := agentEnvMap(environ)[agentPinVar]; pin != "" {
		if !agentUUIDRE.MatchString(pin) {
			return "", errors.New(agentPinVar + " is " + strconv.Quote(pin) + ", not a UUID in lower case")
		}
		return pin, nil
	}
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:]), nil
}

// agentEnvMap is environ's NAME=value pairs by name, a later one winning.
func agentEnvMap(environ []string) map[string]string {
	m := make(map[string]string, len(environ))
	for _, kv := range environ {
		if k, v, ok := strings.Cut(kv, "="); ok {
			m[k] = v
		}
	}
	return m
}
