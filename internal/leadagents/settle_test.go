package leadagents

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/prqueue"
)

// The start of the run's last good heads pass in these cases, and the URL of PR n.
const settleAt int64 = 1_000_000

func settleURL(n string) string { return "https://github.com/o/r/pull/" + n }

// settleCases are stuckUnsettled's cases: the PRHeads records, story_pr_rows' lines, LEAD_PRS_AT and
// the URLs it must give.
var settleCases = []struct {
	name        string
	heads, rows []string
	at          int64
	want        []string
}{
	{name: "a head first read CONFLICTING on the latest pass is unsettled",
		heads: []string{"s1 h1 999000 1000000", "s2 h2 999000 1000060"},
		rows:  []string{"s1 " + settleURL("1") + " h1 CONFLICTING green 1 0", "s2 " + settleURL("2") + " h2 CONFLICTING not 1 0"},
		at:    settleAt, want: []string{settleURL("1"), settleURL("2")}},
	{name: "a conflict first seen before the pass's start is settled",
		heads: []string{"s1 h1 999000 999999"}, rows: []string{"s1 " + settleURL("1") + " h1 CONFLICTING green 1 0"}, at: settleAt},
	{name: "a conflict an earlier run first saw, before this run's first pass, is settled",
		heads: []string{"s1 h1 100 200"}, rows: []string{"s1 " + settleURL("1") + " h1 CONFLICTING green 1 0"}, at: settleAt},
	{name: "MERGEABLE and UNKNOWN heads are not in the set",
		heads: []string{"s1 h1 999000 -", "s2 h2 999000 1000000"},
		rows:  []string{"s1 " + settleURL("1") + " h1 MERGEABLE green 1 0", "s2 " + settleURL("2") + " h2 UNKNOWN green 1 0"},
		at:    settleAt},
	{name: "a PR no longer open, or of a repo not read, is not in the set",
		heads: []string{"s1 h1 999000 1000000", "s2 h2 999000 1000000"}, rows: []string{"s2 -"}, at: settleAt},
	{name: "a record of another head is not this head's conflict",
		heads: []string{"s1 h0 999000 1000000"}, rows: []string{"s1 " + settleURL("1") + " h1 CONFLICTING green 1 0"}, at: settleAt},
	{name: "with LEAD_PRS_AT 0 nothing is unsettled",
		heads: []string{"s1 h1 999000 1000000"}, rows: []string{"s1 " + settleURL("1") + " h1 CONFLICTING green 1 0"}, at: 0},
}

// If stuckUnsettled's comparison were reversed, or it read a MERGEABLE or UNKNOWN row, a record of
// another head or an LEAD_PRS_AT of 0 as a conflict, a case would give other URLs.
func TestStuckUnsettled(t *testing.T) {
	for _, c := range settleCases {
		if got := stuckUnsettled(c.heads, c.rows, c.at); !slices.Equal(got, c.want) {
			t.Errorf("%s: stuckUnsettled() = %q; want %q", c.name, got, c.want)
		}
	}
}

// If a run whose open-PR reads have all failed (LEAD_PRS_AT 0) hid a conflict, PRLines would print no
// conflict: line for a CONFLICTING head.
func TestStuckUnsettledAtZeroKeepsConflictLine(t *testing.T) {
	dir := t.TempDir()
	prs, text := filepath.Join(dir, "prs"), "= . o/r\n+ o/r s1 "+settleURL("1")+" h1 CONFLICTING green 1\n"
	if err := os.WriteFile(prs, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	stories := []prqueue.PRStory{{Slug: "s1", Status: "ready", Kind: "code"}}
	set := stuckUnsettled([]string{"s1 h1 1 1"}, prqueue.StoryPRRows(stories, text, "code"), 0)
	if len(set) != 0 {
		t.Fatalf("stuckUnsettled() at LEAD_PRS_AT 0 = %q; want none", set)
	}
	got := prqueue.PRLines(prqueue.PRLinesInput{Store: store.Files{}, Project: dir, PRs: prs, Seen: filepath.Join(dir, "seen"),
		Stories: stories, Kinds: "code", Unsettled: set, ReviewPass: func(string, string) bool { return false }})
	want := []string{"conflict: s1 " + settleURL("1") + ", exit: tell its builder to merge the base in"}
	if !slices.Equal(got, want) {
		t.Errorf("PRLines() = %q; want %q", got, want)
	}
}
