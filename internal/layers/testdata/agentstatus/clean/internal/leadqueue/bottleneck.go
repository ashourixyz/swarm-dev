// Package leadqueue holds herdrKeyStatus, a constant that may name agent_status.
package leadqueue

// herdrKeyStatus is herdr's agent status key, in a declaration of its own as the real package has it.
const herdrKeyStatus = "agent_status"

// status reads the entry through the constant, which is no read of its own.
func status(a map[string]any) any { return a[herdrKeyStatus] }
