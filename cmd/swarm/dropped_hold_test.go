package main

import (
	"strconv"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// The _dropped-hold entry in-process, over droppedCmdTestSetup's world: PR 7's head own, a merge of main
// that drops docs/stories/s.md's `fix: true` with the deletion of that file. internal/merge's
// droppedhold_test.go holds the decision; these hold the reads the entry fills it with and the three
// lines it prints for bash.

// droppedHoldTestURL is PR 7's URL.
const droppedHoldTestURL = "https://github.com/o/r/pull/7"

// droppedHoldTestList is the hold's read of PR 7's commits, as gh is called.
const droppedHoldTestList = "api --paginate --jq " + droppedHoldList + " repos/o/r/pulls/7/commits?per_page=100"

// droppedHoldTestHead is gh pr view's read of PR 7's head.
const droppedHoldTestHead = "pr view 7 --repo o/r --json headRefOid"

// droppedHoldTestCommits gives gh's answer to the hold's list: each commit of main..own and its count
// of parents, as the list's jq prints them.
func droppedHoldTestCommits(t *testing.T, w droppedCmdTestWorld) {
	t.Helper()
	var lines []string
	for _, l := range strings.Split(refsGit(t, w.clone, "rev-list", "--reverse", "--parents", "origin/main.."+w.own), "\n") {
		f := strings.Fields(l)
		lines = append(lines, f[0]+" "+strconv.Itoa(len(f)-1))
	}
	w.host.answers[droppedHoldTestList] = iface.GhResult{Stdout: []byte(strings.Join(lines, "\n") + "\n")}
}
