package main

import (
	"os/exec"

	"example.com/m/internal/adapter/herdr"
	"example.com/m/internal/codexreview"
	"example.com/m/internal/iface"
)

// other builds the adapter for something else, calls codexreview's Prompt, starts git with exec,
// and lists review alone: none of it is codex exec review.
func other() {
	_ = herdr.Runner{}
	_ = codexreview.Prompt()
	_ = exec.Command("git", "exec")
	_ = []string{"review", "codex"}
	_ = iface.CodexStart{}
}
