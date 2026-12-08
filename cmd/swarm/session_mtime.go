package main

import (
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/report"
	"github.com/redscaresu/swarm-dev/internal/sessions"
	"github.com/redscaresu/swarm-dev/internal/sessiontail"
)

// sessionMtimeArgs is how many arguments _session-mtime takes: <agents.tsv> <name> <projects>.
const sessionMtimeArgs = 3

// The parts of a session's subagents' logs: Claude Code writes each Task subagent's log under the
// folder named after the session, in subagents/, as <id>.jsonl.
const (
	sessionLogSuffix = ".jsonl"
	subagentsGlob    = "subagents/*.jsonl"
)

func init() {
	// bash's session_mtime (bin/lib/agents.sh) runs it in place of bin/lib/session_mtime.py.
	register("_session-mtime", entry{needsFrame: true, run: sessionMtime})
}

// sessionMtime is the _session-mtime entry, which bash's session_mtime runs as
// `binary_run _session-mtime <agents.tsv> <name> <projects>`. It prints the epoch second of <name>'s
// newest own work (sessionNewest) on one line, or an empty line when it has no session, no log or no
// own work in it. It reads through the store and writes nothing, and exits 0. With any other number
// of arguments it exits exitUsage with one line.
func sessionMtime(c *call) int {
	if len(c.args) != sessionMtimeArgs {
		return c.die(exitUsage, "_session-mtime takes <agents.tsv> <name> <projects>, and was given "+
			strconv.Itoa(len(c.args))+" argument(s)")
	}
	line := ""
	if t, ok := sessionNewest(c, c.args[0], c.args[1], c.args[2]); ok {
		line = strconv.FormatInt(t, 10)
	}
	// A stdout that fails to take the line leaves bash an empty answer, no sign, as a failed python3 did.
	_, _ = c.stdout.Write([]byte(line + "\n"))
	return 0
}

// sessionNewest is the newest own work of agent name, and true; or false with none. Its session is
// the one agents.tsv at log records (sessions.SessionID), its log the one report.Logs.SessionLog finds
// under projects, and the work the newest across that log and its Task subagents' logs
// (sessiontail.Newest): <log without .jsonl>/subagents/*.jsonl, that folder taken literally.
func sessionNewest(c *call, log, name, projects string) (int64, bool) {
	sid := sessions.Sessions{Store: c.store, Projects: projects}.SessionID(log, name)
	if sid == "" {
		return 0, false
	}
	path := report.Logs{Store: c.store}.SessionLog(projects, sid, "")
	if path == "" {
		return 0, false
	}
	paths := []string{path}
	// A bad pattern cannot come from a literal folder and this pattern; with none, the main log stands alone.
	side, _ := c.store.Glob(strings.TrimSuffix(path, sessionLogSuffix), subagentsGlob)
	return sessiontail.Newest(c.store, append(paths, side...))
}
