package main

import (
	"strconv"

	"github.com/redscaresu/swarm-dev/internal/adapter/herdr"
	"github.com/redscaresu/swarm-dev/internal/bgtasks"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/sessions"
)

// turnStoppedArgs is how many arguments _turn-stopped takes: <agents.tsv> <name> <projects> <herdr status>.
const turnStoppedArgs = 4

// turnStoppedNo is _turn-stopped's exit code when the agent has not stopped, or its log cannot be read.
const turnStoppedNo = 1

func init() {
	// bash's turn_stopped ran it for a conductor's wait --idle; the wait (wait.go) now reads
	// bgtasks.Stopped in process.
	register("_turn-stopped", entry{needsFrame: true, run: func(c *call) int {
		return turnStoppedCmd(c, herdr.Runner{})
	}})
}

// turnStoppedCmd is the _turn-stopped entry, which bash's turn_stopped ran as
// `binary_run _turn-stopped <agents.tsv> <name> <projects> <herdr status>`. It exits 0 when <name>'s
// turn is over with nothing live to wake it (bgtasks.Stopped, over the log of the session agents.tsv
// records for it, found under <projects> taken as a glob pattern, and herdr's status for it), asking
// runner whether a process holds each task's output file. It exits turnStoppedNo otherwise: for a turn
// under way, a live task, no session, or a log it cannot read, since nothing then shows the turn is
// over. A log line Scan cannot read gives one line on stderr too. It prints nothing on stdout and
// writes nothing. With another count of arguments it exits exitUsage with one line.
func turnStoppedCmd(c *call, runner iface.AgentRunner) int {
	if len(c.args) != turnStoppedArgs {
		return c.die(exitUsage, "_turn-stopped takes <agents.tsv> <name> <projects> <herdr status>, and was given "+
			strconv.Itoa(len(c.args))+" argument(s)")
	}
	s := sessions.Sessions{Store: c.store, Projects: c.args[2]}
	lines, ok := s.Log(s.SessionID(c.args[0], c.args[1]))
	if !ok {
		return turnStoppedNo
	}
	stopped, err := bgtasks.Stopped(lines, c.args[3], runner) // outcome-scan: ok herdr's status argument; no file is read
	if err != nil {
		// A stderr that fails to take the line leaves the same exit code, which is what bash reads.
		_, _ = c.stderr.Write([]byte("swarm: _turn-stopped: " + err.Error() + "\n"))
		return turnStoppedNo
	}
	if !stopped {
		return turnStoppedNo
	}
	return 0
}
