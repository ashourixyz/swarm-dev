// Package panes holds herdrState, which may read agent_status, Status, and AgentState.
package panes

type Session struct{}

// herdrState reads agent_status, as its entry allows.
func herdrState(a map[string]any) any {
	return a["agent_status"]
}

// Status hands herdrState's read on, as its entry allows.
func Status(a map[string]any) any { return herdrState(a) }

// AgentState gives herdr's word only when s is nil.
func AgentState(a, n string, s *Session) string {
	if s != nil {
		return a
	}
	return n
}

// pane has a field and a method named AgentState, which are not the function.
type pane struct{ AgentState string }

func (p pane) state() string { return p.AgentState }

func newPane() pane { return pane{AgentState: "idle"} }
