package closepanes

import (
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/agentnames"
)

// closedDir holds the agents.tsv, retired.tsv and board bash's pane_closed read when recorded.tsv was
// recorded.
const closedDir = "testdata/closed"

// closedEmpty stands for an empty column in recorded.tsv.
const closedEmpty = "~"

// closedInputs is how many of a recorded.tsv row's columns are pane_closed's input; the rest are the
// line it gave record_event.
const closedInputs = 5

// closedDeps is ClosedDeps over closedDir, as the recording ran: AGENT_NAME_MAX 32.
func closedDeps() ClosedDeps {
	return ClosedDeps{
		Fields: agentnames.FieldsDeps{Store: store.Files{}, Agents: closedDir + "/agents.tsv", Stories: closedDir + "/board/stories",
			Roles: "code code-opus code-sonnet code-risky escalate verify", Backlog: "conduct-backlog-proj-abc123", Max: 32},
		Conductors: agentnames.Conductors{Board: closedDir + "/board", Backlog: "conduct-backlog-proj-abc123"},
		Retired:    closedDir + "/retired.tsv",
	}
}

// TestPaneClosedRecorded holds PaneClosed to bash's pane_closed, row by row from
// testdata/closed/recorded.tsv: a builder's record, a retired pane's record read through RETIRED_LOG's
// exact pane and name (a long review name whole), one RETIRED_LOG lacks, no record, a recorded
// conductor, a slug given, a 32-character name whole and cut, and close_tab's conductor lines by tab
// label (tab_conductor through Conductors.Full), the backlog's among them.
func TestPaneClosedRecorded(t *testing.T) {
	data, err := os.ReadFile(closedDir + "/recorded.tsv")
	if err != nil {
		t.Fatal(err)
	}
	d := closedDeps()
	rows := 0
	for line := range strings.SplitSeq(strings.TrimSuffix(string(data), "\n"), "\n") {
		if strings.HasPrefix(line, "#") {
			continue
		}
		c := strings.Split(line, "\t")
		if len(c) < closedInputs+3 {
			t.Fatalf("recorded.tsv line %q has %d columns, want at least %d", line, len(c), closedInputs+3)
		}
		for i := range closedInputs {
			if c[i] == closedEmpty {
				c[i] = ""
			}
		}
		p := ClosedPane{Pane: c[0], Name: c[1], Recorded: c[2], Slug: c[3], Label: c[4]}
		if p.Label != "" {
			p.Recorded = agentnames.ConductorRecord
		}
		got := d.PaneClosed(p)
		have := append([]string{ClosedCommand, got.Target, ClosedOutcome}, got.Fields...)
		if want := c[closedInputs:]; !slices.Equal(have, want) {
			t.Errorf("PaneClosed(%+v) = %q, bash printed %q", p, have, want)
		}
		rows++
	}
	if rows == 0 {
		t.Fatal("recorded.tsv holds no rows")
	}
}

// TestPaneClosedRetiredShort holds RETIRED_LOG's read as awk's: a later line for the pane and name with
// no old name gives none, so the retired name is read as it is, not whole.
func TestPaneClosedRetiredShort(t *testing.T) {
	retired := t.TempDir() + "/retired.tsv"
	if err := os.WriteFile(retired, []byte("w1:p1\treview-x-done\treview-old\nw1:p1\treview-x-done\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	d := closedDeps()
	d.Retired = retired
	got := d.PaneClosed(ClosedPane{Pane: "w1:p1", Name: "review-x-done", Recorded: "review-x-done"})
	if want := []string{"pane=w1:p1", "slug=x", "role=review"}; !slices.Equal(got.Fields, want) {
		t.Errorf("PaneClosed's fields = %q, want %q", got.Fields, want)
	}
}
