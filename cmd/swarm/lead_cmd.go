package main

import (
	"fmt"
	"io"
	"os"
	"strconv"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/herdr"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/events"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/leadfile"
)

// leadCmdUsage is the lead entry's usage line: it takes no argument yet.
const leadCmdUsage = "usage: swarm.sh lead"

// leadCmdAgentExit is the exit code of a call from an agent's session, which is never the lead.
const leadCmdAgentExit = 1

// The variables that mark an agent's session, as hooks/lead-session.sh's lead_project reads them.
const (
	leadCmdEnvAgent    = "SWARM_AGENT"
	leadCmdEnvGhCaller = "SWARM_GH_CALLER"
)

// leadCmdPsBound is how long the one ps read may take before it is killed and its start recorded as -.
const leadCmdPsBound = 5 * time.Second

// leadCmdBoardMark is the file under the board whose absence means no board yet.
const leadCmdBoardMark = "/stories/README.md"

// leadCmdCommand is the events.tsv command of the lead lines.
const leadCmdCommand = "lead"

// The events.tsv outcomes: took, or one of the others with the old lead's id after a space.
const (
	leadCmdTook     = "took"
	leadCmdTookOver = "took-over"
	leadCmdRekeyed  = "rekeyed"
)

// The lines the entry prints on stdout.
const (
	leadCmdLineTook     = "lead: this session took the lead"
	leadCmdLineAlready  = "lead: this session is the lead already"
	leadCmdLineFrom     = "lead: this session took the lead from session %s (%s)"
	leadCmdLineRekeyed  = "lead: this session is the lead already (its id changed from %s)"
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
	agents iface.AgentRunner // its Processes reads the session's start
	getenv func(string) string
	now    func() time.Time
}

func init() {
	register("lead", entry{needsFrame: true, run: func(c *call) int {
		return leadCmd(c, leadCmdDeps{store: c.store, agents: herdr.Runner{}, getenv: os.Getenv, now: clock.Real})
	}})
}

// leadCmd is the lead entry, swarm.sh lead: the session it runs in takes this board's lead file
// (leadfile), or learns it leads already or was superseded. Its session is the pair of
// CLAUDE_CODE_SESSION_ID and CLAUDE_PID with that pid's start: a caller is the session of a row when
// either its id is the row's, or its pid and start are the row's (a pid of 0, or a start of -, never
// matches). In order, each step writing nothing:
//   - an argument exits exitUsage, and an agent's session (SWARM_AGENT or SWARM_GH_CALLER set) exits
//     leadCmdAgentExit, each with one line;
//   - no board, no session id or one ValidID refuses, and a lead file Read refuses each print why no
//     lead is recorded and exit 0, a bad file with one warning on stderr naming its line;
//   - Claim. Already and Refused, by id, write nothing and log nothing, and read no ps but for a
//     refused id whose CLAUDE_PID is the lead row's: an old id of the lead's own process is the lead;
//   - otherwise one ps read gives the start of CLAUDE_PID. A caller that is the lead's process under a
//     new id rekeys: its row keeps the lead with the new id. One that is a superseded session's
//     process prints the superseded line and writes nothing. Any other appends its claim.
//
// After an append it reads the file again and prints what the replay says: took, took-from, rekeyed,
// or superseded when another claim landed after its own. Only took, took-over and rekeyed log a lead
// line. A failed append warns and prints the no-lead line. Every path past the agent check exits 0.
func leadCmd(c *call, d leadCmdDeps) int {
	if len(c.args) != 0 {
		return c.die(exitUsage, leadCmdUsage)
	}
	if d.getenv(leadCmdEnvAgent) != "" || d.getenv(leadCmdEnvGhCaller) != "" {
		return c.die(leadCmdAgentExit, "lead: an agent's session takes no lead ("+leadCmdEnvAgent+" or "+leadCmdEnvGhCaller+" is set)")
	}
	if _, err := d.store.Stat(c.frame.board + leadCmdBoardMark); err != nil {
		return leadCmdSay(c, fmt.Sprintf(leadCmdLineNoLead, leadCmdWhyNoBoard))
	}
	id := d.getenv(leadfile.EnvSession)
	if id == "" {
		return leadCmdSay(c, fmt.Sprintf(leadCmdLineNoLead, leadCmdWhyNoID))
	}
	if !leadfile.ValidID(id) {
		return leadCmdSay(c, fmt.Sprintf(leadCmdLineNoLead, leadCmdWhyBadID))
	}
	log := events.New(d.store, c.frame.project, c.frame.home, c.stderr)
	r := &leadCmdRun{c: c, d: d, id: id, log: log,
		file: leadfile.File{Store: d.store, Path: leadfile.Path(c.frame.project), Forbidden: log.Forbidden()}}
	return r.claim()
}

// leadCmdRun is one run of the entry past its checks.
type leadCmdRun struct {
	c    *call
	d    leadCmdDeps
	id   string
	file leadfile.File
	log  *events.Appender
}

// claim reads the file, makes the claim and says what it did.
func (r *leadCmdRun) claim() int {
	rows, ok := r.read()
	if !ok {
		return 0
	}
	state := leadfile.Replay(rows)
	pid := leadCmdPid(r.d.getenv(leadfile.EnvPid))
	out := state.Claim(r.id, pid, leadfile.NoStart, r.d.now())
	switch out.Result {
	case leadfile.Already:
		return leadCmdSay(r.c, leadCmdLineAlready)
	case leadfile.Refused:
		if r.leadsByProcess(state.LeadRow, pid) {
			return leadCmdSay(r.c, leadCmdLineAlready)
		}
		return leadCmdSay(r.c, leadfile.SupersededLine(out.At))
	}
	start := r.start(pid)
	rekey := out.Result == leadfile.TookOver && leadCmdSameProcess(out.From, pid, start)
	if at, gone := leadCmdSupersededProcess(rows, state, pid, start); gone && !rekey {
		return leadCmdSay(r.c, leadfile.SupersededLine(at))
	}
	out.Row.Start = start
	if err := r.file.Append(*out.Row); err != nil {
		_, _ = fmt.Fprintln(r.c.stderr, "lead: "+err.Error())
		return leadCmdSay(r.c, fmt.Sprintf(leadCmdLineNoLead, leadCmdWhyNoWrite))
	}
	return r.settle(pid, start)
}

// read gives the file's rows, or prints why it cannot and gives false.
func (r *leadCmdRun) read() ([]leadfile.Row, bool) {
	rows, err := r.file.Read()
	if err != nil {
		_, _ = fmt.Fprintln(r.c.stderr, "lead: "+err.Error())
		leadCmdSay(r.c, leadCmdLineBadFile)
		return nil, false
	}
	return rows, true
}

// settle reads the file again after the append and prints, and logs, what its replay now says.
func (r *leadCmdRun) settle(pid int, start string) int {
	rows, ok := r.read()
	if !ok {
		return 0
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
	case took && leadCmdSameProcess(from, pid, start):
		line, outcome = fmt.Sprintf(leadCmdLineRekeyed, from.Session), leadCmdRekeyed+" "+from.Session
	case took:
		line, outcome = fmt.Sprintf(leadCmdLineFrom, from.Session, leadCmdPidText(from.Pid)), leadCmdTookOver+" "+from.Session
	}
	if err := r.log.Append(r.d.now(), leadCmdCommand, r.id, outcome); err != nil {
		_, _ = fmt.Fprintln(r.c.stderr, "lead: no "+events.LogFile+" line: "+err.Error())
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
