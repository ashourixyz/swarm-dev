package merge

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
)

// Each case's want is the bash's: merge_pr's tail cut from bin/lib/merge.sh and run with the real
// release_parent and every other step stubbed to print the line afterRouteSteps logs (the PR names the
// commands).

const (
	afterRouteTestURL = "https://github.com/o/r/pull/7"
	afterRouteTestOid = "1111111aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	afterRouteTestMid = "2222222bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	afterRouteTestBad = "#7 merged at x: review what merged"
	afterRouteTestRed = "merge: CI on main at 1111111 is not green: data:red ci"
)

// afterRouteFake is what the stub steps answer.
type afterRouteFake struct {
	commits   string
	commitErr error
	tellRC    int
	pane      string
	parentWhy string
	parentRC  int
}

// afterRouteSteps gives stub steps that answer as f does and log each call, in bash's order, to log.
func afterRouteSteps(f afterRouteFake, log *[]string) AfterRouteSteps {
	add := func(s string) { *log = append(*log, s) }
	return AfterRouteSteps{
		Say:    add,
		Record: func(fields ...string) { add("record " + strings.Join(fields, "|")) },
		Commits: func(n, repo string) (string, error) {
			add("commits " + n + " " + repo)
			return f.commits, f.commitErr
		},
		ReadyTell: func(url, commit, files, ready, prev string) int {
			add("ready-tell " + strings.Join([]string{url, commit, files, ready, prev}, "|"))
			return f.tellRC
		},
		Conductor: func(epic string) string { return "conduct-" + epic },
		PaneID: func(name string) string {
			add("pane-id " + name)
			return f.pane
		},
		CloseWhenIdle: func(name, pane string) { add("close-when-idle " + name + "|" + pane) },
		ReleaseParent: func(repo, commit, base string) (string, int) { return f.parentWhy, f.parentRC },
		ReleaseUpgrade: func(repo, commit, version string, rc int, base, parent, upgrade string) {
			add(fmt.Sprintf("release-upgrade %s|%s|%s|%d|%s|%s|%s", repo, commit, version, rc, base, parent, upgrade))
		},
		CIData:    func(why string) string { return "data:" + why },
		Release:   func() { add("release") },
		Reconcile: func() int { add("reconcile"); return 0 },
	}
}

// afterRouteCase is one tail: its route's locals, what the steps answer, and the bash's calls and die.
type afterRouteCase struct {
	name string
	in   AfterRouteIn
	fake afterRouteFake
	want []string
	die  string
}

// afterRouteIn is a merged PR on route, with the locals every case shares.
func afterRouteIn(route string, edit func(*AfterRouteIn)) AfterRouteIn {
	in := AfterRouteIn{Route: route, URL: afterRouteTestURL, Repo: "o/r", N: "7", Base: "main", HeadRef: "board/x",
		Method: "squash", Oid: afterRouteTestOid, Files: "f", Ready: "r", Version: "1.2.3", Why: "ok"}
	if edit != nil {
		edit(&in)
	}
	return in
}

// afterRouteTell is the ready tell's log line for commit and prev.
func afterRouteTell(commit, prev string) string {
	return "ready-tell " + afterRouteTestURL + "|" + commit + "|f|r|" + prev
}

func afterRouteRun(t *testing.T, cases []afterRouteCase) {
	t.Helper()
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var log []string
			die := AfterRouteTail(c.in, afterRouteSteps(c.fake, &log))
			if !slices.Equal(log, c.want) {
				t.Errorf("calls:\n%s\nwant:\n%s", strings.Join(log, "\n"), strings.Join(c.want, "\n"))
			}
			if die != c.die {
				t.Errorf("die %q, want %q", die, c.die)
			}
		})
	}
}

