// Package stuckrows holds listedStatus, which may read agent_status.
package stuckrows

// listedStatus reads it in a function literal inside it.
func listedStatus() func(map[string]any) any {
	return func(a map[string]any) any { return a["agent_status"] }
}
