// Package herdr is the adapter: the one file that starts codex.
package herdr

import (
	"os/exec"

	"example.com/m/internal/iface"
)

var _ iface.Codex = Runner{}

// Runner is the adapter.
type Runner struct{}

// StartCodex starts codex with start.Args.
func (Runner) StartCodex(start iface.CodexStart) (int, error) {
	cmd := exec.Command("codex", start.Args...)
	return 0, cmd.Start()
}
