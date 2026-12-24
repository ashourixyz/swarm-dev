// Package upgradeone is swarm.sh upgrade's restart of one agent in its own pane, moved to Go from bash's
// upgrade_one, upgrade_restart, upgrade_flags, upgrade_idle and upgrade_told (bin/lib/lifecycle.sh), rule
// for rule. The upgrade entry (cmd/swarm/upgrade.go) fills its Deps and calls Restart; nothing runs that until
// upg-switch.
//
// One sends ctrl+c to a running agent's claude, which cannot be taken back, so every check that can stop
// it runs before the first key. Each failure is an Outcome the round reads, never an exit; its why is
// bash's die text word for word, printed on Stderr as die printed it.
package upgradeone

import (
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/agentenv"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/panes"
	"github.com/redscaresu/swarm-dev/internal/pyjson"
	"github.com/redscaresu/swarm-dev/internal/restart"
	"github.com/redscaresu/swarm-dev/internal/resumestart"
	"github.com/redscaresu/swarm-dev/internal/sessions"
	"github.com/redscaresu/swarm-dev/internal/startenv"
	"github.com/redscaresu/swarm-dev/internal/upgradeflags"
)

const (
	// oneRoundSeconds is a round, scaled as nap is: a restart with less than it left before the run's
	// halt is not begun (upgrade_round_ms).
	oneRoundSeconds = 60
	// oneStartMs is herdr agent start's --timeout, or the time left to the halt when that is less
	// (UPGRADE_START_MS, upgrade_start_ms).
	oneStartMs = 60000
	// oneTries is how many times the ctrl+c pair is sent before claude is taken not to exit.
	oneTries = 3
	// oneKeyNap is the seconds, scaled, after each ctrl+c pair before the pane is read again.
	oneKeyNap = 1
	// onePane is the key of an agent's pane in herdr's agent list.
	onePane = "pane_id"
	// oneSwarm starts each line die and the EXIT trap print on stderr.
	oneSwarm = "swarm: "
	// oneArgv and oneScript end a resume command's two files, <RESUME_DIR>/<key>.argv and .py.
	oneArgv   = ".argv"
	oneScript = ".py"
	// onePath is the variable the restarted claude's environment is given anew, beside agentenv.SwarmResume.
	onePath = "PATH"
)

// Agent is the agent a restart moves: its name, its pane and its role.
type Agent struct {
	Name, Pane, Role string
}

// Fresh is upg-fresh-go's start of a builder with no session to resume, as One calls it.
type Fresh struct {
	// Story is upgrade_story: the slug of the one story on the board that name builds, false for none.
	Story func(name string) (slug string, ok bool)
	// Check is restart's check for slug (restart_build check), before any key is sent: its error's text
	// is restart's last line, its "swarm: " cut.
	Check func(slug string) error
	// End is upgrade_fresh, once the agent's claude has exited: close its pane, then run swarm.sh restart
	// <slug> with path as its PATH, and record version. Its error's text is the die line, name first.
	End func(a Agent, slug, path, version string) error
}

// Deps is what One, Restart, Idle and Told read and run. Each herdr func runs under the wiring's bound.
type Deps struct {
	Store       iface.Store
	AgentsLog   string    // AGENTS_LOG
	ResumeDir   string    // RESUME_DIR
	VersionsDir string    // VERSIONS_DIR
	Home        string    // the plugin root of the version moved to, whose bin/swarm.sh Told names
	AgentEnv    string    // the agent_env setting
	Halt        time.Time // UPGRADE_HALT, the run's end; the zero time for none
	Stderr      io.Writer

	Now    func() time.Time                             // the real clock
	Nap    func(seconds float64) error                  // clock.Nap
	Scaled func(seconds float64) (time.Duration, error) // clock.Scaled

	// List is herdr agent list; Info herdr pane process-info --pane <pane>; Keys herdr pane send-keys
	// <pane> ctrl+c ctrl+c, the two keys as two arguments, its failure ignored; Wait herdr agent wait
	// <pane> --until idle --until done --timeout <ms>, its answer ignored.
	List func() ([]byte, error)
	Info func(pane string) ([]byte, error)
	Keys func(pane string)
	Wait func(pane string, timeoutMs int64)

	State   func(name, pane string) string          // upgradestate's State
	Version func(name string) string                // agent_version: the version name started on, or unknown
	Path    func() string                           // upgradeflags' Path over the run's PATH and Home
	Env     func(name, role string) (string, error) // upgrade_env: the env: names; its error is story_env's text
	Fresh   Fresh

	// ResumeFile is cmd/swarm/restore.go's writer of <key>.argv and <key>.py in ResumeDir (resume_file).
	// Its error's text is the die line, name first; the os error's own line is the writer's to print.
	ResumeFile func(name, key, names string, argv []string) error
	Clean      startenv.Deps
	// Start is CleanEnv's start with the run's Pid, Project, Shell and Env; One sets the rest.
	Start   startenv.Start
	Resume  resumestart.Deps
	Deliver func(name, pane, text string) error // deliver_prompt: its error is the die line, without "swarm: "
	// Hint sets name's hint mark, the round's hint- file, "" to clear it; Moved is upgrade_moved.
	Hint  func(name, hint string)
	Moved func(name, line string)
}

