package restart

import (
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/sessions"
)

// RecordedCurrent is recorded_current: the session name is in now by the agents.tsv at agentsLog.
// That is its recorded session (sessions.SessionID) followed through Session to where a /clear moved
// it, or the recorded one itself when its resume command in resumeDir is missing or not resume_file's
// shape. It gives "" when none is recorded: no line, a codex agent, or no session.
func RecordedCurrent(st iface.Store, agentsLog, resumeDir, name string) string {
	rec := sessions.Sessions{Store: st}.SessionID(agentsLog, name)
	if rec == "" {
		return ""
	}
	if cur, ok := Session(st, resumeDir, rec); ok {
		return cur
	}
	return rec
}
