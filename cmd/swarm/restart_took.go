package main

import (
	"strconv"

	"github.com/redscaresu/swarm-dev/internal/report"
	"github.com/redscaresu/swarm-dev/internal/sessions"
)

// restartTookArgs is how many arguments _restart-took takes: <projects> <session>.
const restartTookArgs = 2

// restartTookNone is _restart-took's exit code for a session whose log holds no prompt, or that has no
// log, or whose log cannot be read or scanned.
const restartTookNone = 1

func init() {
	// tests/diff_fixtures_restart.sh's fx_restart_took_body runs it; restart (restart.go) reads
	// sessions.Sessions.TookPrompt in process, where bash's restart_took ran this entry.
	register("_restart-took", entry{needsFrame: true, run: restartTook})
}

// restartTook is the _restart-took entry, `_restart-took <projects> <session>`, as bash's restart_took
// ran it. It finds the session's log under <projects> (report.Logs.SessionLog, with no
// archive) and exits 0 when that log holds a user prompt (sessions.Sessions.TookPrompt): the brief, or a
// later prompt, landed, so restart reopens the session. It exits restartTookNone, printing nothing, for
// no log or a log with no prompt. For a log it cannot read, or a line before any prompt where the inline
// Python raised, it says why on stderr and exits restartTookNone too, as that Python exited non-zero.
// It prints nothing on stdout and writes nothing. With any other number of arguments it exits exitUsage
// with one line.
func restartTook(c *call) int {
	if len(c.args) != restartTookArgs {
		return c.die(exitUsage, "_restart-took takes <projects> <session>, and was given "+
			strconv.Itoa(len(c.args))+" argument(s)")
	}
	path := report.Logs{Store: c.store}.SessionLog(c.args[0], c.args[1], "")
	took, err := sessions.Sessions{Store: c.store, Projects: c.args[0]}.TookPrompt(path)
	if err != nil {
		return c.die(restartTookNone, "_restart-took: "+err.Error())
	}
	if !took {
		return restartTookNone
	}
	return 0
}
