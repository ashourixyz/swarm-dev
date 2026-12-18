package merge

import (
	"reflect"
	"strings"
	"testing"
)

// Every want here was recorded from bash's dropped_hold (bin/lib/merge.sh) with its reads stubbed:
// gh_answer for the commit list, within and json for the head read, dropped_lines for the check, and
// protected_note and merge_fail printing what they were given. The PR that added this file gives the
// commands. Text is merge_fail's text between `held: s (` and `); `, or its whole refusal; Record is
// protected_note's argument.

const (
	droppedHoldTestHead  = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa" // the pinned head
	droppedHoldTestOther = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb" // another commit of the PR
	droppedHoldTestNow   = "cccccccccccccccccccccccccccccccccccccccc" // the head gh pr view reads now
	droppedHoldTestURL   = "https://github.com/o/r/pull/7"
)

// droppedHoldTestCase is one PR's reads and what the hold makes of them. wantArgs is nil when the hold
// runs no check.
type droppedHoldTestCase struct {
	name     string
	list     string
	listExit int
	now      string
	run      DroppedHoldRun
	board    bool // off the story route: no --story
	want     DroppedHoldOutcome
	wantHead bool
	wantArgs []string
}

// droppedHoldTestArgs are the check's args on the story route, as bash passed them to dropped_lines.
var droppedHoldTestArgs = []string{"--story", "s", "o/r", "7", droppedHoldTestHead, "main"}

// droppedHoldTestList is n lines of another commit with one parent, then the head with parents.
func droppedHoldTestList(n int, parents string) string {
	return strings.Repeat(droppedHoldTestOther+" 1\n", n) + droppedHoldTestHead + " " + parents
}

// droppedHoldTestUnchecked is the unchecked hold bash gives for why.
func droppedHoldTestUnchecked(why, record string) DroppedHoldOutcome {
	return DroppedHoldOutcome{Kind: DroppedHoldUnchecked, Text: why, Note: true, Record: "dropped base lines unchecked: " + record}
}

var (
	droppedHoldTestPass    = DroppedHoldOutcome{Kind: DroppedHoldPass, Note: true}
	droppedHoldTestNotHeld = "gh's list of " + droppedHoldTestURL + "'s commits does not hold its head aaaaaaa"
	droppedHoldTestForm    = "gh listed " + droppedHoldTestURL + "'s commits in a form merge cannot read"
	droppedHoldTestMovedL  = "swarm: dropped-lines: " + droppedHoldTestHead + " is not among " + droppedHoldTestURL +
		"'s commits as gh lists them: the PR's head moved"
	droppedHoldTestRefRefuse = DroppedHoldOutcome{Kind: DroppedHoldRefuse, Text: "the head of " + droppedHoldTestURL +
		" on GitHub (refs/pull/7/head) is ccccccc, not aaaaaaa, the head merge checked for dropped base lines: review the new head"}
	droppedHoldTestListRefuse = DroppedHoldOutcome{Kind: DroppedHoldRefuse, Text: "the head of " + droppedHoldTestURL +
		" moved off aaaaaaa: gh no longer lists it among the PR's commits: review the new head"}
)

