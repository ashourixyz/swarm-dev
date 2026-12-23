// A second adapter file that starts codex.
package herdr

import (
	"context"
	"os/exec"
)

const codexBin = "/usr/local/bin/codex"

// Second starts codex exec review by a string.
func Second() error {
	return exec.Command("codex", "exec", "review").Run()
}

// Third starts codex by a constant.
func Third(ctx context.Context, args []string) error {
	return exec.CommandContext(ctx, codexBin, args...).Run()
}