// Outcome is what One gave. Why is the die line, "" when the agent is back; Hint is set once the hint
// was written, as its claude may have exited; Busy and Closing say why it was left as it is; Fresh says it
// was started fresh, so it needs no Told.
type Outcome struct {
	Why, Hint            string
	Busy, Closing, Fresh bool
}

// oneRun is one agent's restart: the session it resumes, the key its resume files are named by, the
// slug it starts fresh for, and its claude's folder and flags.
type oneRun struct {
	Deps
	a                  Agent
	old, names         string
	session, key, slug string
	cwd, hint          string
	flags              []string
}

// One is upgrade_one: once the agent is idle (Idle, by end), its session is herdr's for the pane, else,
// only when herdr's list names the pane once, agents.tsv's followed to where a /clear moved it; with no
// session from either, a builder of a story on the board starts fresh (Fresh). Every check runs before
// the first key: the pane's claude (ProcessFlags), herdr's rules for the resume command, and a round
// left before Halt. Then the hint, then ctrl+c until claude has left the pane, then the fresh start
// (Fresh.End), or the start again with --resume through CleanEnv and resumestart's Upgrade.
func (d Deps) One(a Agent, envNames, version string, end time.Time) Outcome {
	r := &oneRun{Deps: d, a: a, old: d.Version(a.Name)}
	r.names = r.oneNames(envNames)
	switch d.Idle(a, end) {
	case IdleGone:
		return Outcome{Why: r.oneLeft("its Claude session is gone, so it is not restarted; left on " + r.old), Closing: true}
	case IdleBusy:
		return Outcome{Why: r.oneLeft("still busy at the end of the wait, left on " + r.old), Busy: true}
	}
	why := r.oneFind()
	for _, step := range []func() string{r.oneChecks, r.oneStop} {
		if why != "" {
			break
		}
		why = step()
	}
	if why == "" && r.slug != "" {
		if err := d.Fresh.End(a, r.slug, d.Path(), version); err != nil {
			return Outcome{Why: r.oneDie(err.Error()), Hint: r.hint}
		}
		d.Hint(a.Name, "")
		return Outcome{Fresh: true}
	}
	if why == "" {
		why = r.oneStart()
	}
	if why != "" {
		return Outcome{Why: why, Hint: r.hint}
	}
	d.Hint(a.Name, "")
	return Outcome{}
}

// oneNames is agent_env_names' names, each it lacks warned of on Stderr, then envNames: as start_agent
// gives every agent, joined as bash's "${names}${names:+ }$3" joins them.
func (r *oneRun) oneNames(envNames string) string {
	names, missing := agentenv.AgentEnvNames(r.AgentEnv, r.Start.Env)
	for _, n := range missing {
		r.oneSay("warning: agent_env: " + n + " is not set here, so the agent starts without it")
	}
	if len(names) == 0 {
		return envNames
	}
	return strings.Join(names, " ") + " " + envNames
}

