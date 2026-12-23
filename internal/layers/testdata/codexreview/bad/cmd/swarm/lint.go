package main

import (
	"example.com/m/internal/adapter/herdr"
	"example.com/m/internal/iface"
)

// lint is a command outside codexreview that runs the adapter with exec review.
func lint() {
	r := herdr.Runner{}
	// Its Args hold exec review; the CodexStart literal around them holds only exec.
	_, _ = r.StartCodex(iface.CodexStart{Args: []string{"exec", "review"}, Log: "exec"})
}

// start takes StartCodex as a value.
func start(r herdr.Runner) {
	_ = r.StartCodex
}
