package iface

import "time"

// HookHerdr lists herdr's agents from a herdr the caller names, as the hooks run the herdr
// HERDR_BIN_PATH names, else herdr on PATH. It sits in its own file, so AgentRunner in iface.go is
// unchanged. herdr.Runner is its one implementation (internal/adapter/herdr).
type HookHerdr interface {
	// AgentsFrom runs <program> agent list, stdin closed, and gives what it printed on stdout. The
	// program is killed once bound passes. The error is for a program that could not start, that
	// failed, or that bound cut short.
	AgentsFrom(program string, bound time.Duration) ([]byte, error)
}