// TestAfterRouteBoardReadyTell holds the ready tell's prev in each form, and no tell when CI on the base
// is not green.
func TestAfterRouteBoardReadyTell(t *testing.T) {
	oid, mid := afterRouteTestOid, afterRouteTestMid
	rebase := func(in *AfterRouteIn) { in.Method = "rebase" }
	afterRouteRun(t, []afterRouteCase{
		{name: "direct squash: oid^1", in: afterRouteIn("--board", nil),
			want: []string{afterRouteTell(oid, oid+"^1"), "release"}},
		{name: "through a queue: moid^1", in: afterRouteIn("--board", func(in *AfterRouteIn) { in.Moid = mid }),
			want: []string{afterRouteTell(mid, mid+"^1"), "release"}},
		{name: "direct rebase: oid~commits", in: afterRouteIn("--board", rebase), fake: afterRouteFake{commits: "3"},
			want: []string{"commits 7 o/r", afterRouteTell(oid, oid+"~3"), "release"}},
		{name: "direct rebase, commits unread: oid^1", in: afterRouteIn("--board", rebase),
			fake: afterRouteFake{commits: "3", commitErr: errors.New("gh failed")},
			want: []string{"commits 7 o/r", afterRouteTell(oid, oid+"^1"), "release"}},
		{name: "direct rebase, zero commits: oid^1", in: afterRouteIn("--board", rebase), fake: afterRouteFake{commits: "0"},
			want: []string{"commits 7 o/r", afterRouteTell(oid, oid+"^1"), "release"}},
		{name: "rebase through a queue: moid^1, no commits read",
			in:   afterRouteIn("--board", func(in *AfterRouteIn) { in.Method, in.Moid = "rebase", mid }),
			fake: afterRouteFake{commits: "3"},
			want: []string{afterRouteTell(mid, mid+"^1"), "release"}},
		{name: "red: no tell", in: afterRouteIn("--board", func(in *AfterRouteIn) { in.RC, in.Why = ciRed, "red ci" }),
			want: []string{"release"}, die: afterRouteTestRed},
		{name: "covered: no tell",
			in:   afterRouteIn("--board", func(in *AfterRouteIn) { in.RC, in.Why = ciCovered, "covered by 3333333 (PR #9)" }),
			want: []string{"release"}},
		{name: "tell fails: a warning", in: afterRouteIn("--board", nil), fake: afterRouteFake{tellRC: 3},
			want: []string{afterRouteTell(oid, oid+"^1"),
				"warning: telling conductors what " + afterRouteTestURL + " made ready failed (exit 3)", "release"}},
		{name: "no merge commit: no tell, the QUEUE_BAD die",
			in: afterRouteIn("--board", func(in *AfterRouteIn) {
				in.Oid, in.HeadRef, in.Herdr, in.QueueBad = "", "board/finish-ep", true, afterRouteTestBad
			}),
			fake: afterRouteFake{pane: "w1:p2"},
			want: []string{"release"}, die: "merge: " + afterRouteTestBad},
	})
}

// TestAfterRouteFinish holds a Finish PR's conductor's close: in herdr, outside it, with no pane, red,
// and finish-backlog's left open.
func TestAfterRouteFinish(t *testing.T) {
	tell := afterRouteTell(afterRouteTestOid, afterRouteTestOid+"^1")
	finish := func(ref string, herdr bool, rc int) AfterRouteIn {
		return afterRouteIn("--board", func(in *AfterRouteIn) {
			in.HeadRef, in.Herdr, in.RC = ref, herdr, rc
			if rc != ciOK {
				in.Why = "red ci"
			}
		})
	}
	pane := afterRouteFake{pane: "w1:p2"}
	afterRouteRun(t, []afterRouteCase{
		{name: "in herdr: closes when idle", in: finish("board/finish-ep", true, ciOK), fake: pane,
			want: []string{tell, "pane-id conduct-ep", "close-when-idle conduct-ep|w1:p2", "release"}},
		{name: "outside herdr: stays open", in: finish("board/finish-ep", false, ciOK), fake: pane,
			want: []string{tell, "pane-id conduct-ep",
				"conduct-ep stays open: this merge ran outside herdr, so nothing waits to close it; close it with swarm.sh close conduct-ep once it is idle",
				"release"}},
		{name: "no pane: nothing said", in: finish("board/finish-ep", true, ciOK),
			want: []string{tell, "pane-id conduct-ep", "release"}},
		{name: "finish-backlog: left open", in: finish("board/finish-backlog", true, ciOK), fake: pane,
			want: []string{tell, "release"}},
		{name: "red: closes, no tell", in: finish("board/finish-ep", true, ciRed), fake: pane,
			want: []string{"pane-id conduct-ep", "close-when-idle conduct-ep|w1:p2", "release"}, die: afterRouteTestRed},
	})
}

