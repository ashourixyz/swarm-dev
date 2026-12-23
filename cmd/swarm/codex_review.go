package main

// codex_review.go is the codex-review entry (marker bin/ported/codex-review), in place of bin/swarm.sh's
// codex_review: internal/codexreview's Review over the frame. It is the one file that hands codexreview
// the herdr Codex adapter (internal/layers' codex-exec check). bin/swarm.sh's dispatch execs the binary
// in place of its logged subshell, so main_signal's TERM to that child reaches the binary, which stops
// codex's tree (or the fallback) and exits 143 before main logs the run as interrupted.

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/herdr"
	"github.com/redscaresu/swarm-dev/internal/agentnames"
	"github.com/redscaresu/swarm-dev/internal/brief"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/codexreview"
	"github.com/redscaresu/swarm-dev/internal/conductor"
	"github.com/redscaresu/swarm-dev/internal/events"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/sessionarchive"
	"github.com/redscaresu/swarm-dev/internal/start"
	"github.com/redscaresu/swarm-dev/internal/waitagent"
)

// The entry's name, and the variables and settings it reads.
const (
	codexReviewEntry      = "codex-review"
	codexReviewPRVar      = "SWARM_PR"
	codexReviewStoryVar   = "SWARM_STORY"
	codexReviewAgentVar   = "SWARM_AGENT"
	codexReviewSecondsVar = "SWARM_CODEX_SECONDS"
	codexReviewGraceVar   = "SWARM_CODEX_GRACE"
	codexReviewRetryVar   = "SWARM_CODEX_RETRY_SECONDS"
	codexReviewMinVar     = "SWARM_FALLBACK_MIN_SECONDS"
	codexReviewTmpVar     = "TMPDIR"
	codexReviewTmp        = "/tmp" // TMPDIR's default, as ${TMPDIR:-/tmp}
	codexReviewPwdVar     = "PWD"  // the cwd as bash exported it, which codex_fallback read as ${PWD}
	codexReviewCodex      = "codex"
	codexReviewMinutes    = "codex_minutes"
	codexReviewModel      = "fallback_reviewer"
	codexReviewBacklog    = "backlog" // conductor_name's argument for the backlog conductor
)

func init() {
	register(codexReviewEntry, entry{needsFrame: true, run: codexReviewRun})
}

// codexReviewRun is `codex-review <base>`: Review under signals.go's kept stop context, so a TERM or HUP
// (and an INT, unless the run started with it ignored, as bash starts the dispatch subshell) stops codex
// or the fallback and exits 143. With INT ignored it ignores QUIT too (signalsJobQuit), so codex and each
// program the fallback's start runs hold both ignored, as under bash. A frame it cannot read exits exitUsage.
func codexReviewRun(c *call) int {
	ctx, release := signalsKeptStopContext(c.readCtx())
	defer release()
	signalsJobQuit()
	w, err := newCodexReviewWire(c)
	if err != nil {
		return c.die(exitUsage, codexReviewEntry+": "+err.Error())
	}
	return codexReviewEnd(c, codexreview.Review(ctx, w.deps(), w.input()))
}

// codexReviewEnd prints the end's stdout, keeps its fields for main's line, and says its line, as a die
// when it is one.
func codexReviewEnd(c *call, e codexreview.ReviewEnd) int {
	_, _ = io.WriteString(c.stdout, e.Out) // as bash's echo and cat, a stdout that fails changes no exit
	if e.Fields != nil {
		c.eventFields(e.Fields...)
	}
	if e.Die {
		return c.die(e.Exit, e.Message)
	}
	if e.Message != "" {
		_, _ = fmt.Fprintln(c.stderr, e.Message)
	}
	return e.Exit
}

// codexReviewWire is what Review's deps read: the call, the frame's numbers and folders, and swarm.sh's
// environment for the fallback's start.
type codexReviewWire struct {
	c        *call
	nameMax  int
	minutes  int
	holder   string   // CALL_LINE: the command and its arguments, which the agents.tsv lock names
	environ  []string // swarm.sh's environment
	log      *events.Appender
	stateDir string // STATE_DIR, "" when the frame lacks it (the fallback's start then dies on it)
}

