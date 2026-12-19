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

// On the story route, the story's own file deleted with the head, the hold passes and drops the record;
// off it, the line the merge drops holds the PR, the record its what. Neither leaves a ref.
func TestDroppedHoldEntryOutcomes(t *testing.T) {
	w := droppedCmdTestSetup(t)
	refsGit(t, w.clone, "fetch", "-q", "origin", "refs/pull/7/head")
	droppedHoldTestCommits(t, w)
	code, out, errs := droppedCmdTestRun(t, w, true, droppedHoldEntry, "o/r", "7", w.own, "main", droppedHoldTestURL, "60", "s")
	if code != 0 || out != "pass\n=\n\n" || errs != "" {
		t.Errorf("the story route: exit %d, stdout %q, stderr %q; want exit 0 and a pass that drops the record", code, out, errs)
	}
	what := "dropped base lines: 1, first docs/stories/s.md: fix: true"
	code, out, errs = droppedCmdTestRun(t, w, true, droppedHoldEntry, "o/r", "7", w.own, "main", droppedHoldTestURL, "60")
	if want := "held\n=" + what + "\n" + what + "\n"; code != 0 || out != want || errs != "" {
		t.Errorf("off the story route: exit %d, stdout %q, stderr %q; want exit 0, stdout %q", code, out, errs, want)
	}
	droppedCmdTestRefs(t, w, "the hold")
}

// A list without the head passes, recording nothing, when gh pr view reads another head, and holds the
// PR unchecked when it reads none; a list gh cannot give holds it unchecked naming gh's last line.
func TestDroppedHoldEntryReads(t *testing.T) {
	w := droppedCmdTestSetup(t)
	other := strings.Repeat("a", 40)
	w.host.answers[droppedHoldTestList] = iface.GhResult{Stdout: []byte(other + " 1\n")}
	w.host.answers[droppedHoldTestHead] = iface.GhResult{Stdout: []byte(`{"headRefOid":"` + strings.Repeat("b", 40) + `"}` + "\n")}
	code, out, _ := droppedCmdTestRun(t, w, true, droppedHoldEntry, "o/r", "7", w.own, "main", droppedHoldTestURL, "60", "s")
	if code != 0 || out != "pass\n-\n\n" {
		t.Errorf("another head now: exit %d, stdout %q; want a pass that records nothing", code, out)
	}
	delete(w.host.answers, droppedHoldTestHead)
	why := "gh's list of " + droppedHoldTestURL + "'s commits does not hold its head " + w.own[:7]
	code, out, _ = droppedCmdTestRun(t, w, true, droppedHoldEntry, "o/r", "7", w.own, "main", droppedHoldTestURL, "60", "s")
	if want := "unchecked\n=dropped base lines unchecked: " + why + "\n" + why + "\n"; code != 0 || out != want {
		t.Errorf("no head read: exit %d, stdout %q; want %q", code, out, want)
	}
	w.host.answers[droppedHoldTestList] = iface.GhResult{Stderr: []byte("hint: a hint\ngh: HTTP 502\n"), Exit: 1}
	why = "gh cannot list " + droppedHoldTestURL + "'s commits: gh: HTTP 502"
	code, out, _ = droppedCmdTestRun(t, w, true, droppedHoldEntry, "o/r", "7", w.own, "main", droppedHoldTestURL, "60", "s")
	if want := "unchecked\n=dropped base lines unchecked: " + why + "\n" + why + "\n"; code != 0 || out != want {
		t.Errorf("a list gh cannot give: exit %d, stdout %q; want %q", code, out, want)
	}
}

// A wrong argument exits 1 with the usage line on stderr and nothing on stdout, calling no gh.
func TestDroppedHoldEntryUsage(t *testing.T) {
	w := droppedCmdTestSetup(t)
	for name, args := range map[string][]string{
		"five arguments":             {"o/r", "7", w.own, "main", droppedHoldTestURL},
		"a number that is no digits": {"o/r", "7x", w.own, "main", droppedHoldTestURL, "60"},
		"a head that is short":       {"o/r", "7", w.own[:7], "main", droppedHoldTestURL, "60"},
		"a wait that is no number":   {"o/r", "7", w.own, "main", droppedHoldTestURL, "1.5"},
		"a repo with no owner":       {"r", "7", w.own, "main", droppedHoldTestURL, "60"},
		"a base with a colon":        {"o/r", "7", w.own, "main:x", droppedHoldTestURL, "60"},
	} {
		code, out, errs := droppedCmdTestRun(t, w, true, droppedHoldEntry, args...)
		if code != 1 || out != "" || !strings.HasPrefix(errs, "swarm: "+droppedHoldUsage) {
			t.Errorf("%s: exit %d, stdout %q, stderr %q; want exit 1 and the usage line", name, code, out, errs)
		}
	}
	if len(w.host.calls) != 0 {
		t.Errorf("a wrong argument called gh: %q", w.host.calls)
	}
}
