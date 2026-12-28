package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/herdr"
	"github.com/redscaresu/swarm-dev/internal/agentnames"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/events"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/panecheck"
	"github.com/redscaresu/swarm-dev/internal/reportwindow"
	"github.com/redscaresu/swarm-dev/internal/screen"
)

// paneCheckBound is how long each herdr call of the wait's may run outside a report, as bash's wait had
// it (WAIT_HERDR_SECONDS).
const paneCheckBound = 10 * time.Second

// paneCheckReadName is what a report's skipped line calls a pane read its deadline cut, as report_herdr
// names it.
const paneCheckReadName = "herdr agent read"

// paneCheckNone is _stop-kind's exit when the agent's turn ended on no API error, as stop_kind failed.
const paneCheckNone = 1

// How many arguments the entries take: _pane-check at least and at most, _stop-kind and _stop-id.
const (
	paneCheckMin      = 2
	paneCheckMax      = 5
	paneCheckKindArgs = 2
	paneCheckIDArgs   = 3
)

func init() {
	// bash's stop_kind (bin/lib/agents.sh) runs _stop-kind. The other three have no bash caller left (status,
	// the wait and wait --lead's resume run their code in process), and their tests and fixtures run them.
	register("_pane-check", entry{needsFrame: true, run: paneCheckCaught(paneCheckRun)})
	register("_stop-kind", entry{needsFrame: true, run: paneCheckCaught(paneCheckStopKind)})
	register("_pane-stop", entry{run: paneCheckStop})
	register("_stop-id", entry{run: paneCheckStopID})
}

// paneCheckCaught is run under the report's signal catch: a TERM, HUP or INT kills the herdr call in
// flight with all it started, as bash's within did, lets run let go of the pane's lock, then exits 128+N.
func paneCheckCaught(run func(c *call) int) func(c *call) int {
	return func(c *call) int {
		ctx, stop := signalsReportCatch(c.readCtx(), func() {}, os.Exit)
		defer stop()
		c.ctx = ctx
		return run(c)
	}
}

// paneCheckRun is the _pane-check entry, `_pane-check <name> <pane> [<sum> [<seen> <seen sum>]]`:
// panecheck's Check of agent <name>'s pane. <sum> is the pane's checksum when wait last resumed it, and
// <seen> and <seen sum> are when the wait's poll loop last saw the pane change and its checksum then;
// each is empty for none. It prints `<kind>\t<at>\t<line>`, pane_check's pane_kind, pane_at and
// pane_line, each empty for none, and exits 0. It writes the pane's record and logs a new stop's
// incident. Bad arguments, a waitEnvStarted that is no time or a frame it cannot read exits
// exitUsage with one line, before any read.
func paneCheckRun(c *call) int { return paneCheckRunWith(c, os.LookupEnv) }

// paneCheckRunWith is paneCheckRun with the agent list's file, the report's deadline and its skip file
// read through lookup: status (status_arms.go) hands it its own run's.
func paneCheckRunWith(c *call, lookup lookupEnv) int {
	n := len(c.args)
	if n < paneCheckMin || n > paneCheckMax {
		return c.die(exitUsage, "_pane-check takes <name> <pane> [<sum> [<seen> <seen sum>]], and was given "+strconv.Itoa(n)+" argument(s)")
	}
	a := make([]string, paneCheckMax)
	copy(a, c.args)
	r := panecheck.Read{Name: a[0], Target: a[1], ResumedSum: a[2], SeenSum: a[4]} // outcome-scan: ok the entry's arguments, not a file's columns
	d, err := paneCheckDeps(c, lookup)
	if err == nil {
		r.Seen, err = paneCheckEpoch("<seen>", a[3])
	}
	if err == nil {
		r.Started, err = paneCheckEpoch(waitEnvStarted, os.Getenv(waitEnvStarted))
	}
	if err != nil {
		return c.die(exitUsage, "_pane-check: "+err.Error())
	}
	p := d.Check(r)
	at := ""
	if p.At != 0 {
		at = strconv.FormatInt(p.At, 10)
	}
	return paneCheckPrint(c, p.Kind+"\t"+at+"\t"+p.Line)
}

// paneCheckStopKind is the _stop-kind entry, `_stop-kind <name> <pane>`: it prints api-error or
// model-error and exits 0 when the agent's turn ended on that `API Error` line (panecheck's StopKind),
// else prints nothing and exits paneCheckNone. It writes nothing but a report's skip file. Bad arguments,
// or a frame it cannot read, exits exitUsage with one line.
func paneCheckStopKind(c *call) int { return paneCheckStopKindWith(c, os.LookupEnv) }

