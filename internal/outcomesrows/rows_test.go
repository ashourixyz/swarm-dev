package outcomesrows

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/report"
)

// rowsReader is the reader over the real files, its times read in UTC.
func rowsReader() Reader {
	return Reader{Logs: Logs{report.Logs{Store: store.Files{}}}, Rules: Rules{EscalateModel: escalateModel, Loc: time.UTC}}
}

// rowsWrite writes each name's text under dir.
func rowsWrite(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, text := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

// rowsPaths are the reader's paths under dir.
func rowsPaths(dir string) Paths {
	return Paths{Agents: filepath.Join(dir, "agents.tsv"), Events: filepath.Join(dir, "events.tsv"),
		Projects: filepath.Join(dir, "projects"), Archive: filepath.Join(dir, "archive")}
}

// TestRowsSinceAndRoles: only builder lines of the given roles and seven fields make rows, and only
// those from since on, but every build is paired. So the retry of x after since is attempt 2 and
// carries the first build's tell:findings time, its row has no cost or tokens and - for pulls with
// no session log, and each column sits where the join reads it. If the role or width filter goes,
// since drops builds before the pairing, or a column moves, this goes red.
func TestRowsSinceAndRoles(t *testing.T) {
	dir := t.TempDir()
	rowsWrite(t, dir, map[string]string{
		"agents.tsv": "2026-11-01\tcode\tx\tclaude\topus\thigh\t-\n" +
			"2026-11-02\tconduct\tconduct-e1\tclaude\topus\thigh\t-\n" +
			"2026-11-03\tcode\tx\tclaude\topus\thigh\t-\n" +
			"2026-11-04\tcode\tshort\tclaude\topus\n",
		"events.tsv": "2026-11-01T10:00:00Z\ttell:findings\tx\tw:1\tok\n",
	})
	rows, err := rowsReader().Rows(rowsPaths(dir), "2026-11-02", []string{"code", "escalate"})
	if err != nil {
		t.Fatal(err)
	}
	// Written out here, column by column, not built from the code's own lists.
	want := strings.Join([]string{"2026-11-03", "x", "code", "opus", "high", "", "", // day to tokens
		"0", "0", "0", "0", "2", "-", "", // the steer counts, attempts, pulls, started
		"", "", "", "", "", // the four token counts, close_cause
		"", "", "", "", "", "", // the escalation steps
		"", "", "", "tell:findings=2026-11-01T10:00:00Z"}, "\t")
	if len(rows) != 1 || rows[0] != want {
		t.Errorf("Rows = %q, want one row %q", rows, want)
	}
}

// TestRowsSubagentColumns: a build whose log holds a subagent's turn has its own cost and tokens in the
// columns of the build, and the subagent's cost, models and tokens in theirs, in that order. If two of
// them trade places, or a subagent's turn counts as the builder's own, this goes red.
func TestRowsSubagentColumns(t *testing.T) {
	dir := t.TempDir()
	rowsWrite(t, dir, map[string]string{
		"agents.tsv": "2026-11-01\tcode\tx\tclaude\topus\thigh\ts1\n",
		"projects/p/s1.jsonl": `{"message":{"id":"own","model":"claude-opus-5-5","usage":{"input_tokens":1000000}}}` + "\n" +
			`{"isSidechain":true,"message":{"id":"sub","model":"claude-haiku-4-5","usage":{"input_tokens":2000000}}}` + "\n",
	})
	rows, err := rowsReader().Rows(rowsPaths(dir), "0000-00-00", []string{"code"})
	if err != nil {
		t.Fatal(err)
	}
	want := strings.Join([]string{"2026-11-01", "x", "code", "opus", "high", "4.00", "1000000", // day to tokens
		"0", "0", "0", "0", "1", "", "", // the steer counts, attempts, pulls, started
		"1000000", "0", "0", "0", "", // the four token counts, close_cause
		"", "", "", "", "", "", // the escalation steps
		"2.00", "haiku:2.00", "2000000", ""}, "\t") // the subagent's cost, models and tokens, the tells
	if len(rows) != 1 || rows[0] != want {
		t.Errorf("Rows = %q, want one row %q", rows, want)
	}
}

// TestRowsFiles: a missing events.tsv is no events, while a missing agents.tsv and a session log
// whose cwd is no string are errors and give no row, where the Python stopped. If the reader stops
// on a missing events.tsv, prints the rows it read before a bad log, or never looks for close's copy of
// a log that is gone, this goes red.
func TestRowsFiles(t *testing.T) {
	dir := t.TempDir()
	if _, err := rowsReader().Rows(rowsPaths(dir), "0000-00-00", []string{"code"}); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("Rows with no agents.tsv: error %v, want one that wraps os.ErrNotExist", err)
	}
	rowsWrite(t, dir, map[string]string{"agents.tsv": "2026-11-01\tcode\tx\tclaude\topus\thigh\t-\n"})
	rows, err := rowsReader().Rows(rowsPaths(dir), "0000-00-00", []string{"code"})
	if err != nil || len(rows) != 1 {
		t.Errorf("Rows with no events.tsv = %q, %v; want one row and no error", rows, err)
	}
	rowsWrite(t, dir, map[string]string{
		"agents.tsv":          "2026-11-01\tcode\tx\tclaude\topus\thigh\t-\n2026-11-02\tcode\ty\tclaude\topus\thigh\ts1\n",
		"projects/p/s1.jsonl": `{"cwd": 5}` + "\n",
	})
	rows, err = rowsReader().Rows(rowsPaths(dir), "0000-00-00", []string{"code"})
	if !errors.Is(err, ErrCwdNotText) || rows != nil {
		t.Errorf("Rows over a log whose cwd is a number = %q, %v; want no row and ErrCwdNotText", rows, err)
	}
	// The copy is not gzip, so it gives no usage: its row costs 0.00 where no log at all gives no cost.
	rowsWrite(t, dir, map[string]string{
		"agents.tsv":                       "2026-11-01\tcode\tx\tclaude\topus\thigh\ts2\n",
		"archive/2026-11-01-x-s2.jsonl.gz": "not gzip\n",
	})
	rows, err = rowsReader().Rows(rowsPaths(dir), "0000-00-00", []string{"code"})
	if err != nil || len(rows) != 1 || !strings.HasPrefix(rows[0], "2026-11-01\tx\tcode\topus\thigh\t0.00\t0\t") {
		t.Errorf("Rows with only close's copy of the log = %q, %v; want one row that costs 0.00", rows, err)
	}
}
