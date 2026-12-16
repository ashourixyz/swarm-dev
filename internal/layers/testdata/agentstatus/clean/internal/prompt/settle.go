// Package prompt holds keyStatus, a constant that may name agent_status.
package prompt

const keyStatus = "agent_status"

// status reads herdr's reply through the constant, which is no read of its own.
func status(a map[string]any) any { return a[keyStatus] }
