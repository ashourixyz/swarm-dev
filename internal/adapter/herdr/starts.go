package herdr

import "github.com/redscaresu/swarm-dev/internal/iface"

var _ iface.Starts = Runner{}

// AgentStart runs herdr agent start a.Name --kind a.Kind --pane a.Pane --timeout <a.Timeout in ms> --
// a.Args... from PATH, as start_agent does, killing herdr once shellsMargin past a.Timeout passes.
func (r Runner) AgentStart(a iface.AgentStartArgs) iface.HerdrCall {
	args := append([]string{"agent", "start", a.Name, "--kind", a.Kind, "--pane", a.Pane, "--timeout", shellsMs(a.Timeout), "--"}, a.Args...)
	return panesRun(r, a.Timeout+shellsMargin, args...)
}

// ReportAgent reports as ReportAgentWithin does, killing herdr once panesWait passes, as start_agent
// reports the command that resumes its agent.
func (r Runner) ReportAgent(pane string, rep iface.AgentReport) iface.HerdrCall {
	return r.ReportAgentWithin(panesWait, pane, rep)
}
