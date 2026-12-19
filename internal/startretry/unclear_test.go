package startretry

import (
	"testing"

	"github.com/redscaresu/swarm-dev/internal/prompt"
)

// TestUnclear holds bash start_unclear's recorded answers (bin/lib/build.sh before the port): each
// phrase alone, deliver_prompt's die lines, and texts with none of the phrases. The phrase-alone rows
// each hold one phrase only, so dropping any one of them turns its row red.
func TestUnclear(t *testing.T) {
	cases := []struct {
		err  string
		want bool
	}{
		{"it may or may not have the brief", true},
		{"herdr sent it the brief", true},
		{"reply to the brief could not be read", true},
		{"a: it may or may not have the brief: herdr's reply to the brief could not be read once, then herdr gave no status for it; it was not sent again, see herdr agent read a", true},
		{"a: the brief was not taken up: herdr sent it the brief twice, and herdr reads it idle with no turn finished since; see herdr agent read a", true},
		{"u1: herdr's reply to the brief could not be read once, then could not send it again (agent_not_found); see herdr agent read u1", true},
		{"a: herdr sent it the brief once, and its reply to the other try could not be read, then could not send it again (pane_not_found)", true},
		{"u1: its pane could not be read", false},
		{"step-up: origin's default branch could not be read (see above)", false},
		{"a: herdr did not send it the brief (agent_not_found); see herdr agent read a", false},
		{"a: herdr sent it nothing, then could not send it again (pane_not_found)", false},
		{"may or may not have it", false},
		{"herdr sent it the findings", false},
		{"", false},
	}
	for _, c := range cases {
		if got := Unclear(c.err); got != c.want {
			t.Errorf("Unclear(%q) = %v; want %v", c.err, got, c.want)
		}
	}
}

// TestUnclearSentNote ties the phrases to internal/prompt's SentNote: every note of a try herdr sent
// or could not read is unclear, and the note of no try is not.
func TestUnclearSentNote(t *testing.T) {
	for _, n := range [][2]int{{1, 0}, {2, 0}, {0, 1}, {0, 2}, {1, 1}} {
		if note := prompt.SentNote(n[0], n[1]); !Unclear(note) {
			t.Errorf("Unclear(SentNote(%d, %d) = %q) = false; want true", n[0], n[1], note)
		}
	}
	if note := prompt.SentNote(0, 0); Unclear(note) {
		t.Errorf("Unclear(SentNote(0, 0) = %q) = true; want false", note)
	}
}