// paneCheckStopKindWith is paneCheckStopKind with the report read through lookup, as paneCheckRunWith
// reads it: next's stop (next.go) hands it its own run's.
func paneCheckStopKindWith(c *call, lookup lookupEnv) int {
	if len(c.args) != paneCheckKindArgs {
		return c.die(exitUsage, "_stop-kind takes <name> <pane>, and was given "+strconv.Itoa(len(c.args))+" argument(s)")
	}
	d, err := paneCheckDeps(c, lookup)
	if err != nil {
		return c.die(exitUsage, "_stop-kind: "+err.Error())
	}
	kind := d.StopKind(c.args[0], c.args[1])
	if kind == "" {
		return paneCheckNone
	}
	return paneCheckPrint(c, kind)
}

// paneCheckAPIStopped is api_stopped <name> <pane> for tell, its queue check and close: whether
// panecheck's StopKind finds agent name's turn ended on an `API Error` line in pane, with any failure read
// as not stopped, and no pane given read as none, with no herdr call. Each herdr call has paneCheckBound,
// and bound, when over 0, is the whole read's: a read it cut is no stop. It runs under the call's context;
// with none, a TERM, HUP or INT the process does not ignore kills the herdr call in flight with all it
// started, then exits 128+N.
func paneCheckAPIStopped(c *call, bound time.Duration, name, pane string) bool {
	if pane == "" {
		return false
	}
	run := *c
	if run.ctx == nil {
		ctx, stop := signalsWaitCatch(context.Background(), func() {}, os.Exit)
		defer stop()
		run.ctx = ctx
	}
	if bound > 0 {
		ctx, cancel := context.WithTimeout(run.ctx, bound)
		defer cancel()
		run.ctx = ctx
	}
	d, err := paneCheckDeps(&run, os.LookupEnv)
	return err == nil && d.StopKind(name, pane) != ""
}

// paneCheckIncident is record_incident <name> <outcome> [slug] for close and tell: an incident line on
// agent name, with agent_fields' slug= and role=; slug is the slug when the caller has it. A line that
// cannot be written never fails the caller, and a frame it cannot read is said on stderr.
func paneCheckIncident(c *call, name, outcome, slug string) {
	d, err := paneCheckDeps(c, os.LookupEnv)
	if err != nil {
		_, _ = fmt.Fprintln(c.stderr, "swarm: "+name+"'s incident was not logged: "+err.Error())
		return
	}
	_ = d.Events.Append(d.Now(), waitIncident, name, outcome, strings.Fields(d.Fields.Fields(name, slug, false))...)
}

// paneCheckStop is the _pane-stop entry, a pane's text on stdin: it prints the stop its last turn ended
// on (screen.Stop) as `<line>\t<kind>\t<prompt>\t<text>`, nothing for none, and exits 0.
func paneCheckStop(c *call) int {
	if len(c.args) != 0 {
		return c.die(exitUsage, "_pane-stop takes no argument, and was given "+strconv.Itoa(len(c.args)))
	}
	text, err := io.ReadAll(c.stdin)
	if err != nil {
		return c.die(1, "_pane-stop: reading the pane's text: "+err.Error())
	}
	s, ok := screen.Stop(string(text))
	if !ok {
		return 0
	}
	return paneCheckPrint(c, s.Tab())
}

// paneCheckStopID is the _stop-id entry, `_stop-id <n> <prompt> <line>`, _pane-stop's fields for the text
// on stdin: it prints the stop's id (screen.StopID) and exits 0. Line numbers that name no stop in that
// text exit exitUsage with one line, as a wrong number of arguments does.
func paneCheckStopID(c *call) int {
	if len(c.args) != paneCheckIDArgs {
		return c.die(exitUsage, "_stop-id takes <n> <prompt> <line>, and was given "+strconv.Itoa(len(c.args))+" argument(s)")
	}
	text, err := io.ReadAll(c.stdin)
	if err != nil {
		return c.die(1, "_stop-id: reading the pane's text: "+err.Error())
	}
	lines := strings.Count(strings.TrimSuffix(string(text), "\n"), "\n") + 1
	n, nErr := strconv.Atoi(c.args[0])
	prompt, pErr := strconv.Atoi(c.args[1])
	if nErr != nil || pErr != nil || prompt < 0 || prompt >= n || n > lines {
		return c.die(exitUsage, fmt.Sprintf("_stop-id: <n> %q and <prompt> %q name no stop in a text of %d line(s)", c.args[0], c.args[1], lines))
	}
	return paneCheckPrint(c, screen.StopID(string(text), screen.PaneStop{Line: n, Prompt: prompt, Text: c.args[2]}))
}

