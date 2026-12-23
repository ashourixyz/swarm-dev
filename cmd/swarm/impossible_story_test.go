package main

import (
	"strings"
	"testing"
)

// _impossible-story takes <slug> <listed> [prs], as the arm's ${1:?slug} and ${2:?listed} did: any other
// count, or an empty slug or <listed>, exits exitUsage with one line and writes nothing. If the entry
// took the wrong count, or let an empty one through to a write, a row goes red.
func TestImpossibleStoryUsage(t *testing.T) {
	for _, args := range [][]string{nil, {"s1"}, {"s1", "1", "[]", "x"}, {"", "1"}, {"s1", ""}} {
		got := runFixture(t, handoff("", ""), "", append([]string{impossibleStoryName}, args...)...)
		if got.code != exitUsage || !strings.Contains(got.stderr, impossibleStoryUsage) || got.stdout != "" || len(got.writes) != 0 {
			t.Errorf("_impossible-story %q: code %d, stdout %q, stderr %q, writes %v; want %d and the usage line only",
				args, got.code, got.stdout, got.stderr, got.writes, exitUsage)
		}
	}
}
