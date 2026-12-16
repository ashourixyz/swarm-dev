package sections

import (
	"testing"

	"github.com/redscaresu/swarm-dev/internal/intervene"
)

// flowIncidentsTestLine is an incident line as `swarm.sh intervene <kind> <cause>` writes it, mid-window.
func flowIncidentsTestLine(kind, cause string) []string {
	return []string{"2026-12-10T12:00:00Z", "incident", "-", "-", kind + ": a line ~~ cause=" + cause}
}

// TestFlowIncidentsCountsWhatInterveneAccepts gives the section one incident for each intervene.Kinds
// kind with each intervene.Causes cause, and one false-stall incident of a kind intervene does not
// accept. Each listed (kind, cause) counts once, and the false stalls are exactly the listed kinds'
// false-stall lines: so flow counts what intervene accepts, from intervene's one copy of the lists.
func TestFlowIncidentsCountsWhatInterveneAccepts(t *testing.T) {
	var lines [][]string
	for _, k := range intervene.Kinds {
		for _, c := range intervene.Causes {
			lines = append(lines, flowIncidentsTestLine(k, c))
		}
	}
	lines = append(lines, flowIncidentsTestLine("lead-typo", intervene.FalseStall))
	got, err := flowIncidentsCount(lines, map[string]string{}, "2026-12-01", "2026-12-31")
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range intervene.Kinds {
		// Noon UTC is 2026-12-10 in every zone from -12 to +11.
		if n := got.counts[[2]string{"2026-12-10", k}]; n != len(intervene.Causes) {
			t.Errorf("kind %s counts %d incidents, want %d: one per intervene.Causes cause", k, n, len(intervene.Causes))
		}
		for _, c := range intervene.Causes {
			if n := got.causes[[2]string{k, c}]; n != 1 {
				t.Errorf("kind %s cause %s counts %d incidents, want 1", k, c, n)
			}
		}
	}
	if got.falseStall != len(intervene.Kinds) {
		t.Errorf("false stalls by cause = %d, want %d: one per intervene.Kinds kind, none for lead-typo", got.falseStall, len(intervene.Kinds))
	}
}
