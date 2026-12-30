package main

// This test holds merge --asked-file at its wiring: each case runs this test binary as the real command over
// moved_merge_gates_test.go's project and gh. The rules have their own tests in internal/merge; a case here
// goes red when the command stops handing one of them the flag, or loses the user's words. It took the place
// of a bash test.

import (
	"net/url"
	"os"
	"os/exec"
	"strings"
	"testing"
)

// The user's words as typed, with what a shell or events.tsv would act on, and as merge cleans them.
const (
	movedMergeAskedTyped = "merge it:\tthe user merges it\nit waits on the user's merge ~~ `touch x` $(touch x) \"now\"\n"
	movedMergeAskedWords = "merge it: the user merges it it waits on the user's merge `touch x` $(touch x) \"now\""
)

// The start of an events.tsv line for story s and for the PR, and what a run says as it lifts each hold.
const (
	movedMergeAskedS        = "merge s "
	movedMergeAskedPR       = "merge " + movedMergeGatesURL + " "
	movedMergeAskedLifted   = ", lifted on the user's words <words>|"
	movedMergeAskedMoney    = movedMergeAskedS + "asked: s costs money" + movedMergeAskedLifted
	movedMergeAskedUnlisted = "asked: no story or epic lists "
	movedMergeAskedDone     = movedMergeAskedS + "ok <words>|main-ci s ok|reconcile s ok (finished)"
)

// movedMergeAskedCase is one merge: what is set up, how it is run, and what it must do.
type movedMergeAskedCase struct {
	name, config string
	setup        func(f *movedMergeGatesFix)
	args         []string // merge's, --asked-file with the words' file and movedMergeGatesURL unless given
	pane         string   // the herdr pane it runs in, none when ""
	code, merges int      // its exit, and how many gh pr merge it runs
	events       string   // events.tsv after it, as movedMergeAskedEvents gives it
	early        bool     // it stops before any gh call and any claim on the PR
	after        func(f *movedMergeGatesFix, out string)
}

// movedMergeAskedEvents is events.tsv's lines joined by |, each its command, target and outcome, then its
// hold= and asked= fields, the user's words shown as <words>; last is the last line's outcome. It fails for a
// lifted line merge did not print.
func movedMergeAskedEvents(f *movedMergeGatesFix, out string) (events, last string) {
	f.t.Helper()
	var got []string
	for _, l := range strings.Split(f.read("proj/.swarm/events.tsv"), "\n") {
		c := strings.Split(l, "\t")
		if len(c) != 5 {
			continue
		}
		outcome, tail, _ := strings.Cut(c[4], " ~~ ")
		if strings.HasPrefix(outcome, "asked: ") && !strings.Contains(out, outcome+"\n") {
			f.t.Errorf("merge logs %q and does not print it:\n%s", outcome, out)
		}
		last = outcome
		line := []string{c[1], c[2], outcome}
		for _, field := range strings.Fields(tail) {
			if field == "asked="+url.QueryEscape(movedMergeAskedWords) {
				field = "<words>"
			}
			if field == "<words>" || strings.HasPrefix(field, "asked=") || strings.HasPrefix(field, "hold=") {
				line = append(line, field)
			}
		}
		got = append(got, strings.Join(line, " "))
	}
	return strings.Join(got, "|"), last
}

// run is c in a project of its own.
func (c movedMergeAskedCase) run(t *testing.T) {
	f := movedMergeGatesNew(t, c.config)
	f.write("words", movedMergeAskedTyped)
	if c.setup != nil {
		c.setup(f)
	}
	if c.pane != "" {
		f.extra = []string{mergeHerdrEnv + "=" + mergeHerdrOn, "HERDR_PANE_ID=" + c.pane}
	}
	args := c.args
	if args == nil {
		args = []string{"--asked-file", "../words", movedMergeGatesURL}
	}
	cmd := exec.Command(os.Args[0], append([]string{mergeName}, args...)...)
	cmd.Dir, cmd.Env, cmd.WaitDelay, cmd.Stdin = f.proj, f.environ(), childWait, strings.NewReader(movedMergeAskedTyped)
	b, err := cmd.CombinedOutput()
	out := string(b)
	if code, merges := cmd.ProcessState.ExitCode(), len(f.calls("pr merge ")); code != c.code || merges != c.merges {
		t.Errorf("exit %d (%v) and %d gh pr merge, want %d and %d:\n%s", code, err, merges, c.code, c.merges, out)
	}
	got, last := movedMergeAskedEvents(f, out)
	if got != c.events {
		t.Errorf("events.tsv\n got %s\nwant %s\nand merge printed:\n%s", got, c.events, out)
	}
	if c.code != 0 && !strings.Contains(out, "swarm: merge: "+last+"\n") {
		t.Errorf("merge does not die with %q:\n%s", last, out)
	}
	if _, err := os.Stat(f.proj + "/" + mergeWaiterDir); c.early && (len(f.calls()) != 0 || !os.IsNotExist(err)) {
		t.Errorf("a run that stops first made the gh calls %q, and its claims' folder reads %v; want neither", f.calls(), err)
	}
	if c.after != nil {
		c.after(f, out)
	}
}