// droppedHoldTestLists are the commit list's outcomes, and the head read's.
var droppedHoldTestLists = []droppedHoldTestCase{
	{name: "list cut by its wait", list: "partial", listExit: 142,
		want: droppedHoldTestUnchecked("gh did not list "+droppedHoldTestURL+"'s commits within 60s",
			"gh did not list "+droppedHoldTestURL+"'s commits within 60s")},
	{name: "list failed", list: "first\nHTTP 502: bad gateway", listExit: 1,
		want: droppedHoldTestUnchecked("gh cannot list "+droppedHoldTestURL+"'s commits: HTTP 502: bad gateway",
			"gh cannot list "+droppedHoldTestURL+"'s commits: HTTP 502: bad gateway")},
	{name: "list failed: trailing newlines", list: "last\n\n", listExit: 1,
		want: droppedHoldTestUnchecked("gh cannot list "+droppedHoldTestURL+"'s commits: last",
			"gh cannot list "+droppedHoldTestURL+"'s commits: last")},
	{name: "list failed: said nothing", list: "", listExit: 1,
		want: droppedHoldTestUnchecked("gh cannot list "+droppedHoldTestURL+"'s commits: ",
			"gh cannot list "+droppedHoldTestURL+"'s commits: ")},
	{name: "list empty", want: droppedHoldTestUnchecked(droppedHoldTestForm, droppedHoldTestForm)},
	{name: "list unreadable", list: droppedHoldTestHead + " x", want: droppedHoldTestUnchecked(droppedHoldTestForm, droppedHoldTestForm)},
	{name: "list with a blank line", list: droppedHoldTestHead + " 1\n\n" + droppedHoldTestOther + " 2",
		want: droppedHoldTestUnchecked(droppedHoldTestForm, droppedHoldTestForm)},
	{name: "list at the cap", list: droppedHoldTestList(249, "1"),
		want: droppedHoldTestUnchecked(
			"gh lists at most 250 of a PR's commits and lists that many for "+droppedHoldTestURL+", so not every merge in it can be read",
			"gh lists at most 250 of a PR's commits and lists that many for "+droppedHoldTestURL+", so not every merge in it can be read")},
	{name: "list one under the cap", list: droppedHoldTestList(248, "2"), want: droppedHoldTestPass, wantArgs: droppedHoldTestArgs},
	{name: "head moved: another SHA", list: droppedHoldTestOther + " 1", now: droppedHoldTestNow,
		want: DroppedHoldOutcome{Kind: DroppedHoldPass}, wantHead: true},
	{name: "head not listed: the same head", list: droppedHoldTestOther + " 1", now: droppedHoldTestHead + "\n",
		want: droppedHoldTestUnchecked(droppedHoldTestNotHeld+" yet", droppedHoldTestNotHeld+" yet"), wantHead: true},
	{name: "head not listed: no SHA", list: droppedHoldTestOther + " 1", now: "not-a-sha",
		want: droppedHoldTestUnchecked(droppedHoldTestNotHeld+" yet", droppedHoldTestNotHeld+" yet"), wantHead: true},
	{name: "head not listed: the read failed", list: droppedHoldTestOther + " 1",
		want: droppedHoldTestUnchecked(droppedHoldTestNotHeld, droppedHoldTestNotHeld), wantHead: true},
	{name: "no merge: a pass with no fetch", list: droppedHoldTestHead + " 1\n" + droppedHoldTestOther + " 01", want: droppedHoldTestPass},
	{name: "no merge: no parents", list: droppedHoldTestHead + " 1\n" + droppedHoldTestOther + " 0", want: droppedHoldTestPass},
	{name: "an octopus merge is scanned", list: droppedHoldTestHead + " 1\n" + droppedHoldTestOther + " 3",
		want: droppedHoldTestPass, wantArgs: droppedHoldTestArgs},
}

