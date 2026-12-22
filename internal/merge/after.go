package merge

// after.go is merge_pr's end, rule for rule: its wait for CI on the base once the PR has merged, which
// every route shares (bin/lib/merge.sh:1457-1501, with queue_main, :164-173), the story route's tail
// (:1533-1566) and merge_landed (:1575-1599). Every step another package owns is a func in AfterSteps,
// called in bash's order and only where bash calls it; ci_gate's queue-main and main modes run in this
// process through AfterGate. Nothing runs it yet: merge-switch wires it into merge's Go. A line for
// events.tsv goes through AfterSteps.Record, with record_event's fields in order.

import (
	"bytes"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// AfterPR is what merge_pr knows of its PR when its end runs, each field bash's local or global of that
// name.
type AfterPR struct {
	Route    string // only: "" on the story route, else --board, --release or --lead
	Queue    bool   // queue = yes: the PR went through the merge queue
	Repo     string // <owner/repo>
	N        string // the PR's number
	Base     string
	Changed  string // the number of files the PR changes
	Oid      string // the commit CI on the base is read at; "" when the queue merged another head (QUEUE_BAD)
	Target   string // MERGE_TARGET: the story's slug, or the PR's URL off the story route
	URL      string
	Grp      string // the story's epic, - for none; "" for an epic's PR, which gets no note
	QueueBad string // QUEUE_BAD: why the queue's merge is bad, "" when it is not
	Project  string // PROJECT_DIR, whose .swarm/main-waits the story route's wait records in
	// The wait's settings, as merge_pr passes them to ci_gate: SWARM_MERGE_CI_SECONDS else
	// MERGE_CI_SECONDS, SWARM_MERGE_POLL else MERGE_POLL scaled, SWARM_MERGE_CI_GRACE else
	// MERGE_CI_GRACE, and SWARM_MERGE_POLL_MAX else MERGE_POLL_MAX scaled. The caller resolves them,
	// so this package reads no SWARM_ name.
	CISeconds, Poll, Grace, PollMax string
}

// AfterSteps is what merge's end runs. Each func stands for one of bash's calls: an exit is what bash's
// $? would read, and a string what its $( ) would keep, trailing newlines dropped.
type AfterSteps struct {
	// Gate runs ci_gate with args, as AfterGate does: its stdout, with its stderr in it when both is set
	// (queue_main's 2>&1), and its exit.
	Gate func(args []string, both bool) (string, int)
	// MainNotes is `_main-notes <repo> <target> <why>`. Its exit is not 0 only when it stopped merge,
	// as set -e stops bash.
	MainNotes func(repo, target, why string) int
	MainKey   func(repo, base string) string // main_key
	ClearRed  func(key, sha, why string) int // clear_red_main
	// FixMain is `_fix-main-story --target <target> <repo> <sha> <base> <checks> <note>`.
	FixMain func(target, repo, sha, base, checks, note string) int
	CIData  func(text string) string // ci_data, given text as bash's <<< gives it, less its newline
	// Reconcile is `reconcile --pid <pid>`: its exit, and the first line of its own die file ("" for none).
	Reconcile func() (int, string)
	StoryNote func(url, target, grp, caveat string) int // _story-note
	Release   func()                                    // merge_release: let go of the claim on the PR
	Record    func(command, target, outcome string)     // record_event
	Say       func(line string)                         // one line on merge's stdout, as echo prints it
}

// AfterVerdict is the wait's verdict, which Run hands to the route's tail: bash's rc, why and note.
type AfterVerdict struct {
	Code int    // ciOK, ciRed, ciTimeout, ciError or ciCovered
	Why  string // its line: ok, red <checks>, timeout (...), error ..., or covered by <sha7> (PR #<n>)
	Note string // a red's note: line, for fix-main
	// Stop is not 0 when a step stopped merge, as set -e stops bash: its exit. Nothing after it runs.
	Stop int
}

// AfterEnd is how merge's end ends: Exit, and Die, the line bash's die prints after `swarm: `, "" for none.
type AfterEnd struct {
	Exit int
	Die  string
}

// afterCovered is ci_gate main's covered line: the newer merge's commit and PR.
var afterCovered = regexp.MustCompile(`^covered ([0-9a-f]{40}) ([0-9]+)$`)

// The lines merge's end prints, notes and dies with that two places share.
const (
	afterReconcileDie = "merge: reconcile failed after the merge; run swarm.sh reconcile"
	afterReconcileWhy = "reconcile failed after it (%s), so which stories it made ready is not known until swarm.sh reconcile succeeds"
	afterOverride     = ". This overrides the startable pass after this note: do not start any story whose depends_on names "
)

// AfterGate is AfterSteps.Gate over this package's CIGate, run in this process with d's host, store and
// clock: what bash's ci_gate and binary_run _ci-gate print on stdout, with stderr there too when both
// is set (else on d.Stderr), as $( ) keeps it, and the exit.
func AfterGate(d Deps) func(args []string, both bool) (string, int) {
	return func(args []string, both bool) (string, int) {
		var out bytes.Buffer
		g := d
		g.Stdout = &out
		if both {
			g.Stderr = &out
		}
		rc := CIGate(g, args)
		return strings.TrimRight(out.String(), "\n"), rc
	}
}

// AfterWait is the wait for CI on the base at pr.Oid, with nothing read when Oid is "": through the queue,
// its run may stand for that CI (afterQueueMain); else ci_gate main, recording in .swarm/main-waits on
// the story route only. It records `main-ci <target> <why>`, prints `main-ci: <ci_data of why>` and,
// when covered, the `CI on <base> at <o7> is left to ...` line. Then a green base clears its red main and
// a red one gets its fix-main story, each failure a warning only.
func AfterWait(pr AfterPR, s AfterSteps) AfterVerdict {
	if pr.Oid == "" {
		return AfterVerdict{Code: ciOK}
	}
	v := afterCI(pr, s)
	if v.Stop != 0 {
		return v
	}
	if v.Code == ciCovered {
		if m := afterCovered.FindStringSubmatch(v.Why); m != nil {
			v.Why = "covered by " + cutRunes(m[1], shortSHA) + " (PR #" + m[2] + ")"
		} else {
			v.Code, v.Why = ciError, "error ci_gate main said "+strings.ReplaceAll(v.Why, "\n", "; ")
		}
	}
	if before, note, ok := strings.Cut(v.Why, "\nnote: "); ok {
		v.Note = note
		v.Why, _, _ = strings.Cut(before, "\n")
	}
	s.Record("main-ci", pr.Target, v.Why)
	s.Say("main-ci: " + s.CIData(v.Why))
	o7 := cutRunes(pr.Oid, shortSHA)
	if v.Code == ciCovered {
		s.Say("CI on " + pr.Base + " at " + o7 + " is left to the merge of " + strings.TrimPrefix(v.Why, "covered by ") +
			", whose commit holds it: that merge prints its result, and its fix-main: line if it goes red")
	}
	switch v.Code {
	case ciOK:
		if rc := s.ClearRed(s.MainKey(pr.Repo, pr.Base), pr.Oid, "CI on "+pr.Base+" is green at "+o7); rc != 0 {
			s.Say("main green, and clearing its red main failed (exit " + strconv.Itoa(rc) + ")")
		}
	case ciRed:
		if rc := s.FixMain(pr.Target, pr.Repo, pr.Oid, pr.Base, strings.TrimPrefix(v.Why, "red "), v.Note); rc != 0 {
			s.Say("main red, and fix_main failed (exit " + strconv.Itoa(rc) + ")")
		}
	}
	return v
}

// afterCI is the wait's verdict before AfterWait reads it: `ok (queue run on <o7>)` when the queue's run
// stands for CI on the base, else ci_gate main's line and exit, `error (exit <rc>)` when it printed
// nothing. A green main's notes print, and its why is then ok.
func afterCI(pr AfterPR, s AfterSteps) AfterVerdict {
	waits := ""
	if pr.Route == "" {
		waits = pr.Project + "/.swarm/main-waits"
	}
	if pr.Queue && afterQueueMain(pr, s) {
		return AfterVerdict{Code: ciOK, Why: "ok (queue run on " + cutRunes(pr.Oid, shortSHA) + ")"}
	}
	out, rc := s.Gate([]string{"main", pr.Repo, pr.Oid, pr.Base, pr.N, pr.Changed, pr.CISeconds, pr.Poll,
		pr.Grace, pr.PollMax, waits}, false)
	if rc != ciOK {
		if out == "" {
			out = "error (exit " + strconv.Itoa(rc) + ")"
		}
		return AfterVerdict{Code: rc, Why: out}
	}
	if stop := s.MainNotes(pr.Repo, pr.Target, out); stop != 0 {
		return AfterVerdict{Stop: stop}
	}
	return AfterVerdict{Code: ciOK, Why: "ok"}
}

// afterQueueMain is queue_main: whether the queue's run on pr.Oid stands for CI on the base, which
// queue-main says with exactly `ok queue <o7>` and exit 0. Its full answer (`full ...`, queueMainFull)
// says nothing; any other end prints a warning naming its exit and ci_data of its last line.
func afterQueueMain(pr AfterPR, s AfterSteps) bool {
	o7 := cutRunes(pr.Oid, shortSHA)
	out, rc := s.Gate([]string{"queue-main", pr.Repo, pr.Oid, pr.Base, pr.CISeconds, pr.Poll}, true)
	if rc == ciOK && out == "ok queue "+o7 {
		return true
	}
	if rc == queueMainFull && strings.HasPrefix(out, "full ") {
		return false
	}
	last := out[strings.LastIndex(out, "\n")+1:]
	if last != "" {
		last = ": " + s.CIData(last)
	}
	s.Say("warning: could not tell whether the merge queue's run on " + o7 + " stands for CI on " + pr.Base +
		" (exit " + strconv.Itoa(rc) + last + "), so merge waits for CI there itself")
	return false
}

// AfterStory is the story route's tail, given the wait's verdict: reconcile, then the note to the story's
// conductor with its caveats, then merge's end (AfterFinish), with the claim released and merge dying
// first when reconcile failed. A verdict that stopped merge ends it here.
func AfterStory(pr AfterPR, v AfterVerdict, s AfterSteps) AfterEnd {
	if v.Stop != 0 {
		return AfterEnd{Exit: v.Stop}
	}
	rwhy := afterReconcile(s)
	if pr.Grp != "" {
		afterNote(pr, afterStoryCaveat(pr, v, rwhy), s)
	}
	if rwhy != "" {
		s.Release()
		return AfterEnd{Exit: 1, Die: afterReconcileDie}
	}
	return AfterFinish(pr, v, s)
}

// afterStoryCaveat is the story note's caveat: a bad queue merge, CI on the base not green (a covered
// wait counts as green: the newer merge notes only its own conductor), a failed reconcile, each joined by
// `, and `, then the override clause when CI is not green or the queue merge is bad.
func afterStoryCaveat(pr AfterPR, v AfterVerdict, rwhy string) string {
	var parts []string
	if pr.QueueBad != "" {
		parts = append(parts, "the merge queue merged a head nobody checked ("+pr.QueueBad+
			"), so start none of the stories waiting on it until what merged is reviewed")
	}
	green := v.Code == ciOK || v.Code == ciCovered
	if !green && pr.Oid != "" {
		first, _, _ := strings.Cut(v.Why, " ")
		parts = append(parts, "CI on "+pr.Base+" at "+cutRunes(pr.Oid, shortSHA)+" is not green ("+first+
			"), so start none of the stories waiting on it until it is")
	}
	if rwhy != "" {
		parts = append(parts, fmt.Sprintf(afterReconcileWhy, rwhy))
	}
	caveat := strings.Join(parts, ", and ")
	if !green || pr.QueueBad != "" {
		caveat += afterOverride + pr.Target
	}
	return caveat
}

// AfterFinish is how merge ends on every route once its tail has run: the claim released, then a die when
// CI on the base is not green (covered is) or the queue merged a head nobody checked.
func AfterFinish(pr AfterPR, v AfterVerdict, s AfterSteps) AfterEnd {
	s.Release()
	if v.Code != ciOK && v.Code != ciCovered {
		return AfterEnd{Exit: 1, Die: "merge: CI on " + pr.Base + " at " + cutRunes(pr.Oid, shortSHA) +
			" is not green: " + s.CIData(v.Why)}
	}
	if pr.QueueBad != "" {
		return AfterEnd{Exit: 1, Die: "merge: " + pr.QueueBad}
	}
	return AfterEnd{}
}

// AfterLanded is merge_landed: the PR merged while this run waited, by another swarm.sh merge or by
// hand. It records `merged elsewhere`, releases the claim and prints line. Off the story route it ends
// there, with no reconcile; on it, it reconciles and notes the story's conductor that nothing waited for
// CI on the base, and dies when reconcile failed. Its caller frees merge's lock first, when it holds it.
func AfterLanded(pr AfterPR, line string, s AfterSteps) AfterEnd {
	s.Record("merge", pr.Target, "merged elsewhere")
	s.Release()
	s.Say(line)
	if pr.Route != "" {
		return AfterEnd{}
	}
	rwhy := afterReconcile(s)
	if pr.Grp != "" {
		caveat := "this run did not make the merge, so it did not wait for CI on " + pr.Base +
			"; start none of the stories waiting on it until CI on " + pr.Base + " is green"
		if rwhy != "" {
			caveat += ", and " + fmt.Sprintf(afterReconcileWhy, rwhy)
		}
		afterNote(pr, caveat+afterOverride+pr.Target, s)
	}
	if rwhy != "" {
		return AfterEnd{Exit: 1, Die: afterReconcileDie}
	}
	return AfterEnd{}
}

// afterReconcile runs reconcile and gives "" when it passed. When it failed it records
// `reconcile - <its die line>` (`failed (exit <rc>)` with none) and gives the die line, or `exit <rc>`.
func afterReconcile(s AfterSteps) string {
	rc, die := s.Reconcile()
	if rc == 0 {
		return ""
	}
	exit := "exit " + strconv.Itoa(rc)
	if die == "" {
		s.Record("reconcile", "-", "failed ("+exit+")")
		return exit
	}
	s.Record("reconcile", "-", die)
	return die
}

// afterNote tells the story's conductor its PR merged, with caveat, warning when that fails.
func afterNote(pr AfterPR, caveat string, s AfterSteps) {
	if rc := s.StoryNote(pr.URL, pr.Target, pr.Grp, caveat); rc != 0 {
		s.Say("warning: telling the conductor of " + pr.Target + " that " + pr.URL + " merged failed (exit " +
			strconv.Itoa(rc) + ")")
	}
}
