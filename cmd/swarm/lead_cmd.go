package main

import (
	"fmt"
	"io"
	"os"
	"strconv"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/herdr"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/events"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/leadfile"
)

// leadCmdUsage is the lead entry's usage line.
const leadCmdUsage = "usage: swarm.sh lead [" + leadCmdFlagTakeBack + "]"

// leadCmdFlagTakeBack is the one argument the entry takes: the user's typed take-back.
const leadCmdFlagTakeBack = "--take-back"

// leadCmdAgentExit is the exit code of a call from an agent's session, which is never the lead.
const leadCmdAgentExit = 1

// leadCmdTakeBackExit is the exit code of a take-back that cannot run: the user asked for an act, so
// it fails where a claim records no lead and exits 0.
const leadCmdTakeBackExit = 1

// The variables that mark an agent's session, as leadsession.Project takes them.
const (
	leadCmdEnvAgent    = "SWARM_AGENT"
	leadCmdEnvGhCaller = "SWARM_GH_CALLER"
)

// leadCmdPsBound is how long each ps read may take before it is killed: the start is then recorded as -,
// and a session whose kind it was to tell claims as one that is not in the background.
const leadCmdPsBound = 5 * time.Second

// leadCmdBoardDirs are the folders under the board, either of which makes it a board; a board made by
// hand has no stories/README.md.
var leadCmdBoardDirs = []string{"/stories", "/epics"}

// leadCmdCommand is the events.tsv command of the lead lines.
const leadCmdCommand = "lead"

// The events.tsv outcomes: took, or one of the others with the old lead's id after a space.
const (
	leadCmdTook     = "took"
	leadCmdTookOver = "took-over"
	leadCmdRekeyed  = "rekeyed"
	leadCmdTookBack = "took-back"
)

// The lines the entry prints on stdout.
const (
	leadCmdLineTook     = "lead: this session took the lead"
	leadCmdLineAlready  = "lead: this session is the lead already"
	leadCmdLineFrom     = "lead: this session took the lead from session %s (%s)"
	leadCmdLineRekeyed  = "lead: this session is the lead already (its id changed from %s)"
	leadCmdLineBack     = "lead: this session took the lead back from session %s (%s)"
	leadCmdLineNoBack   = "lead: %s, so the lead is not taken back"
	leadCmdLineNoLead   = "lead: %s, so no lead is recorded"
	leadCmdLineBadFile  = "lead: the lead file cannot be read, so no lead is recorded, exit: move .swarm/lead/leads.tsv aside, and the next swarm.sh lead starts it again"
	leadCmdWhyNoBoard   = "no board yet"
	leadCmdWhyNoID      = "no session id (" + leadfile.EnvSession + " is not set)"
	leadCmdWhyBadID     = "no session id (" + leadfile.EnvSession + " is not a session id)"
	leadCmdWhyNotLanded = "the lead file does not hold this session's claim"
	leadCmdWhyNoWrite   = "the lead file could not be written"
)

// leadCmdDeps are what the entry reaches outside the binary through, so a test can pass stubs.
type leadCmdDeps struct {
	store  iface.Store
	agents iface.AgentRunner // its Processes reads the session's start, its ProcessesWide whether it is in the background
	getenv func(string) string
	now    func() time.Time
	list   func(project string) // adds the project to the list of this machine's projects (waitsProjectsAdd)
}

func init() {
	register("lead", entry{needsFrame: true, run: func(c *call) int {
		return leadCmd(c, leadCmdDeps{store: c.store, agents: herdr.Runner{}, getenv: os.Getenv, now: clock.Real,
			list: func(project string) { waitsProjectsAdd(os.LookupEnv, store.Files{}, c.stderr, project) }})
	}})
}