// newCodexReviewWire reads the frame's AGENT_NAME_MAX and the codex_minutes setting; one it cannot read
// is the error.
func newCodexReviewWire(c *call) (*codexReviewWire, error) {
	w := &codexReviewWire{c: c, environ: os.Environ(), holder: strings.Join(append([]string{codexReviewEntry}, c.args...), " "),
		log: events.New(c.store, c.frame.project, c.frame.home, c.stderr)}
	var err error
	if w.nameMax, err = strconv.Atoi(c.frame.agentNameMax); err != nil || w.nameMax < 0 {
		return nil, errors.New("the frame's AGENT_NAME_MAX is " + strconv.Quote(c.frame.agentNameMax) + ", not a whole number")
	}
	m := c.frame.setting(codexReviewMinutes)
	if w.minutes, err = strconv.Atoi(m); err != nil {
		return nil, errors.New("codex_minutes is " + strconv.Quote(m) + ", not a whole number")
	}
	w.stateDir, _ = c.frame.stateDir()
	return w, nil
}

// input is Review's input from the call's argument, the environment and the settings.
func (w *codexReviewWire) input() codexreview.ReviewInput {
	c, env := w.c, w.c.frame.env
	in := codexreview.ReviewInput{PR: env[codexReviewPRVar], Story: env[codexReviewStoryVar], Agent: env[codexReviewAgentVar],
		Seconds: env[codexReviewSecondsVar], Grace: env[codexReviewGraceVar], Retry: env[codexReviewRetryVar],
		MinSeconds: env[codexReviewMinVar], Codex: c.frame.setting(codexReviewCodex), Minutes: w.minutes,
		Model: c.frame.setting(codexReviewModel), Project: c.frame.project, Board: c.frame.board, Tmp: env[codexReviewTmpVar],
		Pid: os.Getpid(), HerdrEnv: env[agentHerdrEnv], Cwd: env[codexReviewPwdVar], NameMax: w.nameMax}
	if len(c.args) > 0 {
		in.Base = c.args[0]
	}
	if in.Tmp == "" {
		in.Tmp = codexReviewTmp
	}
	return in
}

// deps is Review's deps over the frame: the herdr Codex adapter, its process table with no stop context
// (Stop runs after the stop), and the fallback's.
func (w *codexReviewWire) deps() codexreview.ReviewDeps {
	c := w.c
	return codexreview.ReviewDeps{Store: c.store, Codex: herdr.Runner{}, Procs: herdr.Runner{},
		Fields: w.fields, FM: w.fm, Declines: w.declines,
		Event: func(command, target, outcome string, fields ...string) {
			_ = w.log.Append(clock.Real(), command, target, outcome, fields...) // as record_event: a log that cannot be written fails nothing
		},
		Fallback: w.fallbackDeps(), Now: clock.Real, Sleep: codexReviewSleep, Out: c.stdout, Err: c.stderr}
}

// codexReviewSleep sleeps d, or less when ctx ends first.
func codexReviewSleep(ctx context.Context, d time.Duration) {
	t, cancel := context.WithTimeout(ctx, d)
	defer cancel()
	<-t.Done()
}

// fields is agent_fields <agent> <story>, as the _agent-fields entry gives it, with the backlog
// conductor's name for this project (conductor_name backlog).
func (w *codexReviewWire) fields(agent, story string) string {
	c := w.c
	d := agentnames.FieldsDeps{Store: c.store, Agents: c.frame.agentsLog, Stories: c.frame.board + closeRecordsStories,
		Roles: c.frame.builderRoles, Backlog: conductor.Name(c.frame.project, codexReviewBacklog), Max: w.nameMax}
	return d.Fields(agent, story, false)
}

// fm is fm <file> <key>: its value as fm prints it; one it cannot read says so and reads as none.
func (w *codexReviewWire) fm(file, key string) []byte {
	c := w.c
	v, _, err := frontmatter.Reader{Store: c.store, Board: c.frame.board, ProjectDir: c.frame.project}.FM(file, key)
	if err != nil {
		_, _ = fmt.Fprintln(c.stderr, "swarm: "+err.Error())
		return nil
	}
	return v
}

