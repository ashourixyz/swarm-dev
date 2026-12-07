package main

import (
	"slices"
	"testing"
)

// If optimise starts taking an argument it does not know, or --file a number list it cannot use, so
// a typo files the wrong stories, this goes red. A bad call fails before any read, writing nothing.
func TestOptimiseArguments(t *testing.T) {
	picks, err := optPicks([]string{"--file", "3,1"})
	if err != nil || !slices.Equal(picks, []int{3, 1}) {
		t.Errorf("--file 3,1: %v %v, want [3 1]", picks, err)
	}
	if picks, err := optPicks(nil); err != nil || picks != nil {
		t.Errorf("no arguments: %v %v, want none", picks, err)
	}
	for _, args := range [][]string{{"--file"}, {"--file", "0"}, {"--file", "1,x"}, {"--file", ""}, {"--since", "2026-12-01"}, {"--file", "1", "2"}} {
		got := runFixture(t, handoff("", ""), "", append([]string{"optimise"}, args...)...)
		if got.code != exitUsage || got.stdout != "" || len(got.writes) != 0 {
			t.Errorf("optimise %q: code %d, stdout %q, writes %v; want %d and nothing", args, got.code, got.stdout, got.writes, exitUsage)
		}
	}
}

// If a branch with a slash stops being one URL path segment, the rules and protection reads ask
// GitHub for the wrong path and every required-check finding goes, so this goes red.
func TestOptSegment(t *testing.T) {
	if got := optSegment("release/v1.2_x~#"); got != "release%2Fv1.2_x~%23" {
		t.Errorf("optSegment: %q", got)
	}
}