// leadCmd is the lead entry, swarm.sh lead [--take-back]: the session it runs in takes this board's
// lead file (leadfile), or learns it leads already or was superseded. Its session is the pair of
// CLAUDE_CODE_SESSION_ID and CLAUDE_PID with that pid's start: a caller is the session of a row when
// either its id is the row's, or its pid and start are the row's (a pid of 0, or a start of -, never
// matches). In order, each step writing nothing but where it says so:
//   - an argument but --take-back exits exitUsage, and an agent's session (SWARM_AGENT or SWARM_GH_CALLER set) exits
//     leadCmdAgentExit, each with one line;
//   - no board, no session id or one ValidID refuses, and a lead file Read refuses each print why no
//     lead is recorded and exit 0, a bad file with one warning on stderr naming its line;
//   - Claim. Already and Refused, by id, log nothing. Already reads ps only when CLAUDE_PID is not the lead
//     row's pid, and may then append the row of a resumed lead's process (resumed). Refused leaves the lead
//     file, and reads ps only when CLAUDE_PID is that pid: an old id of the lead's own process is the lead;
//   - otherwise one ps read gives the start of CLAUDE_PID. A caller that is the lead's process under a
//     new id rekeys: its row keeps the lead with the new id. One that is a superseded session's
//     process prints the superseded line and writes nothing. One in the background (background) that
//     would take the lead from another session prints leadfile.BackgroundLine and writes nothing: it is
//     the copy Claude Code leaves when the user exits a session and keeps its tasks. Any other appends
//     its claim, a background session's on a board with no lead among them.
//
// After an append it reads the file again and prints what the replay says: took, took-from, rekeyed,
// or superseded when another claim landed after its own. Only took, took-over and rekeyed log a lead
// line. A failed append warns and prints the no-lead line. Every path past the agent check exits 0.
//
// Each run that ends with its session the lead, a take-back's too, also adds the project to the list of this
// machine's projects (leads) when it is not there. That says so, or why it could not, on stderr, and changes
// neither the line on stdout nor the exit.
//
// --take-back is the user's typed command, which takes the lead back even for a superseded session
// (TakeBack): it reads ps for its start, appends a take-back row unless it leads already, reads the
// file again and prints what the replay says, the took-back line among them, logging took-back <old
// id>. No board, no session id or a bad one, a lead file it cannot read and a failed append each exit
// leadCmdTakeBackExit with one line on stderr, writing nothing.
func leadCmd(c *call, d leadCmdDeps) int {
	back := len(c.args) == 1 && c.args[0] == leadCmdFlagTakeBack
	if len(c.args) != 0 && !back {
		return c.die(exitUsage, leadCmdUsage)
	}
	if d.getenv(leadCmdEnvAgent) != "" || d.getenv(leadCmdEnvGhCaller) != "" {
		return c.die(leadCmdAgentExit, "lead: an agent's session takes no lead ("+leadCmdEnvAgent+" or "+leadCmdEnvGhCaller+" is set)")
	}
	id := d.getenv(leadfile.EnvSession)
	log := events.New(d.store, c.frame.project, c.frame.home, c.stderr)
	r := &leadCmdRun{c: c, d: d, id: id, log: log, back: back,
		file: leadfile.File{Store: d.store, Path: leadfile.Path(c.frame.project), Forbidden: log.Forbidden()}}
	if why := leadCmdWhyNot(c, d, id); why != "" {
		return r.refuse(why)
	}
	if back {
		return r.takeBack()
	}
	return r.claim()
}

// leadCmdWhyNot gives why no lead can be recorded before the file is read, "" when one can: no board,
// no session id, or one that is not a session id.
func leadCmdWhyNot(c *call, d leadCmdDeps, id string) string {
	switch {
	case !leadCmdHasBoard(c, d):
		return leadCmdWhyNoBoard
	case id == "":
		return leadCmdWhyNoID
	case !leadfile.ValidID(id):
		return leadCmdWhyBadID
	}
	return ""
}

// leadCmdHasBoard reports whether the board's stories or epics folder is there.
func leadCmdHasBoard(c *call, d leadCmdDeps) bool {
	for _, dir := range leadCmdBoardDirs {
		if fi, err := d.store.Stat(c.frame.board + dir); err == nil && fi.IsDir() {
			return true
		}
	}
	return false
}

// leadCmdRun is one run of the entry past its checks.
type leadCmdRun struct {
	c    *call
	d    leadCmdDeps
	id   string
	back bool // the run is a --take-back
	file leadfile.File
	log  *events.Appender
}

// refuse says why the run records no lead: a claim prints the no-lead line and exits 0, and a
// take-back exits leadCmdTakeBackExit with its own line.
func (r *leadCmdRun) refuse(why string) int {
	if r.back {
		return r.c.die(leadCmdTakeBackExit, fmt.Sprintf(leadCmdLineNoBack, why))
	}
	return leadCmdSay(r.c, fmt.Sprintf(leadCmdLineNoLead, why))
}