// declines is the findings log's bytes, as _declines read it: nil for a log that is missing, and for one
// it cannot read, after its line on stderr, so the prompt goes out with no list.
func (w *codexReviewWire) declines() []byte {
	c := w.c
	data, err := c.store.ReadFile(c.frame.findingsLog)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		_, _ = fmt.Fprintln(c.stderr, "swarm: cannot read "+c.frame.findingsLog+": "+err.Error())
		return nil
	}
	return data
}

// fallbackDeps is Fallback's deps over the frame.
func (w *codexReviewWire) fallbackDeps() codexreview.FallbackDeps {
	c := w.c
	pb, _ := c.frame.projectBrief() // binary_run sets it on every run
	return codexreview.FallbackDeps{Store: c.store,
		Rules:  brief.Input{Store: c.store, Home: c.frame.home, Project: c.frame.project, Board: c.frame.board, ProjectBrief: pb},
		Holder: w.paneHolder, FreeName: w.freeName, Start: w.start, Wait: w.wait,
		Close: codexreview.FallbackCloseDeps{Store: c.store, State: w.stateDir, Archive: w.archive, Tabs: herdr.Runner{}, TabClose: herdr.Runner{}.TabClose},
		Now:   clock.Real, Err: c.stderr}
}

// paneHolder is pane_name_of <name>, over one read of herdr's list (none when it fails).
func (w *codexReviewWire) paneHolder(name string) string {
	list, _ := herdr.Runner{}.Agents(freeNameWait)
	return agentnames.Holder(w.c.store, w.stateDir, list, name, agentnamesConductors(w.c))
}

// freeName is free_agent_name <name>.
func (w *codexReviewWire) freeName(name string) error {
	d, err := freeNameDeps(w.c)
	if err != nil {
		return err
	}
	return agentnames.FreeName(d, name)
}

// start is start_agent, as codex_fallback ran it in the background: its stdout dropped, its herdr and
// claude calls under ctx, and stateCallLineVar this command's while it runs, so the agents.tsv lock's
// holder names it; the agent's environment never has it. It gives what the start said on stderr, its
// die line included, and its exit.
func (w *codexReviewWire) start(ctx context.Context, r start.Request) (string, int) {
	var said strings.Builder
	sub := *w.c
	sub.args, sub.stdin, sub.stdout, sub.stderr, sub.ctx = nil, nil, io.Discard, &said, ctx
	sub.frame.dieFile, sub.frame.fieldsFile = "", ""
	was := os.Getenv(stateCallLineVar)
	_ = os.Setenv(stateCallLineVar, w.holder) // a name and a value Go accepts, so it cannot fail
	defer func() { _ = os.Setenv(stateCallLineVar, was) }()
	code := agentStart(&sub, r, w.environ)
	return said.String(), code
}

// wait is wait_conductor <name> <ms> <report>, as the _wait-conductor entry runs it, its herdr reads
// under ctx: what it said on stderr, then the state it ended on, and its exit.
func (w *codexReviewWire) wait(ctx context.Context, name string, ms int, report string) waitagent.CommandResult {
	var said bytes.Buffer
	sub := *w.c
	sub.args, sub.stdin, sub.stdout, sub.stderr, sub.ctx = nil, nil, io.Discard, &said, ctx
	sub.frame.dieFile, sub.frame.fieldsFile = "", ""
	ww := &waitWire{c: &sub}
	if err := ww.fill(ctx); err != nil {
		return waitagent.CommandResult{Out: "swarm: _wait-conductor: " + err.Error() + "\n", Code: exitUsage}
	}
	r := waitagent.Conductor(name, ms, report, false, ww.conductorDeps())
	r.Out = said.String() + r.Out
	return r
}

// archive is archive_session <name>: sessionarchive's copy of its session log, which never fails.
func (w *codexReviewWire) archive(name string) {
	c := w.c
	sessionarchive.Archive{Store: c.store, Stderr: c.stderr, AgentsLog: c.frame.agentsLog, Projects: c.frame.claudeProjects,
		Dir: c.frame.sessionsDir}.Session(name)
}
