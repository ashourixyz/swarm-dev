package main

import (
	"strconv"

	"github.com/redscaresu/swarm-dev/internal/report"
	"github.com/redscaresu/swarm-dev/internal/sessions"
)

// sessionTookMark is bash's session_mark, the read deliverPromptSession (deliver_prompt.go) makes: the byte size of the main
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

// sessionTookAsk is what session_took asks of a session: the agents.tsv and projects folder that
// find it, the agent's name, and the log's mark and the prompt's line.
type sessionTookAsk struct {
	agents, name, projects, mark, line string
}

// sessionTookFor is session_took's decision: true when listing (nil for logonly, which reads none)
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
