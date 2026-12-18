package iface

import "time"

// ReportsWithin reports a pane's agent to herdr within a bound the caller gives, as herdr_idle in
// bin/lib/agents.sh does within TELL_HERDR_WAIT. It sits in its own file, off Starts, so no Starts
// double changes. herdr.Runner is its one implementation (internal/adapter/herdr).
type ReportsWithin interface {
	// ReportAgentWithin runs herdr pane report-agent pane --source r.Source --agent r.Agent --state
	// r.State --seq r.Seq --agent-session-id r.Session -- r.Argv..., killing herdr once bound passes.
	ReportAgentWithin(bound time.Duration, pane string, r AgentReport) HerdrCall
}
