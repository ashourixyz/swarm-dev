package tell

import (
	"os"
	"path/filepath"
	"testing"
)

// tell_gone's where text by the role: agents.tsv's last line for the name first, then the name's
// conduct- or review-, then a story on the board, else none of those; with a pane, read and close it
// first, state=gone; without, state=none.
func TestGoneWhere(t *testing.T) {
	f := tellSetup(t)
	d := f.deps()
	tellMust(t, os.WriteFile(d.AgentsLog, []byte("t\treview\tb9\nt\tbuild\treview-x\nt\tconduct\tq1\n"), 0o644))
	tellMust(t, os.WriteFile(filepath.Join(d.Board, "stories", "s1.md"), nil, 0o644))
	for _, c := range []struct{ name, where string }{
		{"q1", goneWhereConduct},
		{"conduct-e", goneWhereConduct},
		{"b9", goneWhereReview},
		{"review-y", goneWhereReview},
		{"review-x", goneWhereOther},
		{"s1", goneWhereBuilder},
		{"z", goneWhereOther},
	} {
		tellEq(t, Result{Die: "could not reach " + c.name + ": why; this refusal is final, so do not tell it again: " + c.where,
			Fields: []string{"state=none"}}, Gone(d, c.name, "why", ""), c.name)
	}
	tellEq(t, Result{Die: "could not reach s1: why; this refusal is final, so do not tell it again: its pane w:4 is still open: " +
		"read it (herdr agent read s1) and close it; after that, " + goneWhereBuilder, Fields: []string{"state=gone"}}, Gone(d, "s1", "why", "w:4"))
}

// No agent this project started holds the name: tell_gone with no pane, state=none.
func TestGoneNoAgent(t *testing.T) {
	f := tellSetup(t)
	got := f.tell("b2", KindNudge)
	tellEq(t, Result{Die: "could not reach b2: no agent this project started holds the name; this refusal is final, " +
		"so do not tell it again: " + goneWhereOther, Fields: []string{"state=none"}}, got)
}
