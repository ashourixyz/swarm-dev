// Package panes calls its own AgentState with no session, and reads agent_status where no entry
// lists it. TestAgentStatusFixtures names its lines, so keep them where they are.
package panes

type Session struct{}

func AgentState(a, n string, s *Session) string { return a + n }

func other() string {
	return AgentState("a", "n", nil)
}

func herdr(a map[string]any) any {
	return a["agent_status"]
}

// alias calls AgentState through a value, which hides the nil session.
func alias() string {
	f := AgentState
	return f("a", "n", nil)
}
