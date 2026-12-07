// Package herdrwait holds agentStatus and paneEvent, which may read agent_status.
package herdrwait

func agentStatus(a map[string]any) any {
	return a["agent_status"]
}

// paneEvent decodes agent_status into a struct inside it, and names a longer event kind.
func paneEvent(kind string) any {
	_ = kind == "pane.agent_status_changed"
	var e struct {
		Status string `json:"agent_status"`
	}
	return e
}