// oneFind is the session to resume, from herdr for the pane, else, when herdr's list names the pane
// once, agents.tsv's followed to where a /clear moved it (RecordedCurrent), saying which; with none
// recorded, the story the agent builds, which restart's check must take. A list that cannot be read
// names the pane no times.
func (r *oneRun) oneFind() string {
	list, err := r.List()
	if err == nil {
		r.session, _, _ = panes.SessionForPane(list, r.a.Pane) // an error reads as no session, as bash's || true did
	}
	r.key = r.session
	if r.session != "" {
		return ""
	}
	if err != nil || !oneListedOnce(list, r.a.Pane) {
		return r.oneLeft("herdr gives no session for it, so it cannot be resumed; left on " + r.old)
	}
	r.key = sessions.Sessions{Store: r.Store}.SessionID(r.AgentsLog, r.a.Name)
	if r.key == "" {
		return r.oneFresh()
	}
	r.session = restart.RecordedCurrent(r.Store, r.AgentsLog, r.ResumeDir, r.a.Name)
	if r.session == r.key {
		r.oneSay(r.a.Name + ": herdr lists no session for it; resuming " + r.session + ", the one agents.tsv recorded")
	} else {
		r.oneSay(r.a.Name + ": herdr lists no session for it; resuming " + r.session + ", which a /clear moved agents.tsv's " + r.key + " to")
	}
	return ""
}

// oneFresh is the fresh path's checks, with no key sent: the story the agent builds, then restart's check.
func (r *oneRun) oneFresh() string {
	slug, ok := r.Fresh.Story(r.a.Name)
	if !ok {
		return r.oneLeft("neither herdr nor agents.tsv gives a session for it, so it cannot be resumed, and it builds no one story on the board, so it cannot be started fresh; left on " + r.old)
	}
	if err := r.Fresh.Check(slug); err != nil {
		return r.oneLeft("no session to resume, and swarm.sh restart " + slug + " refuses a fresh start (" + err.Error() + "), so it is not stopped; left on " + r.old)
	}
	r.slug = slug
	return ""
}

// oneListedOnce is bash's sum(1 for a in d['result']['agents'] if a.get('pane_id')=='<pane>') == 1: a
// list the expression raises on (not JSON, or an agent that is no object) names it no times.
func oneListedOnce(list []byte, pane string) bool {
	agents, err := panes.Agents(list)
	if err != nil {
		return false
	}
	n := 0
	for _, e := range agents {
		a, ok := e.(pyjson.Object)
		if !ok {
			return false
		}
		if p, _ := a.Get(onePane); p == pane {
			n++
		}
	}
	return n == 1
}

// oneChecks is the checks before the first key: the pane's claude and its flags, herdr's rules for the
// resume command (on the resume path), and a round left before the halt.
func (r *oneRun) oneChecks() string {
	dir, flags, out := r.ProcessFlags(r.a.Pane)
	switch out {
	case upgradeflags.Control:
		return r.oneLeft("a flag of its claude holds a control character, which herdr refuses in a resume command; left on " + r.old)
	case upgradeflags.Unreadable:
		return r.oneLeft("herdr pane process-info could not be read, so it is left as it is, on " + r.old)
	case upgradeflags.NoClaude:
		return r.oneLeft("no claude in pane " + r.a.Pane + " (herdr pane process-info), left on " + r.old)
	}
	r.cwd, r.flags = dir, flags
	if r.slug == "" {
		if why := agentenv.ResumeRefusal(r.oneResume()); why != "" {
			return r.oneLeft("herdr would refuse its resume command (" + why + "), left on " + r.old)
		}
	}
	if !r.Halt.IsZero() {
		round, err := r.Scaled(oneRoundSeconds)
		if err != nil || r.Halt.Sub(r.Now()) < round { // a scale it cannot read leaves no time: no key
			return r.oneLeft("too near the end of the run to restart it, left on " + r.old)
		}
	}
	return ""
}

// oneResume is the resume command: python3 -I <RESUME_DIR>/<key>.py claude --resume <session> <flags>.
func (r *oneRun) oneResume() []string {
	return append([]string{"python3", "-I", r.ResumeDir + "/" + r.key + oneScript, "claude", "--resume", r.session}, r.flags...)
}

