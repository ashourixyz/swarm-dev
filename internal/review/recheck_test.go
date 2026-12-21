package review

import (
	"encoding/json"
	"os"
	"testing"
)

// recheckFile holds the cases and what bin/lib/build.sh's awk gave for each: RecheckNamed's over a
// findings file, RecheckHunks' over a diff's text and the ## Handled by the review agent reader over a
// round file. The PR that added it gives the commands that recorded it.
const recheckFile = "testdata/recheck.json"

// The kinds of recheck case, by the function each runs.
const (
	recheckKindNamed   = "named"
	recheckKindHunks   = "hunks"
	recheckKindHandled = "handled"
)

// recheckCase is one case of recheckFile: its inputs, and Want, what the bash printed ("" on a pass).
type recheckCase struct {
	Name, Kind               string
	Findings, File, Worktree string // named
	Diff                     string // hunks
	Round, Old               string // handled
	Points                   []string
	Want                     string
}

// recheckStoryCases are the cases the story names, so a re-recording that drops one fails.
var recheckStoryCases = []string{
	"a finding citing its point", "the worktree prefix dropped", "a point no finding cites",
	"a cite of no point", "a hyphen range", "a comma list", "a slash list", "an en-dash range",
	"an em-dash range", "a bare :line", "a finding that cites a time", "a finding that names no point",
	"a path with a space",
	"adds more lines than it removes", "an old line no point names", "an added file", "a deleted file",
	"a renamed file", "a mode-changed file", "a binary file", "an empty diff",
	"a named point left unchanged", "a no-newline-at-end marker", "a diff path with a space",
	"handled lines carried", "no handled section",
}

// If RecheckNamed, RecheckHunks or RecheckHandled reads a case otherwise than the awk did (a cite
// form, a range, the worktree prefix, a header rule, a hunk count, a none line): this goes red, naming
// the case.
func TestRecheckMatchesTheAwk(t *testing.T) {
	b, err := os.ReadFile(recheckFile)
	if err != nil {
		t.Fatal(err)
	}
	var r struct{ Cases []recheckCase }
	if err := json.Unmarshal(b, &r); err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	for _, c := range r.Cases {
		names[c.Name] = true
		t.Run(c.Name, func(t *testing.T) {
			if got := recheckRun(t, c); got != c.Want {
				t.Errorf("%s: got\n%q\nwant\n%q", c.Kind, got, c.Want)
			}
		})
	}
	for _, n := range recheckStoryCases {
		if !names[n] {
			t.Errorf("%s has no case %q", recheckFile, n)
		}
	}
}

// recheckRun runs the function c's kind names over c's inputs.
func recheckRun(t *testing.T, c recheckCase) string {
	switch c.Kind {
	case recheckKindNamed:
		return RecheckNamed([]byte(c.Findings), c.File, c.Worktree, c.Points)
	case recheckKindHunks:
		return RecheckHunks([]byte(c.Diff), c.Points)
	case recheckKindHandled:
		return RecheckHandled([]byte(c.Round), c.Old)
	}
	t.Fatalf("case %q has no kind recheck knows: %q", c.Name, c.Kind)
	return ""
}
