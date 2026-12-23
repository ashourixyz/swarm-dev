// Package codexreview is the one package that runs the adapter with exec review.
package codexreview

import "example.com/m/internal/iface"

// Deps holds a Codex.
type Deps struct {
	Codex iface.Codex
}

// Runner takes a Codex through a method.
type Runner struct{}

// Run runs codex through c.
func (Runner) Run(c *iface.Codex) {}

// Review runs codex exec review through c.
func Review(c iface.Codex) error {
	_, err := c.StartCodex(iface.CodexStart{Args: []string{"exec", "review"}})
	return err
}

// Prompt takes no Codex, so anyone may call it.
func Prompt() string { return "codex exec review" }
