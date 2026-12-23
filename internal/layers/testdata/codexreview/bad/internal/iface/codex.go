// Package iface declares Codex, as internal/iface does.
package iface

// Codex starts codex.
type Codex interface {
	StartCodex(start CodexStart) (int, error)
}

// CodexStart is what one codex run takes.
type CodexStart struct {
	Args []string
}
