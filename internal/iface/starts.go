package iface

import "time"

// Starts starts an agent in a pane and reports the command that resumes it, as start_agent does in
// bin/lib/agents.sh. It sits in its own file, so AgentRunner in iface.go is unchanged until a start
// story embeds it. herdr.Runner is its one implementation (internal/adapter/herdr).
type Starts interface {
	// AgentStart runs herdr agent start a.Name --kind a.Kind --pane a.Pane --timeout <a.Timeout in
	// ms> -- a.Args..., killing herdr only once a fixed margin past a.Timeout passes, so herdr's own
	// timeout ends it first.
	AgentStart(a AgentStartArgs) HerdrCall
	// ReportAgent runs herdr pane report-agent pane --source r.Source --agent r.Agent --state r.State
	// --seq r.Seq --agent-session-id r.Session -- r.Argv..., killing herdr once a short fixed bound
	// passes.
	ReportAgent(pane string, r AgentReport) HerdrCall
}

// AgentStartArgs is one herdr agent start.
type AgentStartArgs struct {
	Name, Kind, Pane string        // the agent's name, its kind (claude or codex) and the pane it starts in
	Timeout          time.Duration // herdr's --timeout, passed in whole milliseconds
	Args             []string      // the agent's own arguments, after --
}

// AgentReport is the state and resume command herdr pane report-agent records for a pane's agent.
type AgentReport struct {
	Source, Agent, State string   // such as swarm, claude and idle
	Seq                  int64    // the report's order, bash's time in nanoseconds
	Session              string   // the agent's session id
	Argv                 []string // the command that resumes the agent, after --
}
