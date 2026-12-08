// Package rules names agent_status only inside longer strings, which are no read.
package rules

// kinds names herdr's event kind, a longer literal.
func kinds() []string { return []string{"pane.agent_status_changed"} }

// fixture is a JSON string that holds the key.
func fixture() string { return `{"agent_status": "idle"}` }

// event decodes other keys: a field named for the status under another tag, and a longer key.
type event struct {
	AgentStatus string `json:"status"`
	Changed     string `json:"agent_status_changed"`
}