// If merge lost the words, put them on a line that is no merge line, or read them late; took a PR a story
// lists for an unlisted one, or reconciled for one that is; let the words past the head, plugin.json, costs:
// or pinned-head check, or an agent's pane use them; or stopped handing a hold the flag that lifts it, a PR
// would merge on words nobody can check, or one the user asked for would not: its case goes red.
func TestMovedMergeAsked(t *testing.T) {
	t.Parallel()
	const pr, own = movedMergeGatesURL, movedMergeGatesOwnURL
	// onCall gives gh the answer kv once merge makes the call that holds part.
	onCall := func(part string, kv ...string) func(*movedMergeGatesFix) {
		return func(f *movedMergeGatesFix) {
			f.locked(func() {
				f.onCall = func(line string) {
					if strings.Contains(line, part) {
						f.set(kv...)
					}
				}
			})
		}
	}
	// unlisted takes story s off the board and puts the PR on the lead's branch, beside story t, whose own PR
	// has merged: any reconcile finishes t.
	unlisted := func(f *movedMergeGatesFix) {
		f.dropStory()
		f.story("t", "status: review", "prs: "+strings.TrimSuffix(pr, "7")+"8")
		f.set("headref", "lead/fix", "state.8", "MERGED")
	}
	unreconciled := func(f *movedMergeGatesFix, out string) {
		if strings.Contains(out, "reconcile:") || f.read("proj/docs/stories/t.md") == "" || f.read("proj/.swarm/board-state/stories/t") != "" {
			f.t.Errorf("merge reconciled:\n%s", out)
		}
	}
	// deletes is a costs: money story's PR that deletes the story's own file.
	deletes := func(kv ...string) func(*movedMergeGatesFix) {
		return func(f *movedMergeGatesFix) {
			f.fresh("costs: money")
			f.set("diff", "diff --git a/docs/stories/s.md b/docs/stories/s.md\ndeleted file mode 100644\n--- a/docs/stories/s.md\n+++ /dev/null\n"+
				"@@ -1,4 +0,0 @@\n----\n-status: review\n-costs: money\n----\n")
			f.set(kv...)
		}
	}
	// panes puts the conductor of epic e in pane w:c and review-s in w:r, panes this project started.
	panes := func(f *movedMergeGatesFix) {
		f.write("proj/.swarm/state/e", "w:c conduct-e\n")
		f.write("proj/.swarm/state/r", "w:r review-s\n")
		f.write("proj/.swarm/agents.tsv", "2026-10-26\treview\treview-s\tclaude\tsonnet\thigh\t-\n")
		writeExecutable(f.t, f.bin+"/herdr", `#!/bin/sh
[ "$1 $2" = 'agent list' ] && echo '{"result":{"agents":[{"name":"conduct-e","pane_id":"w:c"},{"name":"review-s","pane_id":"w:r"}]}}'
`)
	}
	const costs = "held: " + pr + " changes a costs: line in docs/stories/"
	for _, c := range []movedMergeAskedCase{
		{name: "a: the words from a file", merges: 1, events: movedMergeAskedDone},
		{name: "a: the words from stdin", args: []string{"--asked-file", "-", pr}, merges: 1, events: movedMergeAskedDone},
		{name: "b: a file that is not there", args: []string{"--asked-file", "../gone", pr}, code: 1, early: true,
			events: movedMergeAskedPR + "--asked-file: cannot read ../gone: no such file or directory"},
		{name: "c: no story lists the PR", args: []string{"--asked-file", "../words", own}, merges: 1, setup: func(f *movedMergeGatesFix) {
			unlisted(f)
			f.set("origin", `{"nameWithOwner":"`+movedMergeGatesOwn+`"}`, "files", movedMergeGatesFiles("cmd/swarm/x.go"))
			f.write("proj/.swarm/events.tsv", "2026-12-05T00:00:00Z\tmerge\t"+own+"\t-\tbase-merged "+movedMergeGatesHead+" from "+movedMergeGatesTip+"\n")
		}, events: "merge " + own + " base-merged " + movedMergeGatesHead + " from " + movedMergeGatesTip + "|merge " + own + " " + movedMergeAskedUnlisted + own +
			movedMergeAskedLifted + "merge " + own + " ok <words>|main-ci " + own + " ok",
			after: func(f *movedMergeGatesFix, out string) {
				unreconciled(f, out)
				if strings.Contains(out, "worktree") || strings.Contains(out, "costs") || !strings.Contains(out, "note: "+own+" is in no story") {
					f.t.Errorf("merge speaks of a worktree or costs, or prints no minor note:\n%s", out)
				}
			}},
		{name: "c: no story lists the PR, merged elsewhere", setup: func(f *movedMergeGatesFix) {
			unlisted(f)
			f.set("mq", `{"data":{"repository":{"mergeQueue":{"id":"MQ_1"}}}}`)
			onCall("mergeQueue(branch", "state", "MERGED")(f)
		}, events: movedMergeAskedPR + movedMergeAskedUnlisted + pr + movedMergeAskedLifted + movedMergeAskedPR + "merged elsewhere <words>", after: unreconciled},
		{name: "d: a lifted hold, then a red head", code: 1, setup: func(f *movedMergeGatesFix) {
			f.fresh("costs: money")
			f.set(movedMergeGatesHead+".checks", movedMergeGatesCheck("test", "completed", `"failure"`))
		}, events: movedMergeAskedMoney + movedMergeAskedS + "the head 1111111 is not green: test (failure) u <words>"},
		{name: "e: from a conductor's pane", setup: panes, pane: "w:c", code: 1, early: true,
			events: movedMergeAskedPR + "pane w:c is a conductor's, and --asked-file merges only from the lead's own pane <words>"},
		{name: "e: from review-s's pane", setup: panes, pane: "w:r", code: 1, early: true,
			events: movedMergeAskedPR + "review-s merges only story s's PR, never with --asked-file <words>"},
		{name: "e: from the lead's own pane", setup: panes, pane: "w:lead", merges: 1, events: movedMergeAskedDone},
		{name: "e: from a conductor's pane, with no words", setup: panes, pane: "w:c", args: []string{pr}, merges: 1, events: movedMergeGatesDone},
		{name: "f: a PR that changes plugin.json", setup: func(f *movedMergeGatesFix) { f.changes(".claude-plugin/plugin.json") }, code: 1,
			events: movedMergeAskedS + "--asked-file: " + pr + " changes .claude-plugin/plugin.json; a version bump merges with swarm.sh merge --release <words>"},
		{name: "f: a story's PR whose diff changes a costs: line", setup: func(f *movedMergeGatesFix) { f.set("diff", mergeReadsTestCostsDiff) }, code: 1,
			events: movedMergeAskedS + costs + "m.md; the user merges it hold=money <words>"},
		{name: "g: a PR that deletes its own story file", setup: deletes(), merges: 1, events: movedMergeAskedMoney + movedMergeAskedDone},
		{name: "g: a file at that path, the board in another repo", setup: deletes("origin", `{"nameWithOwner":"o/board"}`), code: 1,
			events: movedMergeAskedMoney + movedMergeAskedS + costs + "s.md; the user merges it hold=money <words>"},
		{name: "h: a story lists the PR as [<url>]", setup: func(f *movedMergeGatesFix) {
			f.story("s", "status: ready", "prs: ["+pr+"]")
			f.set("headref", "lead/fix")
		}, code: 1, events: movedMergeAskedPR + "--asked-file: story s lists " + pr + " on its prs: line, so it does not merge as unlisted <words>"},
		{name: "i: merge = human, the head moved", config: "merge = human", code: 1, setup: onCall(movedMergeGatesHead+"/check-runs", "head", movedMergeGatesLater),
			events: movedMergeAskedS + "the head of " + pr + " is 2222222, not 1111111, so no grant covers it: review the new head <words>"},
		{name: "i: merge = human, the base moved", config: "merge = human", code: 1, setup: onCall(movedMergeGatesHead+"/check-runs", "base", "dev"),
			events: movedMergeAskedS + "the base of " + pr + " is dev, not main, so no grant covers it: review it against dev <words>"},
		{name: "merge = human, each hold the words lift", config: "merge = human", merges: 1, setup: func(f *movedMergeGatesFix) {
			deletes()(f)
			f.changes("hooks/x.sh")
		}, events: movedMergeAskedS + "asked: s has no merge grant it could read under merge = human" + movedMergeAskedLifted +
			movedMergeAskedS + "asked: s changes hooks/x.sh, a protected path" + movedMergeAskedLifted + movedMergeAskedMoney + movedMergeAskedDone},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			c.run(t)
		})
	}
}
