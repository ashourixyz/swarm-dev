package main

// next_lead.go is next's superseded check: in a session the lead file marks superseded, next prints
// internal/leadfile's SupersededLine and nothing else. nextCmd runs it before newNextWire, so such a
// session reads nothing more. _step never runs it: its cache key holds no session, so its answer
// would reach the other session.

import (
	"fmt"
	"os"
	"strconv"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/herdr"
	"github.com/redscaresu/swarm-dev/internal/leadfile"
)

// nextLeadPsBound is how long next's one ps read may take before it is killed and read
// as failed.
const nextLeadPsBound = 5 * time.Second

// nextLeadWarn starts the stderr line for a lead file that cannot be read.
const nextLeadWarn = "warning: next does not check for a superseded session or a took-over lead, as the lead file cannot be read: "

// nextLeadSuperseded gives the superseded: line when this session is superseded, else "". A session
// is CLAUDE_CODE_SESSION_ID and CLAUDE_PID with its start: it is superseded when the lead file marks
// its id superseded and its pid and start are not the current lead row's. No id, an id ValidID
// refuses, no file and an id not marked give "" and start no process; ps is read only for a marked
// id. A file that cannot be read gives "": nextLeadReadFile has said why. It never writes the file.
func nextLeadSuperseded(lead nextLeadRead, ps func() (string, error)) string {
	id := os.Getenv(leadfile.EnvSession)
	if !leadfile.ValidID(id) || lead.err != nil {
		return ""
	}
	state := leadfile.Replay(lead.rows)
	sup, ok := state.Superseded(id)
	if !ok || nextLeadSameProcess(state.LeadRow, os.Getenv(leadfile.EnvPid), ps) {
		return ""
	}
	return leadfile.SupersededLine(sup.At)
}

// nextLeadRead is the lead file as one next run reads it, once, for both the superseded check and the
// took-over line (next_took_over.go): its rows, or why it cannot be read.
type nextLeadRead struct {
	rows []leadfile.Row
	err  error
}

// nextLeadReadFile reads the project's lead file. A file that cannot be read gives one warning: line
// on stderr, which stands for both readers. A missing file is no rows and no error.
func nextLeadReadFile(c *call) nextLeadRead {
	rows, err := leadfile.File{Store: c.store, Path: leadfile.Path(c.frame.project)}.Read()
	if err != nil {
		_, _ = fmt.Fprintln(c.stderr, nextLeadWarn+err.Error()) // a stderr that fails cannot change next's lines
	}
	return nextLeadRead{rows: rows, err: err}
}

// nextLeadSameProcess says the caller's CLAUDE_PID, pidEnv, is the lead row's pid and that process's
// start, which ps gives, is the row's recorded start. A pid of 0 or not a number, a start of -, a ps
// that fails and a pid alive with another start never match.
func nextLeadSameProcess(lead leadfile.Row, pidEnv string, ps func() (string, error)) bool {
	pid, err := strconv.Atoi(pidEnv)
	if err != nil || pid <= 0 || pid != lead.Pid || lead.Start == leadfile.NoStart {
		return false
	}
	out, err := ps()
	if err != nil {
		return false
	}
	start, ok := leadfile.StartOf(out, pid)
	return ok && start == lead.Start
}

// nextLeadPs is the real ps read: ps -A -o leadfile.PsColumns, bounded, run at most once however
// often it is called, so the superseded check and the took-over line share one read.
func nextLeadPs(c *call) func() (string, error) {
	var out string
	var err error
	done := false
	return func() (string, error) {
		if !done {
			out, err = herdr.Runner{Ctx: c.ctx}.Processes(leadfile.PsColumns, nextLeadPsBound)
			done = true
		}
		return out, err
	}
}
