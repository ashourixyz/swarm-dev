package optimise

import (
	"strings"
	"testing"
	"time"
)

// If optimise stops listing the lead-notes counts as one finding whose fix is the review, or lists
// one when no note names swarm-dev, this goes red.
func TestNotesFinding(t *testing.T) {
	in := Input{Now: time.Now(), Notes: Notes{Unclear: 1, StillNeeded: 4}}
	var got []Finding
	for _, f := range Findings(in) {
		if f.Kind == KindNotes {
			got = append(got, f)
		}
	}
	if len(got) != 1 || !strings.Contains(got[0].What, "of the 5 memory notes and CLAUDE.md lines that name swarm-dev, 1 share a PR, issue or command with this version's docs (unclear) and 4 are still needed") ||
		!strings.HasPrefix(got[0].Fix, "swarm.sh _scar-review lists each one") {
		t.Errorf("findings: %+v", got)
	}
	for _, f := range Findings(Input{Now: time.Now()}) {
		if f.Kind == KindNotes {
			t.Errorf("no notes, yet a finding: %+v", f)
		}
	}
}
