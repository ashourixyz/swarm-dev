package herdr

import (
	"strconv"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

var _ iface.ReportsWithin = Runner{}

// ReportAgentWithin runs herdr pane report-agent pane --source rep.Source --agent rep.Agent --state
// rep.State --seq rep.Seq --agent-session-id rep.Session -- rep.Argv... from PATH, as herdr_idle and
// start_agent report an agent, killing herdr once bound passes.
func (r Runner) ReportAgentWithin(bound time.Duration, pane string, rep iface.AgentReport) iface.HerdrCall {
	args := append([]string{"pane", "report-agent", pane, "--source", rep.Source, "--agent", rep.Agent, "--state", rep.State,
		"--seq", strconv.FormatInt(rep.Seq, 10), "--agent-session-id", rep.Session, "--"}, rep.Argv...)
	return panesRun(r, bound, args...)
}
