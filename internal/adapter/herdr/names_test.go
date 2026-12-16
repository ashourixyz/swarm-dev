package herdr

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// If RenameAgent changed herdr's arguments, retire would rename nothing, or the wrong pane.
func TestRenameAgentArgs(t *testing.T) {
	log := filepath.Join(t.TempDir(), "args")
	stub(t, "herdr", `echo "$*" > '`+log+`'`)
	if err := (Runner{}).RenameAgent("w:9", "s-done", runBound); err != nil {
		t.Fatalf("RenameAgent() = %v; want nil", err)
	}
	got, err := os.ReadFile(log)
	if err != nil || string(got) != "agent rename w:9 s-done\n" {
		t.Errorf("herdr got %q (%v); want agent rename w:9 s-done", got, err)
	}
}

// If RenameAgent took a refused rename for a done one, retire would log a rename herdr never made.
func TestRenameAgentRefused(t *testing.T) {
	stub(t, "herdr", `echo '{"error":{"code":"agent_name_taken"}}'; exit 1`)
	if err := (Runner{}).RenameAgent("w:9", "s-done", runBound); err == nil {
		t.Error("RenameAgent() on a herdr that exits 1 gave no error")
	}
}

// If RenameAgent ran herdr without its bound, a hung herdr would hang every start that frees a name.
func TestRenameAgentCutAtBound(t *testing.T) {
	stub(t, "herdr", "exec sleep "+sleepSecs)
	timed(t, "RenameAgent", func() {
		if err := (Runner{}).RenameAgent("w:9", "s-done", cutBound); !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("RenameAgent() past its bound = %v; want a cut at the bound", err)
		}
	})
}
