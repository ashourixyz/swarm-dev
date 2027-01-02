package main

import (
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/report"
	"github.com/redscaresu/swarm-dev/internal/sessions"
	"github.com/redscaresu/swarm-dev/internal/sessiontail"
)

// sessionMtimeArgs is how many arguments sessionMtime takes: <agents.tsv> <name> <projects>.
const sessionMtimeArgs = 3

// The parts of a session's subagents' logs: Claude Code writes each Task subagent's log under the
// folder named after the session, in subagents/, as <id>.jsonl.
const (
	sessionLogSuffix = ".jsonl"
	subagentsGlob    = "subagents/*.jsonl"
)

// sessionMtime is bash's session_mtime, which `_mtime` runs (frame_arms.go) with the arguments
// `<agents.tsv> <name> <projects>`. It prints the epoch second of <name>'s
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
	// A stdout that fails to take the line leaves the caller an empty answer, no sign, as a failed python3 did.
	_, _ = c.stdout.Write([]byte(line + "\n"))
	return 0
}

// sessionNewest is the newest own work of agent name, and true; or false with none. Its session is
// the one agents.tsv at log records (sessions.SessionID), its log the one report.Logs.SessionLog finds
// under projects, and the work the newest across that log and its Task subagents' logs
// (sessiontail.Newest): <log without .jsonl>/subagents/*.jsonl, that folder taken literally.
func sessionNewest(c *call, log, name, projects string) (int64, bool) {
	sid := sessions.Sessions{Store: c.store, Projects: projects}.SessionID(log, name)
	path := report.Logs{Store: c.store}.SessionLog(projects, sid, "")
	if path == "" {
		return 0, false
	}
	return sessionNewestIn(c.store, path)
}

// sessionNewestIn is the newest own work in the session log at path and its Task subagents' logs, and
// true; or false with none.
func sessionNewestIn(s iface.Store, path string) (int64, bool) {
	paths := []string{path}
	// A bad pattern cannot come from a literal folder and this pattern; with none, the main log stands alone.
	side, _ := s.Glob(strings.TrimSuffix(path, sessionLogSuffix), subagentsGlob)
	return sessiontail.Newest(s, append(paths, side...))
}
