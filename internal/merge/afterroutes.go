package merge

// What swarm.sh merge does once a --board, --release or --lead PR has merged and its wait for CI on
// the base has ended: merge_pr's tail on those three routes (bin/lib/merge.sh), rule for rule. The
// story route's tail is after.go's. The wait has already recorded and printed its main-ci verdict on
// every route, and on --lead that is all there is: its tail runs no step but the claim's release, so no
// reconcile and no story note, which only the story route runs. The binary's merge (cmd/swarm/merge_tail.go)
// runs it, on --lead's route too for a PR an --asked-file run merges that no story or epic lists.

import (
	"fmt"
	"strings"
)

// The words merge_pr's tail matches on.
const (
	afterRouteBoard   = "--board"
	afterRouteRelease = "--release"
	afterRouteRebase  = "rebase"
	// afterRouteFinish starts an epic's Finish PR's branch, board/finish-<epic> (swarm.sh finish).
	afterRouteFinish = "board/finish-"
	// afterRouteBacklog is the backlog's Finish PR's branch, whose conductor merge leaves open.
	afterRouteBacklog = afterRouteFinish + "backlog"
	// afterRouteChecked is the word release_upgrade takes when the release's parent is the base its
	// release check read, and "" when it is not.
	afterRouteChecked = "checked"
)

// AfterRouteIn is what the tail reads: merge_pr's locals once the PR has merged, and the wait's verdict.
type AfterRouteIn struct {
	Route    string // merge_pr's only: --board, --release or --lead
	URL      string // the PR's URL, which is MERGE_TARGET on these routes
	Repo     string // owner/name
	N        string // the PR's number
	Base     string // its base branch
	HeadRef  string // its head branch
	Method   string // the merge method: squash, merge or rebase
	Oid      string // the merge commit, or through a queue its batch's pushed commit; "" when none
	Moid     string // through a queue, the PR's own merge commit; "" on a direct merge
	Files    string // the PR's files, as _ready-tell takes them (merge_pr's files)
	Ready    string // the stories ready before the PR merged, as _ready-tell takes them (merge_pr's ready)
	Version  string // the release's version (RELEASE_VERSION)
	Upgrade  string // yes with --upgrade, else ""
	Herdr    bool   // HERDR_ENV is 1
	RC       int    // the wait's exit, ciOK when no wait ran (no Oid)
	Why      string // the wait's verdict, as main-ci recorded it
	QueueBad string // QUEUE_BAD: the queue merged a head nobody checked, and why; else ""
}

// AfterRouteSteps are the steps the tail runs, each passed in.
type AfterRouteSteps struct {
	Say    func(line string)      // print a line on stdout
	Record func(fields ...string) // record_event: kind, target and outcome, in that order
	// Commits is how many commits PR n of repo has (gh pr view --json commits), or an error when gh
	// cannot read them.
	Commits func(n, repo string) (string, error)
	// ReadyTell is _ready-tell <url> <commit> <files> <ready> <prev>, its --pid the wiring's: its exit.
	ReadyTell func(url, commit, files, ready, prev string) int
	Conductor func(epic string) string // conductor_name: the conductor of epic
	PaneID    func(name string) string // agent_field <name> pane_id: its pane, or "" when herdr lists none
	// CloseWhenIdle starts the waiter that closes the conductor's pane, and prints what it does (idleclose.Start).
	CloseWhenIdle func(name, pane string)
	// ReleaseParent is _reader release-parent <repo> <commit> <base> with the base the release check
	// read: 0 when the commit's first parent is that base; else its exit, with the why of its failed:
	// line, or "" when it gave none.
	ReleaseParent func(repo, commit, base string) (why string, rc int)
	// ReleaseUpgrade is release_upgrade <repo> <commit> <version> <rc> <base> <parent> <upgrade>, which
	// warns when the update stops and never fails.
	ReleaseUpgrade func(repo, commit, version string, rc int, base, parent, upgrade string)
	CIData         func(why string) string // ci_data: why as merge shows it
	Release        func()                  // merge_release: free this run's claim on the PR
	// Reconcile is the story route's reconcile, which bash runs only with no route flag. No tail here
	// calls it; it is passed in so that a call would show.
	Reconcile func() int
}

