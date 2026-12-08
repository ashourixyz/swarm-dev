package outcomesrows

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/report"
)

// logsDir holds agents.tsv, the session logs it names under projects/ and archive/, and want.tsv, the
// columns outcomes_rows.py printed for each line. testdata/logs/README.md says how they were recorded.
const logsDir = "testdata/logs"

// The agents.tsv columns the readers take.
const (
	agentNameCol    = 2
	agentSessionCol = 6
)

// TestLogReaders reads each build's log as outcomes_rows.py did, and compares the slug, pulls,
// started, token and cost columns to what it printed, byte for byte. If SlugOf ignores the -wt rule,
// Pulls keeps the first mention's order, Usage counts a sidechain turn as the builder's or misses the
// subagents folder, or any other rule of the readers drifts from the Python, a row goes red.
func TestLogReaders(t *testing.T) {
	l := Logs{report.Logs{Store: store.Files{}}}
	projects, archive := filepath.Join(logsDir, "projects"), filepath.Join(logsDir, "archive")
	agents := Lines(read(t, filepath.Join(logsDir, "agents.tsv")))
	wants := Lines(read(t, filepath.Join(logsDir, "want.tsv")))
	if len(agents) == 0 || len(agents) != len(wants) {
		t.Fatalf("%d agents.tsv lines but %d recorded rows", len(agents), len(wants))
	}
	for i, line := range agents {
		f := strings.Split(line, "\t")
		path := l.SessionLog(projects, f[agentSessionCol], archive)
		slug, err := l.SlugOf(path, f[agentNameCol])
		if err != nil {
			t.Fatalf("row %d (%s): %v", i+1, f[agentNameCol], err)
		}
		cost, tokens, tok := "", "", []string{"", "", "", ""}
		subCost, subModels, subTokens := "", "", ""
		if path != "" {
			u := l.Usage(path)
			cost, tokens, tok = u.Cost(), u.Tokens(), u.OwnTokens()
			subCost, subModels, subTokens = u.SubCost(), u.SubModels(), u.SubTokens.String()
		}
		cols := append([]string{slug, cost, tokens, l.Pulls(path), l.StartedOf(path)}, tok...)
		got := strings.Join(append(cols, subCost, subModels, subTokens), "\t")
		if got != wants[i] {
			t.Errorf("row %d (%s) differs from outcomes_rows.py's\n got: %q\nwant: %q", i+1, f[agentNameCol], got, wants[i])
		}
	}
}

// TestSlugOfCwdNotText: outcomes_rows.py stops on a cwd that is set and no string, so SlugOf gives an
// error there and never the agents.tsv name. A cwd Python takes as false is skipped. If someone
// returns the name for a number cwd, or stops at a false one, this goes red.
func TestSlugOfCwdNotText(t *testing.T) {
	dir := t.TempDir()
	l := Logs{report.Logs{Store: store.Files{}}}
	for _, c := range []struct {
		log, want string
		err       error
	}{
		{`{"cwd": 5}` + "\n" + `{"cwd": "/w/r-wt/later"}` + "\n", "", ErrCwdNotText},
		{`{"cwd": ["/w/r-wt/x"]}` + "\n", "", ErrCwdNotText},
		{`{"cwd": 0}` + "\n" + `{"cwd": []}` + "\n" + `{"cwd": false}` + "\n" + `{"cwd": "/w/r-wt/x"}` + "\n", "x", nil},
	} {
		path := filepath.Join(dir, "s.jsonl")
		if err := os.WriteFile(path, []byte(c.log), 0o600); err != nil {
			t.Fatal(err)
		}
		got, err := l.SlugOf(path, "name")
		if got != c.want || !errors.Is(err, c.err) {
			t.Errorf("SlugOf over %q = %q, %v; want %q, %v", c.log, got, err, c.want, c.err)
		}
	}
}
