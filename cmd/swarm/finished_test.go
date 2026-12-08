package main

import (
	"strconv"
	"testing"
)

// If the entry ran with a wrong number of arguments, it would read past them or guess; it must stop
// in one line with exitUsage and print no row. Dropping the check, or printing rows in its place,
// goes red.
func TestFinishedArgumentCount(t *testing.T) {
	for _, args := range [][]string{{}, {"/b", "b/", "HEAD"}, {"/b", "b/", "HEAD", "/e", "extra"}} {
		got := runFixture(t, handoff("", ""), "", append([]string{"_finished"}, args...)...)
		// Written out here, not taken from finished.go, so a change there goes red.
		want := "swarm: _finished takes <board> <prefix> <ref> <events>, and was given " + strconv.Itoa(len(args)) + " argument(s)\n"
		if got.code != exitUsage || got.stdout != "" || got.stderr != want {
			t.Errorf("_finished %q: code %d, stdout %q, stderr %q; want %d, nothing, %q",
				args, got.code, got.stdout, got.stderr, exitUsage, want)
		}
	}
}
