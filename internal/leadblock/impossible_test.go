package leadblock

import (
	"os"
	"path/filepath"
	"testing"
)

// impossibleText is bash impossible_story's block text for s1 before its one reset, and
// impossibleAfterReset after a reset at 2026-10-19T10:00:00Z, each as a recorded run wrote it.
const (
	impossibleText = "**Impossible.** The builder replied `IMPOSSIBLE:`, and this build was not counted as an attempt. No agent builds this story until the lead decides, then tells the user what it chose and why:\n\n" +
		"- Re-scope its **Done when** (the judge called it impossible from the builder's session), then run `swarm.sh reset s1 <reason>`, which puts its kind back so it is built again. When the board is in the story's repo, a builder reads the story from the branch it starts from: merge the re-scope as a board PR first, then reset and pull the board in one go.\n" +
		"- Or drop it: run `swarm.sh drop s1 <reason>`, which takes this story off the board, and commit the change in a board PR.\n\n"
	impossibleAfterReset = "**Impossible.** The builder replied `IMPOSSIBLE:`, and this build was not counted as an attempt. No agent builds this story until the lead decides, then tells the user what it chose and why:\n\n" +
		"- It was reset once already (2026-10-19T10:00:00Z), and `swarm.sh reset` refuses a second, so drop it: run `swarm.sh drop s1 <reason>`, and put a re-scoped **Done when** in a new story if it is still wanted.\n\n"
	impossibleState  = "kind: lead\nkind@base: code\nescalated_from: code\nescalated_from@base:\n"
	impossibleEvents = ".swarm/events.tsv"
	impossiblePRs    = `[{"url":"https://github.com/o/proj/pull/5","state":"OPEN"},{"url":"https://github.com/o/proj/pull/6","state":"CLOSED"}]`
)

// Each case is one recorded run of bash's impossible_story on story s1 (kind: code), with the events
// log given: the line it printed, the block and the state file it left. If the choices, the reset-once
// text, which reset rows count, or the none line unless listed went wrong, a case goes red on its field.
func TestImpossible(t *testing.T) {
	for _, tc := range []struct {
		name, events string
		in           ImpossibleInput
		block        string
	}{
		{name: "listed, with PRs, no reset", events: "2026-10-18T09:00:00Z\tstory\ts1\tw:1\tok\n",
			in:    ImpossibleInput{Slug: "s1", PRs: impossiblePRs, Listed: true},
			block: impossibleText + "The attempts' PRs:\n\n- https://github.com/o/proj/pull/5\n- https://github.com/o/proj/pull/6\n"},
		{name: "not listed: the none line says so", events: "2026-10-18T09:00:00Z\tstory\ts1\tw:1\tok\n",
			in:    ImpossibleInput{Slug: "s1"},
			block: impossibleText + "swarm.sh did not list the PRs on story/s1, so look at them before you reset it: `gh pr list --head story/s1 --state all` in its repo.\n"},
		{name: "reset once: only the drop", events: "2026-10-18T09:00:00Z\tstory\ts1\tw:1\tok\n2026-10-19T10:00:00Z\treset\ts1\tw:1\tok (re-scoped)\n",
			in:    ImpossibleInput{Slug: "s1", PRs: "[]", Listed: true},
			block: impossibleAfterReset + "No PR was found on story/s1.\n"},
		{name: "a refused reset is no reset", events: "2026-10-19T10:00:00Z\treset\ts1\tw:1\trefused (x)\n",
			in:    ImpossibleInput{Slug: "s1", PRs: impossiblePRs},
			block: impossibleText + "The attempts' PRs:\n\n- https://github.com/o/proj/pull/5\n- https://github.com/o/proj/pull/6\n"},
		{name: "another story's reset is no reset", events: "2026-10-19T10:00:00Z\treset\ts2\tw:1\tok (re-scoped)\n",
			in:    ImpossibleInput{Slug: "s1", PRs: "[]", Listed: true},
			block: impossibleText + "No PR was found on story/s1.\n"},
		{name: "no events log is no reset",
			in:    ImpossibleInput{Slug: "s1", PRs: "[]", Listed: true},
			block: impossibleText + "No PR was found on story/s1.\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, dir := blockProject(t, "kind: code", nil)
			log := filepath.Join(dir, impossibleEvents)
			if tc.events != "" {
				if err := os.MkdirAll(filepath.Dir(log), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(log, []byte(tc.events), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			line, err := Impossible(w, log, tc.in)
			if err != nil {
				t.Fatalf("Impossible: %v", err)
			}
			if want := "impossible: s1 is kind: lead now, for the lead to re-scope or drop"; line != want {
				t.Errorf("line = %q, want %q", line, want)
			}
			if got := blockRead(t, dir, blockFile); got != tc.block {
				t.Errorf("block = %q, want %q", got, tc.block)
			}
			if got := blockRead(t, dir, stateFile); got != impossibleState {
				t.Errorf("state file = %q, want %q", got, impossibleState)
			}
		})
	}
}

// A PR list that is not gh's is Block's die, as bash's run recorded it, and the story is left as it
// was. If Impossible wrote before Block or swallowed its error, this goes red.
func TestImpossibleFails(t *testing.T) {
	w, dir := blockProject(t, "kind: code", nil)
	line, err := Impossible(w, filepath.Join(dir, impossibleEvents), ImpossibleInput{Slug: "s1", PRs: "not json", Listed: true})
	want := "s1: could not read its PRs (invalid character 'o' in literal null (expecting 'u')), so the story is left as it was"
	if err == nil || err.Error() != want || line != "" {
		t.Fatalf("Impossible = %q, %v; want no line and %q", line, err, want)
	}
	if got := blockRead(t, dir, stateFile); got != "(none)" {
		t.Errorf("state file = %q, want none: the story left as it was", got)
	}
	if got := blockRead(t, dir, blockFile); got != "(none)" {
		t.Errorf("block = %q, want none", got)
	}
}
