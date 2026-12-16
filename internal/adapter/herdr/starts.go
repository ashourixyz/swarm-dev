package herdr

import (
	"strconv"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

var _ iface.Starts = Runner{}

// AgentStart runs herdr agent start a.Name --kind a.Kind --pane a.Pane --timeout <a.Timeout in ms> --
// a.Args... from PATH, as start_agent does, killing herdr once shellsMargin past a.Timeout passes.
func (r Runner) AgentStart(a iface.AgentStartArgs) iface.HerdrCall {
	args := append([]string{"agent", "start", a.Name, "--kind", a.Kind, "--pane", a.Pane, "--timeout", shellsMs(a.Timeout), "--"}, a.Args...)
	return panesRun(r, a.Timeout+shellsMargin, args...)
}

// ReportAgent runs herdr pane report-agent pane --source rep.Source --agent rep.Agent --state
// rep.State --seq rep.Seq --agent-session-id rep.Session -- rep.Argv... from PATH, as start_agent reports the command
// that resumes its agent, killing herdr once panesWait passes.
func (r Runner) ReportAgent(pane string, rep iface.AgentReport) iface.HerdrCall {
	args := append([]string{"pane", "report-agent", pane, "--source", rep.Source, "--agent", rep.Agent, "--state", rep.State,
		"--seq", strconv.FormatInt(rep.Seq, 10), "--agent-session-id", rep.Session, "--"}, rep.Argv...)
	return panesRun(r, panesWait, args...)
}
