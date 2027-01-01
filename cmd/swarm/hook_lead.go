package main

import (
	"github.com/redscaresu/swarm-dev/internal/agentenv"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/leadfile"
	"github.com/redscaresu/swarm-dev/internal/leadsession"
)

// The environment the session folder is found from (leadsession.SessionDir).
const (
	hookLeadProjectDirEnv = "CLAUDE_PROJECT_DIR"
	hookLeadConfigDirEnv  = "CLAUDE_CONFIG_DIR"
	hookLeadHomeEnv       = "HOME"
)

// hookLead finds the lead's project for the two hooks that act only in the lead's session,
// _lead-stop and _user-caught-reminder.
type hookLead struct {
	store   iface.Store
	repo    iface.Repo
	agents  iface.AgentRunner // its Processes reads the session's start
	getenv  func(string) string
	session string // the hook input's session_id, "" when it has none
}

// project is the project whose lead's session this is, and true; or "" and false for a session that is
// no lead's: leadsession.SessionProject's from CLAUDE_PROJECT_DIR, then cwd, and the agent, gh caller
// and project settings.
func (h hookLead) project(cwd string) (string, bool) {
	return leadsession.SessionProject(h.repo, h.store,
		leadsession.Dirs{Cwd: cwd, ProjectDir: h.getenv(hookLeadProjectDirEnv),
			ConfigDir: h.getenv(hookLeadConfigDirEnv), Home: h.getenv(hookLeadHomeEnv)},
		leadsession.Session{Agent: h.getenv(agentenv.SwarmAgent), GhCaller: h.getenv(agentenv.SwarmGhCaller),
			Project: h.getenv(agentenv.SwarmProject)},
		h.leads)
}

// leads reports whether project's lead file names this session as the lead, as swarm.sh lead tells it:
// by the session's id, else by CLAUDE_PID and its start (leadCmdSameProcess), since a /clear changes the
// id alone. An id ValidID refuses, no lead file, one that cannot be read and a failed ps read each give
// false. It reads ps only when the id is not the lead's and CLAUDE_PID is the lead row's.
func (h hookLead) leads(project string) bool {
	if !leadfile.ValidID(h.session) {
		return false
	}
	rows, err := leadfile.File{Store: h.store, Path: leadfile.Path(project)}.Read()
	if err != nil {
		return false
	}
	state := leadfile.Replay(rows)
	if state.Lead == h.session {
		return true
	}
	pid := leadCmdPid(h.getenv(leadfile.EnvPid))
	if pid == 0 || pid != state.LeadRow.Pid {
		return false
	}
	ps, err := h.agents.Processes(leadfile.PsColumns, leadCmdPsBound)
	if err != nil {
		return false
	}
	start, ok := leadfile.StartOf(ps, pid)
	return ok && leadCmdSameProcess(state.LeadRow, pid, start)
}