// claim reads the file, makes the claim and says what it did.
func (r *leadCmdRun) claim() int {
	rows, code, ok := r.read()
	if !ok {
		return code
	}
	state := leadfile.Replay(rows)
	pid := leadCmdPid(r.d.getenv(leadfile.EnvPid))
	out := state.Claim(r.id, pid, leadfile.NoStart, r.d.now())
	switch out.Result {
	case leadfile.Already:
		r.resumed(state.LeadRow, pid)
		return r.leads(leadCmdLineAlready)
	case leadfile.Refused:
		if r.leadsByProcess(state.LeadRow, pid) {
			return r.leads(leadCmdLineAlready)
		}
		return leadCmdSay(r.c, leadfile.SupersededLine(out.At))
	}
	start := r.start(pid)
	rekey := out.Result == leadfile.TookOver && leadCmdSameProcess(out.From, pid, start)
	if at, gone := leadCmdSupersededProcess(rows, state, pid, start); gone && !rekey {
		return leadCmdSay(r.c, leadfile.SupersededLine(at))
	}
	if out.Result == leadfile.TookOver && !rekey && r.background(pid) {
		return leadCmdSay(r.c, leadfile.BackgroundLine(state.Lead))
	}
	out.Row.Start = start
	if err := r.file.Append(*out.Row); err != nil {
		_, _ = fmt.Fprintln(r.c.stderr, "lead: "+err.Error())
		return leadCmdSay(r.c, fmt.Sprintf(leadCmdLineNoLead, leadCmdWhyNoWrite))
	}
	return r.settle(pid, start)
}

// resumed appends a claim row with pid and its start when the process lead names has gone, as after
// claude --resume, which keeps the session's id in a new process. That process has gone when ps does not
// list its pid, or gives it another start; with no start recorded to tell it by, a listed pid may be it.
// So two live sessions with one id do not take turns adding rows. It reads ps once, and not at all for a
// pid of 0, lead's own pid or a lead with no pid. A ps read that fails, or gives pid no start, writes
// nothing. A failed append is one warning on stderr: the session leads all the same.
func (r *leadCmdRun) resumed(lead leadfile.Row, pid int) {
	if pid <= 0 || lead.Pid <= 0 || pid == lead.Pid {
		return
	}
	ps, err := r.d.agents.Processes(leadfile.PsColumns, leadCmdPsBound)
	if err != nil {
		return
	}
	start, ok := leadfile.StartOf(ps, pid)
	if !ok {
		return
	}
	if was, runs := leadfile.StartOf(ps, lead.Pid); runs && (was == lead.Start || lead.Start == leadfile.NoStart) {
		return
	}
	row := leadfile.Row{Kind: leadfile.KindClaim, Session: r.id, Pid: pid, Start: start, At: r.d.now()}
	if err := r.file.Append(row); err != nil {
		_, _ = fmt.Fprintln(r.c.stderr, "lead: "+err.Error())
	}
}

// takeBack is the --take-back run: a take-back row, unless the session leads already, then settle.
func (r *leadCmdRun) takeBack() int {
	rows, code, ok := r.read()
	if !ok {
		return code
	}
	pid := leadCmdPid(r.d.getenv(leadfile.EnvPid))
	start := r.start(pid)
	out := leadfile.Replay(rows).TakeBack(r.id, pid, start, r.d.now())
	if out.Result == leadfile.Already {
		return r.leads(leadCmdLineAlready)
	}
	if err := r.file.Append(*out.Row); err != nil {
		return r.c.die(leadCmdTakeBackExit, fmt.Sprintf(leadCmdLineNoBack, err.Error()))
	}
	return r.settle(pid, start)
}

// read gives the file's rows, or says why it cannot and gives false with the code to exit with: a
// claim warns and prints the bad-file line, exit 0; a take-back exits leadCmdTakeBackExit with one line.
func (r *leadCmdRun) read() ([]leadfile.Row, int, bool) {
	rows, err := r.file.Read()
	if err == nil {
		return rows, 0, true
	}
	if r.back {
		return nil, r.c.die(leadCmdTakeBackExit, fmt.Sprintf(leadCmdLineNoBack, err.Error())), false
	}
	_, _ = fmt.Fprintln(r.c.stderr, "lead: "+err.Error())
	return nil, leadCmdSay(r.c, leadCmdLineBadFile), false
}

