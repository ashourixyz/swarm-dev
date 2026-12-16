package herdr

import (
	"context"
	"testing"
)

// If ClaudeAgents dropped agents or --json, or gave stderr in place of stdout, the stub's echo would
// differ: watch would read a listing claude never gave.
func TestClaudeAgentsGivesStdout(t *testing.T) {
	stub(t, "claude", `echo "args: $*"; echo noise >&2`)
	got, err := Runner{}.ClaudeAgents(context.Background())
	if want := "args: agents --json\n"; err != nil || string(got) != want {
		t.Errorf("ClaudeAgents() = %q, %v; want %q, nil", got, err, want)
	}
}

// If ClaudeAgents took a failed claude as a good read, watch would read its empty output as no agent
// waiting.
func TestClaudeAgentsFailsOnFailedClaude(t *testing.T) {
	stub(t, "claude", "exit 1")
	if _, err := (Runner{}).ClaudeAgents(context.Background()); err == nil {
		t.Error("ClaudeAgents() on a claude that exits 1 gave no error")
	}
}

// If ClaudeAgents ran claude without the caller's deadline, a hung claude would hang watch.
func TestClaudeAgentsCutAtDeadline(t *testing.T) {
	stub(t, "claude", "exec sleep "+sleepSecs)
	ctx, cancel := context.WithTimeout(context.Background(), cutBound)
	defer cancel()
	timed(t, "ClaudeAgents", func() {
		if _, err := (Runner{}).ClaudeAgents(ctx); err == nil {
			t.Error("ClaudeAgents() past its deadline gave no error")
		}
	})
}
