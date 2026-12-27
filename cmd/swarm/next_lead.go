package main

// next_lead.go is next's superseded check: in a session the lead file marks superseded, next prints
// internal/leadfile's SupersededLine and nothing else. nextCmd runs it before newNextWire, so such a
// session reads nothing more. _step never runs it: its cache key holds no session, so its answer
// would reach the other session. board-pr, finish and drop make the same check (boardPRSuperseded),
// and so does merge before its claim (merge_front.go's routeDeps).

import (
	"fmt"
	"os"
	"strconv"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/herdr"
	"github.com/redscaresu/swarm-dev/internal/leadfile"
)

// nextLeadPsBound is how long the one ps read of the pid half may take before it is killed and read
// as failed, which leaves the session the lead.
const nextLeadPsBound = 5 * time.Second

// nextLeadWarn is the stderr line for a lead file that cannot be read: the command's name, then why.
const nextLeadWarn = "warning: %s does not check for a superseded session, as the lead file cannot be read: %v\n"

// nextLeadSuperseded gives the superseded: line when this session is superseded, else "". A session
// is CLAUDE_CODE_SESSION_ID and CLAUDE_PID with its start: it is superseded when the lead file marks
// its id superseded and it is not the current lead row's process (nextLeadSameProcess). No id, an id
// ValidID refuses, no file and an id not marked give "" and start no process; ps is read only for a
// marked id whose pid is the lead row's. A file that cannot be read gives one warning: line on stderr,
// naming the command name, and "". It never writes the file.
func nextLeadSuperseded(c *call, name string, ps func() (string, error)) string {
	id := os.Getenv(leadfile.EnvSession)
	if !leadfile.ValidID(id) {
		return ""
	}
	rows, err := leadfile.File{Store: c.store, Path: leadfile.Path(c.frame.project)}.Read()
	if err != nil {
		_, _ = fmt.Fprintf(c.stderr, nextLeadWarn, name, err) // a stderr that fails cannot change the command's lines
		return ""
	}
	state := leadfile.Replay(rows)
	sup, ok := state.Superseded(id)
	if !ok || nextLeadSameProcess(state.LeadRow, os.Getenv(leadfile.EnvPid), ps) {
		return ""
	}
	return leadfile.SupersededLine(sup.At)
}

// nextLeadSameProcess says the caller, whose CLAUDE_PID is pidEnv, is the lead row's process: the pid is
// the row's, and ps does not show it at another start or not at all, as a reused pid would be. A ps that
// fails or outlasts its bound shows neither, so it never makes the lead superseded. A pid of 0, not a
// number or not the row's never matches and reads no ps. A row with a start of - matches no start ps gives.
func nextLeadSameProcess(lead leadfile.Row, pidEnv string, ps func() (string, error)) bool {
	pid, err := strconv.Atoi(pidEnv)
	if err != nil || pid <= 0 || pid != lead.Pid {
		return false
	}
	out, err := ps()
	if err != nil {
		return true
	}
	start, ok := leadfile.StartOf(out, pid)
	return ok && start == lead.Start
}

// nextLeadPs is the real ps read of the pid half: ps -A -o leadfile.PsColumns, bounded.
func nextLeadPs(c *call) func() (string, error) {
	return func() (string, error) {
		return herdr.Runner{Ctx: c.ctx}.Processes(leadfile.PsColumns, nextLeadPsBound)
	}
}
