package herdr

import (
	"os"
	"path/filepath"
	"testing"
)

// If Agents dropped list or agent from herdr's arguments, or gave stderr in place of stdout, the
// stub's echo would differ: session_for_pane and every other reader would parse the wrong text.
func TestAgentsGivesHerdrOutput(t *testing.T) {
	stub(t, "herdr", `echo "args: $*"; echo '{"result":{"agents":[]}}'; echo noise >&2`)
	got, err := Runner{}.Agents(runBound)
	if want := "args: agent list\n{\"result\":{\"agents\":[]}}\n"; err != nil || string(got) != want {
		t.Errorf("Agents() = %q, %v; want %q, nil", got, err, want)
	}
}

// If Agents took a failed herdr as a good read, a caller would read a list herdr never finished.
func TestAgentsFailsOnFailedHerdr(t *testing.T) {
	stub(t, "herdr", `echo '{"result":{"agents":[]}}'; exit 1`)
	if _, err := (Runner{}).Agents(runBound); err == nil {
		t.Error("Agents() on a herdr that exits 1 gave no error")
	}
}

// If Agents ran herdr without its bound, a hung herdr would hang session_for_pane and upgrade's
// resume, and _require-claude's read of the caller's session (internal/startcheck), and with it every
// agent start.
func TestAgentsFailsPastBound(t *testing.T) {
	stub(t, "herdr", "exec sleep "+sleepSecs)
	timed(t, "Agents", func() {
		if _, err := (Runner{}).Agents(cutBound); err == nil {
			t.Error("Agents() on a herdr past its bound gave no error")
		}
	})
}

// agentsFromStub writes a herdr stub that runs script into a folder that is not on PATH, puts a herdr
// that prints "from PATH" first on PATH, and gives the stub's path.
func agentsFromStub(t *testing.T, script string) string {
	t.Helper()
	stub(t, "herdr", `echo "from PATH"`)
	path := filepath.Join(t.TempDir(), "herdr")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+script+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

// If AgentsFrom ran herdr from PATH, or dropped agent list, or gave stderr in place of stdout, the
// stop hook would read the wrong herdr's agents or the wrong text.
func TestAgentsFromRunsNamedProgram(t *testing.T) {
	path := agentsFromStub(t, `echo "args: $*"; echo '{"result":{"agents":[]}}'; echo noise >&2`)
	got, err := Runner{}.AgentsFrom(path, runBound)
	if want := "args: agent list\n{\"result\":{\"agents\":[]}}\n"; err != nil || string(got) != want {
		t.Errorf("AgentsFrom(%q) = %q, %v; want %q, nil", path, got, err, want)
	}
}

// If AgentsFrom ran its program without the bound, a hung herdr would hang the lead's stop hook.
func TestAgentsFromFailsPastBound(t *testing.T) {
	path := agentsFromStub(t, "exec sleep "+sleepSecs)
	timed(t, "AgentsFrom", func() {
		if _, err := (Runner{}).AgentsFrom(path, cutBound); err == nil {
			t.Error("AgentsFrom() on a herdr past its bound gave no error")
		}
	})
}
