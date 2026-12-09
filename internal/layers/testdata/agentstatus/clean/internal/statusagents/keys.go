// Package statusagents holds keyStatus, a constant that may name agent_status.
package statusagents

// The keys of herdr's agent entry, in one group as the real package has them.
const (
	keyName   = "name"
	keyStatus = "agent_status"
)

// status reads the entry through the constant, which is no read of its own.
func status(a map[string]any) (any, any) { return a[keyName], a[keyStatus] }
