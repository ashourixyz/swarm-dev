package iface

import "time"

// Names renames herdr's agents, as internal/agentnames' Retire does for bash's retire_agent
// (bin/lib/agents.sh). It sits in its own file, so AgentRunner in iface.go is unchanged.
// herdr.Runner is its one implementation (internal/adapter/herdr).
type Names interface {
	// RenameAgent runs herdr agent rename pane name, its output dropped, and kills herdr once bound
	// passes. The error is for a herdr that could not start, that failed, or that bound cut short.
	RenameAgent(pane, name string, bound time.Duration) error
}