// droppedHoldTestChecks are the check's outcomes, each on a list with one merge.
var droppedHoldTestChecks = []droppedHoldTestCase{
	{name: "check passes", want: droppedHoldTestPass},
	{name: "check passes: board route", board: true, want: droppedHoldTestPass},
	{name: "a hold of three lines names the first",
		run: DroppedHoldRun{Exit: 1, Stdout: "scanning\n1234567 a.go: one\n89abcde b|c.go: two\n1234567 d.go: three\n"},
		want: DroppedHoldOutcome{Kind: DroppedHoldHeld, Text: "dropped base lines: 3, first a.go: one", Note: true,
			Record: "dropped base lines: 3, first a.go: one"}},
	{name: "a | in a file name made ¦", run: DroppedHoldRun{Exit: 1, Stdout: "1234567 x|y.go: a | b\n7654321 z.go: c\n"},
		want: DroppedHoldOutcome{Kind: DroppedHoldHeld, Text: "dropped base lines: 2, first x|y.go: a | b", Note: true,
			Record: "dropped base lines: 2, first x¦y.go: a ¦ b"}},
	{name: "a hold before the moved check", run: DroppedHoldRun{Exit: 1, Stdout: "1234567 a.go: one\n", Stderr: droppedHoldTestMovedL},
		want: DroppedHoldOutcome{Kind: DroppedHoldHeld, Text: "dropped base lines: 1, first a.go: one", Note: true,
			Record: "dropped base lines: 1, first a.go: one"}},
	{name: "a pass before the moved check", run: DroppedHoldRun{Stderr: droppedHoldTestMovedL}, want: droppedHoldTestPass},
	{name: "the ref moved", run: DroppedHoldRun{Exit: 2, Stderr: "swarm: dropped-lines: o/r's head on origin (refs/pull/7/head) is " +
		droppedHoldTestNow + ", not " + droppedHoldTestHead +
		": the PR moved, or GitHub has not updated the ref yet; run it on the head the PR has\n"},
		want: droppedHoldTestRefRefuse},
	{name: "the list moved", run: DroppedHoldRun{Exit: 2, Stderr: droppedHoldTestMovedL + "\n"}, want: droppedHoldTestListRefuse},
	{name: "the list moved, exit 1 with no line", run: DroppedHoldRun{Exit: 1, Stderr: droppedHoldTestMovedL},
		want: droppedHoldTestListRefuse},
	{name: "the ref moved, on the last line", run: DroppedHoldRun{Exit: 2, Stdout: "x (refs/pull/9/head) is " + droppedHoldTestNow +
		", not " + droppedHoldTestHead + ": the PR moved\n"}, want: droppedHoldTestRefRefuse},
	{name: "the moved list line not at its end", run: DroppedHoldRun{Exit: 2, Stderr: "swarm: " + droppedHoldTestHead + " is not among " +
		droppedHoldTestURL + "'s commits as gh lists them: the PR's head moved, then more"},
		want: droppedHoldTestUnchecked(
			droppedHoldTestHead+" is not among "+droppedHoldTestURL+"'s commits as gh lists them: the PR's head moved, then more",
			droppedHoldTestHead+" is not among "+droppedHoldTestURL+"'s commits as gh lists them: the PR's head moved, then more")},
	{name: "the moved ref line with no parens", run: DroppedHoldRun{Exit: 2, Stdout: "refs/pull/7/head is " + droppedHoldTestNow +
		", not " + droppedHoldTestHead + ": the PR moved"},
		want: droppedHoldTestUnchecked(
			"refs/pull/7/head is "+droppedHoldTestNow+", not "+droppedHoldTestHead+": the PR moved",
			"refs/pull/7/head is "+droppedHoldTestNow+", not "+droppedHoldTestHead+": the PR moved")},
	{name: "exit 1 with no line", run: DroppedHoldRun{Exit: 1, Stdout: "scanned\n"},
		want: droppedHoldTestUnchecked("dropped-lines exited 1 with no dropped line: scanned",
			"dropped-lines exited 1 with no dropped line: scanned")},
	{name: "exit 1 that said nothing", run: DroppedHoldRun{Exit: 1},
		want: droppedHoldTestUnchecked("dropped-lines exited 1 with no dropped line: dropped-lines exited 1 and said nothing",
			"dropped-lines exited 1 with no dropped line: dropped-lines exited 1 and said nothing")},
	{name: "exit 2 with a die line", run: DroppedHoldRun{Exit: 2, Stdout: "out line\n",
		Stderr: "warn\nswarm: dropped-lines: git cannot list the merges\x01 a|b\n"},
		want: droppedHoldTestUnchecked("git cannot list the merges a|b", "git cannot list the merges a¦b")},
	{name: "exit 2 with its last line", run: DroppedHoldRun{Exit: 2, Stdout: "first\nlast reason\n  \n"},
		want: droppedHoldTestUnchecked("last reason", "last reason")},
	{name: "exit 3 that said nothing", run: DroppedHoldRun{Exit: 3},
		want: droppedHoldTestUnchecked("dropped-lines exited 3 and said nothing", "dropped-lines exited 3 and said nothing")},
	{name: "the last die line wins", run: DroppedHoldRun{Exit: 2, Stderr: "swarm: first die\nswarm: second die\nplain\n"},
		want: droppedHoldTestUnchecked("second die", "second die")},
	{name: "an empty die line falls to stdout", run: DroppedHoldRun{Exit: 2, Stderr: "swarm: \nswarm:no-space\n"},
		want: droppedHoldTestUnchecked("dropped-lines exited 2 and said nothing", "dropped-lines exited 2 and said nothing")},
	{name: "control bytes dropped", run: DroppedHoldRun{Exit: 2, Stdout: "reason\t\x7f\n", Stderr: "swarm: \n"},
		want: droppedHoldTestUnchecked("reason", "reason")},
}

func TestDroppedHoldList(t *testing.T) {
	for _, c := range droppedHoldTestLists {
		droppedHoldTestRun(t, c)
	}
}

func TestDroppedHoldCheck(t *testing.T) {
	for _, c := range droppedHoldTestChecks {
		c.list = droppedHoldTestHead + " 2"
		c.wantArgs = droppedHoldTestArgs
		if c.board {
			c.wantArgs = droppedHoldTestArgs[2:]
		}
		droppedHoldTestRun(t, c)
	}
}

// droppedHoldTestRun runs the hold on c's reads, and checks its outcome, whether it read the head and
// the check's args.
func droppedHoldTestRun(t *testing.T, c droppedHoldTestCase) {
	t.Run(c.name, func(t *testing.T) {
		pr := DroppedHoldPR{Repo: "o/r", N: "7", Head: droppedHoldTestHead, Base: "main", URL: droppedHoldTestURL, Wait: "60", Story: "s"}
		if c.board {
			pr.Story = ""
		}
		headRead := false
		var args []string
		got := DroppedHold(pr, DroppedHoldReads{
			Commits: func() (string, int) { return c.list, c.listExit },
			Head:    func() string { headRead = true; return c.now },
			Check:   func(a []string) DroppedHoldRun { args = a; return c.run },
		})
		if got != c.want {
			t.Errorf("outcome\n got %+v\nwant %+v", got, c.want)
		}
		if headRead != c.wantHead {
			t.Errorf("head read: got %v, want %v", headRead, c.wantHead)
		}
		if !reflect.DeepEqual(args, c.wantArgs) {
			t.Errorf("check args: got %q, want %q", args, c.wantArgs)
		}
	})
}