// TestAfterRouteRelease holds the parent check and the upgrade: with and without --upgrade, a failed
// parent check with its why and with none, a red base, and no merge commit.
func TestAfterRouteRelease(t *testing.T) {
	oid := afterRouteTestOid
	upgrade := func(commit string, rc int, parent, up string) string {
		return fmt.Sprintf("release-upgrade o/r|%s|1.2.3|%d|main|%s|%s", commit, rc, parent, up)
	}
	shipped := "ships 2 commits the release check never read"
	died := "the swarm binary exited 2, so whether it ships commits the release check never read is unknown"
	afterRouteRun(t, []afterRouteCase{
		{name: "checked", in: afterRouteIn("--release", nil),
			want: []string{upgrade(oid, ciOK, "checked", ""), "release"}},
		{name: "--upgrade through a queue: the PR's own commit",
			in:   afterRouteIn("--release", func(in *AfterRouteIn) { in.Moid, in.Upgrade = afterRouteTestMid, "yes" }),
			want: []string{upgrade(afterRouteTestMid, ciOK, "checked", "yes"), "release"}},
		{name: "parent failed with a why", in: afterRouteIn("--release", nil),
			fake: afterRouteFake{parentWhy: shipped, parentRC: 1},
			want: []string{"record merge|" + afterRouteTestURL + "|unchecked: " + shipped, "warning: " + shipped,
				upgrade(oid, ciOK, "", ""), "release"}},
		{name: "parent died with none", in: afterRouteIn("--release", nil), fake: afterRouteFake{parentRC: 2},
			want: []string{"record merge|" + afterRouteTestURL + "|unchecked: " + died, "warning: " + died,
				upgrade(oid, ciOK, "", ""), "release"}},
		{name: "red: upgrade given the exit, then the die",
			in:   afterRouteIn("--release", func(in *AfterRouteIn) { in.RC, in.Why = ciRed, "red ci" }),
			want: []string{upgrade(oid, ciRed, "checked", ""), "release"}, die: afterRouteTestRed},
		{name: "no merge commit: the QUEUE_BAD die",
			in:   afterRouteIn("--release", func(in *AfterRouteIn) { in.Oid, in.QueueBad = "", afterRouteTestBad }),
			want: []string{"release"}, die: "merge: " + afterRouteTestBad},
	})
}

// TestAfterRouteLead holds --lead's tail: the claim's release and its exit, with no reconcile.
func TestAfterRouteLead(t *testing.T) {
	lead := func(rc int, why, bad string) AfterRouteIn {
		return afterRouteIn("--lead", func(in *AfterRouteIn) { in.RC, in.Why, in.QueueBad = rc, why, bad })
	}
	release := []string{"release"}
	afterRouteRun(t, []afterRouteCase{
		{name: "ok", in: lead(ciOK, "ok", ""), want: release},
		{name: "red", in: lead(ciRed, "red ci", ""), want: release, die: afterRouteTestRed},
		{name: "timeout", in: lead(ciTimeout, "timeout after 600s", ""), want: release,
			die: "merge: CI on main at 1111111 is not green: data:timeout after 600s"},
		{name: "covered", in: lead(ciCovered, "covered by 3333333 (PR #9)", ""), want: release},
		{name: "QUEUE_BAD", in: lead(ciOK, "ok", afterRouteTestBad), want: release, die: "merge: " + afterRouteTestBad},
		{name: "red and QUEUE_BAD: the CI die first", in: lead(ciRed, "red ci", afterRouteTestBad), want: release,
			die: afterRouteTestRed},
	})
}