// settle reads the file again after the append and prints, and logs, what its replay now says.
func (r *leadCmdRun) settle(pid int, start string) int {
	rows, code, ok := r.read()
	if !ok {
		return code
	}
	state := leadfile.Replay(rows)
	if state.Lead != r.id {
		if sup, gone := state.Superseded(r.id); gone {
			return leadCmdSay(r.c, leadfile.SupersededLine(sup.At))
		}
		return leadCmdSay(r.c, fmt.Sprintf(leadCmdLineNoLead, leadCmdWhyNotLanded))
	}
	from, _, took := state.TookFrom(r.id)
	line, outcome := leadCmdLineTook, leadCmdTook
	switch {
	case took && r.back:
		line, outcome = fmt.Sprintf(leadCmdLineBack, from.Session, leadCmdPidText(from.Pid)), leadCmdTookBack+" "+from.Session
	case took && leadCmdSameProcess(from, pid, start):
		line, outcome = fmt.Sprintf(leadCmdLineRekeyed, from.Session), leadCmdRekeyed+" "+from.Session
	case took:
		line, outcome = fmt.Sprintf(leadCmdLineFrom, from.Session, leadCmdPidText(from.Pid)), leadCmdTookOver+" "+from.Session
	}
	if err := r.log.Append(r.d.now(), leadCmdCommand, r.id, outcome); err != nil {
		_, _ = fmt.Fprintln(r.c.stderr, "lead: no "+events.LogFile+" line: "+err.Error())
	}
	return r.leads(line)
}

// leads ends a run whose session is the lead: the project goes on the list of this machine's projects, but
// for the forbidden checkout, whose lead file takes no row either, and line is printed.
func (r *leadCmdRun) leads(line string) int {
	if !r.file.Forbidden {
		r.d.list(r.c.frame.project)
	}
	return leadCmdSay(r.c, line)
}

// leadsByProcess reports whether the caller, refused by its id, is the lead's own process: an old id
// a rekey left behind. It reads ps only when pid is the lead row's, so any other superseded session
// reads none.
func (r *leadCmdRun) leadsByProcess(lead leadfile.Row, pid int) bool {
	if pid <= 0 || lead.Pid != pid || lead.Start == leadfile.NoStart {
		return false
	}
	return leadCmdSameProcess(lead, pid, r.start(pid))
}

// start gives pid's start from one ps read, NoStart for a pid of 0, a read that failed or no row
// whose pid is exactly pid.
func (r *leadCmdRun) start(pid int) string {
	if pid <= 0 {
		return leadfile.NoStart
	}
	ps, err := r.d.agents.Processes(leadfile.PsColumns, leadCmdPsBound)
	if err != nil {
		return leadfile.NoStart
	}
	if start, ok := leadfile.StartOf(ps, pid); ok {
		return start
	}
	return leadfile.NoStart
}

// background reports whether pid is a background session's process, from a ps read of its own: the
// start's read is not -ww, and its text must stay as the lead file's other readers compare it. A pid of
// 0 gives false, and so does a read that failed, with one warning on stderr.
func (r *leadCmdRun) background(pid int) bool {
	if pid <= 0 {
		return false
	}
	ps, err := r.d.agents.ProcessesWide(leadfile.PsKindColumns, leadCmdPsBound)
	if err != nil {
		_, _ = fmt.Fprintln(r.c.stderr, "lead: cannot tell whether this session is in the background, so it claims: ps: "+err.Error())
		return false
	}
	return leadfile.Background(ps, pid)
}

// leadCmdPid is CLAUDE_PID as a number, 0 when it is unset or not a whole number above 0.
func leadCmdPid(raw string) int {
	pid, err := strconv.Atoi(raw)
	if err != nil || pid <= 0 || strconv.Itoa(pid) != raw {
		return 0
	}
	return pid
}

// leadCmdPidText is the took-from line's pid part.
func leadCmdPidText(pid int) string {
	if pid == 0 {
		return "pid not recorded"
	}
	return "pid " + strconv.Itoa(pid)
}

// leadCmdSameProcess reports whether row was written by the process pid with start: a pid of 0 or a
// start of NoStart, on either side, never matches.
func leadCmdSameProcess(row leadfile.Row, pid int, start string) bool {
	return pid > 0 && start != leadfile.NoStart && row.Pid == pid && row.Start == start
}

// leadCmdSupersededProcess gives the latest time a session whose row pid with start wrote was
// superseded, and true, when one was: the caller is that session under a new id, so its claim is
// refused too. The latest, since a rekey supersedes the process's old id at the rekey's time, and the
// process lost the lead only when its last id was superseded.
func leadCmdSupersededProcess(rows []leadfile.Row, state leadfile.State, pid int, start string) (time.Time, bool) {
	var at time.Time
	found := false
	for _, row := range rows {
		if !leadCmdSameProcess(row, pid, start) {
			continue
		}
		if sup, gone := state.Superseded(row.Session); gone && (!found || sup.At.After(at)) {
			at, found = sup.At, true
		}
	}
	return at, found
}

// leadCmdSay prints line and a newline on stdout and gives 0: a stdout that fails to take it changes
// nothing the entry did.
func leadCmdSay(c *call, line string) int {
	_, _ = io.WriteString(c.stdout, line+"\n")
	return 0
}