// oneStop writes the resume command (resume path), then the hint, then sends ctrl+c ctrl+c up to
// oneTries times, a nap after each, until no claude is in the pane.
func (r *oneRun) oneStop() string {
	if r.slug == "" {
		if err := r.ResumeFile(r.a.Name, r.key, r.names, r.oneResume()); err != nil {
			return r.oneDie(err.Error())
		}
		r.hint = "not started again; if pane " + r.a.Pane + " shows a shell, claude --resume " + r.session + ", run in " + r.cwd + ", brings the session back"
	} else {
		r.hint = "not started again; swarm.sh restart " + r.slug + " starts a fresh builder for it once pane " + r.a.Pane + " is closed"
	}
	r.Hint(r.a.Name, r.hint) // before the first ctrl+c, so a claude that exits late still says how to resume it
	for try := 1; ; try++ {
		r.Keys(r.a.Pane)
		_ = r.Nap(oneKeyNap) // the frame checked the scale at startup, and bash's nap went on past a failed sleep
		_, _, out := r.ProcessFlags(r.a.Pane)
		switch {
		case out == upgradeflags.NoClaude:
			return "" // it exited
		case out == upgradeflags.Unreadable:
			return r.oneLeft("herdr pane process-info could not be read after the ctrl+c, so whether claude exited is not known")
		case try == oneTries:
			return r.oneLeft("claude did not exit on ctrl+c, left on " + r.old)
		}
	}
}

// oneStart starts the agent again in its pane: CleanEnv with Path's answer as PATH and agentenv.SwarmResume its
// resume command, keeping the pane, then resumestart's Upgrade with --timeout the time left to the halt
// when that is under oneStartMs, at least 1 ms.
func (r *oneRun) oneStart() string {
	s := r.Start
	s.Pane, s.Name, s.Names, s.Mode = r.a.Pane, r.a.Name, r.names, startenv.Keep
	s.Env = oneEnv(s.Env, onePath+"="+r.Path(), agentenv.SwarmResume+"="+r.ResumeDir+"/"+r.key+oneArgv)
	if _, err := startenv.CleanEnv(r.Clean, s); err != nil {
		return r.oneDie(err.Error())
	}
	argv := r.oneResume()
	err := resumestart.Upgrade(r.Resume, resumestart.Reopen{Name: r.a.Name, Pane: r.a.Pane, Session: r.session,
		Timeout: time.Duration(r.oneStartMs()) * time.Millisecond, Argv: argv})
	if err != nil {
		return r.oneDie(err.Error())
	}
	return ""
}

// oneStartMs is upgrade_start_ms: oneStartMs, or the milliseconds left to the halt when fewer, at least 1.
func (r *oneRun) oneStartMs() int64 {
	if r.Halt.IsZero() {
		return oneStartMs
	}
	return max(min(r.Halt.Sub(r.Now()).Milliseconds(), oneStartMs), 1)
}

// oneEnv is environ with each of set's NAME=value in place of any it holds for that name.
func oneEnv(environ []string, set ...string) []string {
	out := slices.Clone(environ)
	for _, kv := range set {
		name, _, _ := strings.Cut(kv, "=")
		out = slices.DeleteFunc(out, func(e string) bool { return strings.HasPrefix(e, name+"=") })
		out = append(out, kv)
	}
	return out
}

// ProcessFlags is upgrade_flags: upgradeflags' Flags over herdr pane process-info for pane, Unreadable
// when herdr's answer cannot be read.
func (d Deps) ProcessFlags(pane string) (dir string, args []string, out upgradeflags.Outcome) {
	info, err := d.Info(pane)
	if err != nil {
		return "", nil, upgradeflags.Unreadable
	}
	return upgradeflags.Flags(info)
}

// oneLeft is oneDie of "<name>: <text>".
func (r *oneRun) oneLeft(text string) string { return r.oneDie(r.a.Name + ": " + text) }

// oneDie is die's for msg: it prints "swarm: <msg>" on Stderr, then, once the hint is written,
// "swarm: <name>: <hint>" as the EXIT trap did, and gives msg's first line, which die wrote to its file.
func (r *oneRun) oneDie(msg string) string {
	r.oneSay(msg)
	if r.hint != "" {
		r.oneSay(r.a.Name + ": " + r.hint)
	}
	first, _, _ := strings.Cut(msg, "\n")
	return first
}

// oneSay prints "swarm: <line>" on Stderr.
func (d Deps) oneSay(line string) { _, _ = fmt.Fprintln(d.Stderr, oneSwarm+line) }
