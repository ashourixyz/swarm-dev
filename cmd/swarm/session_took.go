package main

import (
	"fmt"
	"io"
	"strconv"

	"github.com/redscaresu/swarm-dev/internal/report"
	"github.com/redscaresu/swarm-dev/internal/sessions"
)

// sessionMarkArgs is how many arguments _session-mark takes: <agents.tsv> <name> <projects>.
const sessionMarkArgs = 3

// sessionTookArgs is how many arguments _session-took takes:
// <agents.tsv> <name> <projects> <mark> <line> <logonly>.
const sessionTookArgs = 6

// tookNot is _session-took's exit when the session shows no sign it took the prompt.
const tookNot = 1

func init() {
	// bash's session_mark and session_took (bin/lib/agents.sh) run them in place of their inline Python.
	register("_session-mark", entry{needsFrame: true, run: sessionMark})
	register("_session-took", entry{needsFrame: true, run: sessionTook})
}

// sessionMark is the _session-mark entry, which bash's session_mark ran as
// `binary_run _session-mark <agents.tsv> <name> <projects>`. It prints the byte size of the main log
// (report.Logs.SessionLog under <projects>) of <name>'s session (sessions.SessionID in <agents.tsv>),
// or 0 when it has no session or no log, and exits 0. A log it finds and cannot stat prints nothing
// and exits 1 with one line on stderr, as the inline Python's traceback failed it, and writes no die
// file. It writes nothing. With any other number of
// arguments it exits exitUsage with one line. bash's session_mark is gone: _deliver-prompt reads the
// mark itself (sessionTookMark) and carries on without it on that failure.
func sessionMark(c *call) int {
	if len(c.args) != sessionMarkArgs {
		return c.die(exitUsage, "_session-mark takes <agents.tsv> <name> <projects>, and was given "+
			strconv.Itoa(len(c.args))+" argument(s)")
	}
	size, err := sessionTookMark(c, c.args[0], c.args[1], c.args[2])
	if err != nil {
		_, _ = fmt.Fprintln(c.stderr, "swarm: _session-mark: "+err.Error())
		return 1
	}
	// A stdout that fails to take the line leaves bash an empty mark, which session_took reads as no
	// number and so as not taken, as a failed python3 left it.
	_, _ = fmt.Fprintln(c.stdout, size)
	return 0
}

// sessionTookMark is _session-mark's read, which _deliver-prompt makes too: the byte size of the main
// log of <name>'s session in <agents>, under <projects>, 0 when it has no session or no log, or the
// error of a log it finds and cannot stat.
func sessionTookMark(c *call, agents, name, projects string) (int64, error) {
	path := sessionPath(c, sessions.Sessions{Store: c.store}.SessionID(agents, name), projects)
	if path == "" {
		return 0, nil
	}
	info, err := c.store.Stat(path)
	if err != nil {
		return 0, err
	}
	return info.Size(), nil
}

// sessionTook is the _session-took entry, which bash's session_took runs as
// `binary_run _session-took <agents.tsv> <name> <projects> <mark> <line> <logonly>`, with Claude Code's
// listing on stdin. It exits 0 when <name>'s session shows it took a prompt: unless <logonly> is set,
// the listing shows the session busy or waiting (sessions.Listed; a listing that is not UTF-8 reads
// as no JSON, so as unknown); else its main log has, past byte
// <mark>, a user prompt holding <line> (sessions.PromptHolds). Else it exits tookNot: for no session,
// no log, an empty <line>, a <mark> that is no whole number of 0 or more, a log it cannot read past
// the mark, and a log line PromptHolds fails on. It prints nothing, writes nothing, and reads stdin
// only without <logonly>, as the inline Python did. With any other number of arguments it exits
// exitUsage with one line.
func sessionTook(c *call) int {
	if len(c.args) != sessionTookArgs {
		return c.die(exitUsage, "_session-took takes <agents.tsv> <name> <projects> <mark> <line> <logonly>, and was given "+
			strconv.Itoa(len(c.args))+" argument(s)")
	}
	agents, name, projects, mark, line, logonly := c.args[0], c.args[1], c.args[2], c.args[3], c.args[4], c.args[5] // outcome-scan: ok c.args[4] is the <line> argument; this line reads no file's column
	var listing func() ([]byte, error)
	if logonly == "" {
		listing = func() ([]byte, error) { return io.ReadAll(c.stdin) }
	}
	if !sessionTookFor(c, sessionTookAsk{agents: agents, name: name, projects: projects, mark: mark, line: line}, listing) {
		return tookNot
	}
	return 0
}

// sessionTookAsk is what session_took asks of a session: the agents.tsv and projects folder that
// find it, the agent's name, and the log's mark and the prompt's line.
type sessionTookAsk struct {
	agents, name, projects, mark, line string
}

// sessionTookFor is _session-took's decision: true when listing (nil for logonly, which reads none)
// shows a's session busy or waiting, or its main log past a.mark holds a user prompt with a.line. A
// listing that fails reads as not taken, as the Python failed on a stdin it could not read.
func sessionTookFor(c *call, a sessionTookAsk, listing func() ([]byte, error)) bool {
	sid := sessions.Sessions{Store: c.store}.SessionID(a.agents, a.name)
	if listing != nil {
		data, err := listing()
		if err != nil {
			return false
		}
		if sessions.Listed(sid, string(data)) {
			return true
		}
	}
	from, err := strconv.ParseInt(a.mark, 10, 64)
	path := sessionPath(c, sid, a.projects)
	if err != nil || from < 0 || path == "" {
		return false
	}
	data, err := c.store.ReadFrom(path, from)
	if err != nil {
		return false
	}
	took, err := sessions.PromptHolds(data, a.line)
	return err == nil && took
}

// sessionPath is the main log of session sid (SessionID's), as the inline Python found it:
// report.Logs.SessionLog under <projects>, "" for no session or no log.
func sessionPath(c *call, sid, projects string) string {
	if sid == "" {
		return ""
	}
	return report.Logs{Store: c.store}.SessionLog(projects, sid, "")
}