// AfterRouteTail runs the tail on in's route and gives the line merge dies with, "" when it exits 0.
// On --board, once merged: the ready tell when CI on the base is green, then a Finish PR's conductor's
// close. On --release, once merged: the parent check and the upgrade. On every route, the claim's
// release, then the die for a CI that is neither green nor covered, then the QUEUE_BAD one.
func AfterRouteTail(in AfterRouteIn, s AfterRouteSteps) string {
	commit := in.Moid // through a queue, the PR's own merge commit, not its batch's
	if commit == "" {
		commit = in.Oid
	}
	if in.Route == afterRouteBoard && in.Oid != "" {
		if in.RC == ciOK {
			afterRouteReadyTell(in, s, commit)
		}
		afterRouteClose(in, s)
	}
	if in.Route == afterRouteRelease && in.Oid != "" {
		s.ReleaseUpgrade(in.Repo, commit, in.Version, in.RC, in.Base, afterRouteParent(in, s, commit), in.Upgrade)
	}
	s.Release()
	if in.RC != ciOK && in.RC != ciCovered {
		return "merge: CI on " + in.Base + " at " + droppedShort(in.Oid) + " is not green: " + s.CIData(in.Why)
	}
	if in.QueueBad != "" {
		return "merge: " + in.QueueBad
	}
	return ""
}

// afterRouteReadyTell tells the conductors of the stories a board PR made ready, with the board before
// it as prev: the merge commit's first parent, or for a direct rebase as many commits back as the PR
// has. A queue that rebases is read at ^1, as bash reads it. A failed tell only warns.
func afterRouteReadyTell(in AfterRouteIn, s AfterRouteSteps, commit string) {
	prev := commit + "^1"
	if in.Method == afterRouteRebase && in.Moid == "" {
		if k, err := s.Commits(in.N, in.Repo); err == nil && afterRouteCount(k) {
			prev = in.Oid + "~" + k
		}
	}
	if rc := s.ReadyTell(in.URL, commit, in.Files, in.Ready, prev); rc != 0 {
		s.Say(fmt.Sprintf("warning: telling conductors what %s made ready failed (exit %d)", in.URL, rc))
	}
}

// afterRouteCount reports whether k is a count above 0 in bash's ^[1-9][0-9]*$.
func afterRouteCount(k string) bool {
	return k != "" && k[0] != '0' && strings.Trim(k, "0123456789") == ""
}

// afterRouteClose closes an epic's Finish PR's conductor once it is idle, where herdr lists it. Outside
// herdr nothing can wait to close it, which is said. The backlog's conductor is left open.
func afterRouteClose(in AfterRouteIn, s AfterRouteSteps) {
	epic, ok := strings.CutPrefix(in.HeadRef, afterRouteFinish)
	if !ok || in.HeadRef == afterRouteBacklog {
		return
	}
	p := s.Conductor(epic)
	k := s.PaneID(p)
	switch {
	case k == "":
	case in.Herdr:
		s.CloseWhenIdle(p, k)
	default:
		s.Say(p + " stays open: this merge ran outside herdr, so nothing waits to close it; close it with swarm.sh close " + p + " once it is idle")
	}
}

// afterRouteParent is release_parent: afterRouteChecked when the release's merge commit's first
// parent is the base its check read; else it records and warns that the release ships commits no
// check read, or that whether it does is unknown, and gives "".
func afterRouteParent(in AfterRouteIn, s AfterRouteSteps, commit string) string {
	why, rc := s.ReleaseParent(in.Repo, commit, in.Base)
	if rc == 0 {
		return afterRouteChecked
	}
	if why == "" {
		why = fmt.Sprintf("the swarm binary exited %d, so whether it ships commits the release check never read is unknown", rc)
	}
	s.Record("merge", in.URL, "unchecked: "+why)
	s.Say("warning: " + why)
	return ""
}
