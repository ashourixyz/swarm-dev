package resend

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// boxTurnLine is a prompt typed into a session log at 09:59:50, ten seconds before boxTestSince.
const boxTurnLine = `{"type":"user","timestamp":"2026-12-23T09:59:50.500Z","message":{"content":"a prompt"}}` + "\n"

// boxTestSince is the tell's time the checks read the log from.
const boxTestSince = "2026-12-23T10:00:00Z"

// boxQuery is a query for rbn, whose session log holds log; with log "-" it has no log.
func boxQuery(t *testing.T, log string) BoxQuery {
	t.Helper()
	dir := t.TempDir()
	projects := filepath.Join(dir, "projects")
	agents := filepath.Join(dir, "agents.tsv")
	passMust(t, os.MkdirAll(filepath.Join(projects, "proj"), 0o755))
	passMust(t, os.WriteFile(agents, []byte("2026-10-26\tcode\trbn\tclaude\topus\thigh\t"+passTestSession+"\n"), 0o644))
	if log != "-" {
		passMust(t, os.WriteFile(filepath.Join(projects, "proj", passTestSession+".jsonl"), []byte(log), 0o644))
	}
	return BoxQuery{Log: agents, Name: "rbn", Projects: projects, Since: boxTestSince, Slack: "0"}
}

func TestBox(t *testing.T) {
	cases := []struct {
		name, text, log, since, slack string
		want                          Verdict
	}{
		{"clear box", passTestClear, "", boxTestSince, "0", BoxClear},
		{"paste, no turn", passTestPaste, "", boxTestSince, "0", BoxUnsent},
		{"paste, turn before the tell", passTestPaste, boxTurnLine, boxTestSince, "0", BoxUnsent},
		{"paste, turn inside the slack", passTestPaste, boxTurnLine, boxTestSince, "420", BoxTurned},
		{"paste, no session log", passTestPaste, "-", boxTestSince, "0", BoxUnknown},
		{"slack not a number", passTestPaste, "", boxTestSince, "7m", BoxTurned},
		{"any turn, none", passTestPaste, "", AnyTurn, "7m", BoxUnsent},
		{"any turn, one", passTestPaste, boxTurnLine, AnyTurn, "7m", BoxTurned},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			q := boxQuery(t, c.log)
			q.Since, q.Slack = c.since, c.slack
			got, err := Box(store.Files{}, q, c.text)
			passMust(t, err)
			passEq(t, c.want, got, "verdict")
		})
	}
}

// Text that is not UTF-8 is ErrPaneText, which _resend-box dies on.
func TestBoxNotUTF8(t *testing.T) {
	_, err := Box(store.Files{}, boxQuery(t, ""), passTestPaste+"\xff")
	if !errors.Is(err, ErrPaneText) {
		t.Errorf("Box on text that is not UTF-8: %v, want ErrPaneText", err)
	}
}
