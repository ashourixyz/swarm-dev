// Package agentnames holds FieldStatus, a constant that may name agent_status.
package agentnames

// FieldStatus is herdr's agent status key, in a declaration of its own as the real package has it.
const FieldStatus = "agent_status"

// field reads the entry through the constant, which is no read of its own.
func field(a map[string]any) any { return a[FieldStatus] }