// paneCheckDeps is panecheck's Deps over the frame and the real clock, with herdr as paneCheckHerdr reads
// it. The error is a frame that lacks a path or whose AGENT_NAME_MAX is no whole number.
func paneCheckDeps(c *call, lookup lookupEnv) (panecheck.Deps, error) {
	paneDir, pErr := c.frame.paneDir()
	stateDir, sErr := c.frame.stateDir()
	limit, lErr := strconv.Atoi(c.frame.agentNameMax)
	if err := errors.Join(pErr, sErr, lErr); err != nil {
		return panecheck.Deps{}, err
	}
	return panecheck.Deps{
		Store: c.store, Runner: paneCheckHerdr(c, lookup), Now: clock.Real, Bound: paneCheckBound,
		PaneDir: paneDir, StateDir: stateDir,
		Fields: agentnames.FieldsDeps{Store: c.store, Agents: c.frame.agentsLog, Stories: c.frame.board + "/stories",
			Roles: c.frame.builderRoles, Backlog: agentnamesConductors(c).Backlog, Max: limit},
		Events: events.New(c.store, c.frame.project, c.frame.home, c.stderr),
		Stop:   screen.Stop, StopID: screen.StopID, Sum: screen.Sum,
	}, nil
}

// paneCheckReport is herdr as next and status read a pane in a report: the agent list is the one list
// the report read, and a pane read runs until the report's deadline.
type paneCheckReport struct {
	iface.AgentRunner
	store  iface.Store
	listed bool   // the caller read herdr's list: agents names its file, "" when that read failed
	agents string // SWARM_REPORT_AGENTS_FILE
	window reportwindow.Window
}

// paneCheckHerdr is herdr itself, each call in a process group its cut kills whole, or, where lookup
// names the list's file and the deadline (next's and status's own reads, or a run whose environment
// holds them), herdr through paneCheckReport.
func paneCheckHerdr(c *call, lookup lookupEnv) iface.AgentRunner {
	h := paneCheckReport{AgentRunner: herdr.Runner{Group: true, Ctx: c.readCtx()}, store: c.store}
	h.agents, h.listed = lookup(nextArmsAgentsEnv)
	h.window.End, _ = lookup(envReportEnd)
	h.window.SkipFile, _ = lookup(envReportSkip)
	return h
}

// Agents is herdr's agent list: the report's one list when there is one, and an error when that failed.
func (h paneCheckReport) Agents(bound time.Duration) ([]byte, error) {
	if !h.listed {
		return h.AgentRunner.Agents(bound)
	}
	if h.agents == "" {
		return nil, errors.New("the report has no agent list")
	}
	return h.store.ReadFile(h.agents)
}

// ReadPane is herdr's read of pane within bound or, under a report, within the time it has left. A read
// the deadline cuts, or that would start past it, is named in the report's skip file.
func (h paneCheckReport) ReadPane(pane string, bound time.Duration) (text string, cut bool, err error) {
	if h.window.End == "" {
		return h.AgentRunner.ReadPane(pane, bound)
	}
	left, ok := h.window.Left(clock.Real())
	if ok {
		text, cut, err = h.AgentRunner.ReadPane(pane, left)
	} else {
		cut, err = true, context.DeadlineExceeded
	}
	if cut {
		_ = h.window.Cut(h.store, paneCheckReadName) // a skip file that cannot take the name only leaves it unnamed
	}
	return text, cut, err
}

// paneCheckEpoch is value as epoch seconds, 0 for an empty one. The error names name.
func paneCheckEpoch(name, value string) (int64, error) {
	if value == "" {
		return 0, nil
	}
	at, err := strconv.ParseInt(value, 10, 64)
	if err != nil || at < 0 {
		return 0, fmt.Errorf("%s is %q, not epoch seconds", name, value)
	}
	return at, nil
}

// paneCheckPrint prints line and a newline: 0, or 1 with one line when stdout fails.
func paneCheckPrint(c *call, line string) int {
	if _, err := io.WriteString(c.stdout, line+"\n"); err != nil {
		return c.die(1, "cannot write the pane's answer: "+err.Error())
	}
	return 0
}
