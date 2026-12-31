package main

// moved_merge_run_test.go is one swarm.sh merge, hold or _base-merged asking the rules internal/merge,
// internal/hold and internal/eventreads hold: main read again under the lock, the looks from merge's waits, its
// claim on the PR, the reviewed head's carry, the requeue of a flake and what --admin would skip. A case goes red
// when the command stops asking.

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// movedMergeRunLock is the pid file of merge's lock on o/r's main.
const movedMergeRunLock = ".swarm/merge-o-r-main.lock/pid"

// movedMergeRunWaits is a merge that waits for a lock another merge holds when its PR comes to read state. It
// must end at a look, well inside its 60 s wait, with the other merge's lock left as it was.
func movedMergeRunWaits(name, state, says, event string) movedMergeBaseMerge {
	holder := strconv.Itoa(os.Getpid()) + "\n"
	var since time.Time
	return movedMergeBaseMerge{name: name, set: func(h *movedMergeBaseHub) {
		droppedCmdTestWrite(h.t, h.proj, movedMergeRunLock, holder)
		h.after["queue"] = func() { h.prs["7"].state, since = state, time.Now() } // the last read before the lock
	}, env: []string{mergeLockWaitVar + "=60"}, says: []string{says}, events: []string{event}, check: func(t *testing.T, h *movedMergeBaseHub) {
		if took := time.Since(since); took > 30*time.Second {
			t.Errorf("merge ended %s after its PR was %s, want at once", took, state)
		}
		if got := readyTellTestRead(filepath.Join(h.proj, movedMergeRunLock)); got != holder {
			t.Errorf("the other merge's lock holds %q, want %q", got, holder)
		}
	}}
}

// If merge did not read main again after its wait on the head it merged main into, it would merge over a red
// main. If its lock wait did not look at the PR, it would wait on for a PR that has merged or closed. If the
// rounds did not read the clock, a merge past its limit would go on. Each must also let go of its claim on the
// PR and of merge's lock, or the next merge waits for that one's pid to die. The rest hand a setting or a line
// of internal/merge's on: how old a lock with no pid may be, whose lock merge took over, and the bound and the
// pause of its reads as GitHub merges main in.
func TestMovedMergeRunDirect(t *testing.T) {
	h3, tip := movedMergeBaseH3, movedMergeBaseTip
	limit := movedMergeBaseStops("the whole wait's limit passes in the wait on the new head's CI", func(h *movedMergeBaseHub) {
		h.answers["checks."+h3+".1"] = movedMergeBaseRuns(movedMergeBasePending) // green at the next poll, past the limit
	}, "timed out", movedMergeBaseIsNow, "merge: timed out: this run has waited on "+movedMergeBaseURL+" for ",
		"past merge's limit of 3s on the whole wait; nothing was merged: run this swarm.sh merge again")
	limit.env = []string{mergeWaiterLimitVar + "=3", mergePollVar + "=4"}
	lock := func(pid string) func(h *movedMergeBaseHub) {
		return func(h *movedMergeBaseHub) { droppedCmdTestWrite(h.t, h.proj, movedMergeRunLock, pid) }
	}
	// main has moved, and GitHub does not merge it into the PR.
	unmerged := func(hang string) func(h *movedMergeBaseHub) {
		return func(h *movedMergeBaseHub) {
			h.moved()
			delete(h.answers, "update-head."+movedMergeBaseH1)
			h.hang = hang
		}
	}
	const why = "the base main moved past 1111111's CI (1 commits it lacks)"
	for _, tc := range []movedMergeBaseMerge{
		{name: "a merge", set: func(*movedMergeBaseHub) {}, merges: movedMergeBaseH1, events: []string{"ok"}},
		movedMergeBaseStops("main goes red in the wait on the new head's CI", func(h *movedMergeBaseHub) {
			h.after["checks."+h3] = func() { h.answers["checks."+tip] = movedMergeBaseRuns(movedMergeBaseRed) }
		}, "main is red at 7777777", "merge: main is red at 7777777: test (failure)"),
		movedMergeRunWaits("the PR merges elsewhere while merge waits for the lock", "MERGED", "already merged: "+movedMergeBaseURL+
			" merged while this run waited, by another swarm.sh merge or by hand; this run merged nothing", movedMergeBaseElsewhere),
		movedMergeRunWaits("the PR closes while merge waits for the lock", "CLOSED", "merge: "+movedMergeBaseURL+
			" is CLOSED, not open: it closed while this run waited; nothing was merged", movedMergeBaseURL+" is CLOSED"),
		limit,
		{name: "a new lock with no pid is waited on", set: lock(""), env: []string{mergeLockWaitVar + "=1", mergeLockPidless + "=3600"},
			says:   []string{"(pid not yet written) for 1s; nothing was merged"},
			events: []string{"another swarm.sh merge into main of o/r has held"}, check: func(t *testing.T, h *movedMergeBaseHub) {
				if _, err := os.Stat(filepath.Join(h.proj, movedMergeRunLock)); err != nil {
					t.Errorf("the new lock is gone: %v", err)
				}
			}},
		{name: "a dead merge's lock is taken over", set: lock("99999999\n"), merges: movedMergeBaseH1, events: []string{"ok"},
			says: []string{"merge: took over ", "/.swarm/merge-o-r-main.lock, left by a merge that died (pid 99999999)\n"}},
		{name: "GitHub never answers the request to merge main in", set: unmerged("update." + movedMergeBaseH1), env: []string{mergeMovedWaitVar + "=3"},
			says: []string{"GitHub did not answer the request to merge it in within 3s"}, events: []string{why + ", and GitHub did not answer"}},
		{name: "GitHub takes the request and the head never moves", set: unmerged(""),
			says: []string{"its head was still 1111111 after 20 reads 0 s apart"}, events: []string{why + "; GitHub took the request"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			h := newMovedMergeBaseHub(t, movedMergeBaseRoot(t))
			tc.set(h)
			claim, claimed, then := filepath.Join(h.proj, mergeWaiterDir, "o/r/7"), false, h.after["queue"]
			h.after["queue"] = func() {
				claimed = strings.HasSuffix(readyTellTestRead(claim), " merge "+movedMergeBaseURL+"\n")
				if then != nil {
					then()
				}
			}
			tc.run(t, h)
			if _, err := os.Stat(claim); !claimed || !errors.Is(err, fs.ErrNotExist) {
				t.Errorf("PR 7 claimed while merge ran: %v, then its claim reads %v; want it claimed, then gone", claimed, err)
			}
			if locks, _ := filepath.Glob(h.proj + "/.swarm/merge-*.lock"); tc.check == nil && len(locks) != 0 { // a check looks at another merge's
				t.Errorf("merge left the locks %q", locks)
			}
		})
	}
}

// merge --head <reviewed> on a head that merges main in through a conflict: the review carries when the PR's
// own diff is as it was, and a merge that adds a file of its own is refused, naming it. If merge did not ask,
// every such head would go back to review, or be merged unread.
func TestMovedMergeRunReviewCarries(t *testing.T) {
	t.Parallel()
	f := movedMergeGatesNew(t)
	w, bare := f.root+"/w", f.root+"/o/r.git"
	f.git(f.root, "init", "-q", "--bare", "-b", "main", bare)
	f.git(f.root, "init", "-q", "-b", "main", w)
	f.commitFiles("w", "d1/a", "a\n")
	f.git(w, "branch", "keeps")
	f.git(w, "branch", "adds")
	f.git(w, "mv", "d1", "d2")
	f.commitFiles("w")
	f.git(w, "push", "-q", bare, "main")
	f.git(f.root, "clone", "-q", bare, f.root+"/r")
	// merges has branch add d1/new, then merge main, which moved d1 to d2: git stops there and suggests d2/new.
	// The merge keeps d1/new, and adds files.
	merges := func(branch string, files ...string) (reviewed, head string) {
		f.git(w, "checkout", "-q", branch)
		reviewed = f.commitFiles("w", "d1/new", "n\n")
		f.conflict(w)
		if err := os.Remove(w + "/d2/new"); err != nil {
			t.Fatal(err)
		}
		head = f.commitFiles("w", append([]string{"d1/new", "n\n"}, files...)...)
		f.fresh()
		f.prHead("w", bare, head)
		return reviewed, head
	}
	reviewed, head := merges("keeps")
	out := f.merged("--head", reviewed, movedMergeGatesURL)
	if want := "review carried: " + reviewed[:7] + " -> " + head[:7] + " (base merged only)\n"; !strings.Contains(out, want) || strings.Contains(out, "accepted:") {
		t.Errorf("merge does not say %q alone:\n%s", want, out)
	}
	if len(f.calls("pr merge ", "--match-head-commit "+head)) != 1 {
		t.Errorf("merged %q, want the new head %s", f.calls("pr merge "), head)
	}
	reviewed, _ = merges("adds", "extra", "e\n")
	if out := f.refused([]string{"--head", reviewed, movedMergeGatesURL}, "the PR's own diff is not the same: it now changes extra: review the new head"); strings.Contains(out, "review carried") {
		t.Errorf("a merge that adds a file carries the review:\n%s", out)
	}
	if refs := f.git(f.root+"/r", "for-each-ref", "refs/swarm"); refs != "" {
		t.Errorf("merge left the refs %q in the clone", refs)
	}
}

// movedMergeRunFlaky is the Go package the merge queue's run fails on.
const movedMergeRunFlaky = "example.com/m/flaky"

// movedMergeRunDropped has the queue drop the board-only PR 7 on movedMergeRunFlaky, and merge it when it is
// enqueued again. A gh in front of the world's answers what a requeue reads: the jobs' logs and run 900.
func movedMergeRunDropped(t *testing.T) *movedMergeAfterWorld {
	t.Helper()
	w := movedMergeAfterNew(t)
	if err := os.Rename(w.root+"/bin/gh", w.root+"/bin/gh-world"); err != nil {
		t.Fatal(err)
	}
	writeExecutable(t, w.root+"/bin/gh", "#!/bin/sh\nFX='"+w.fx+"'\n"+`case "$*" in
  "api --allow-escape-sequences "*/logs*) j="${3%/logs}"; cat "$FX/log.${j##*/}" ;;
  "api repos/o/r/actions/runs/900"*) cat "$FX/run-900" ;;
  *) exec "$0-world" "$@" ;;
esac
`)
	after := time.Now().Add(time.Minute).UTC().Format(time.RFC3339)
	w.queue(movedMergeAfterQueued, strings.Replace(movedMergeAfterAbsent, `"nodes":[]`, `"nodes":[{"reason":"failed_checks","createdAt":"`+after+`"}]`, 1),
		movedMergeAfterQueued, movedMergeAfterLanded)
	w.checks(movedMergeAfterGroup, movedMergeAfterRun("test-shard (3)", "failure", 900))
	w.put("log.5", "2026-12-09T06:24:14.9964726Z FAIL\t"+movedMergeRunFlaky+"\t136.0s")
	w.put("run-900", `{"event":"merge_group","head_branch":"gh-readonly-queue/main/pr-7-`+movedMergeAfterOid+`","head_sha":"`+movedMergeAfterGroup+`","path":".github/workflows/ci.yml"}`)
	// CI ran no test on the head of a board-only PR.
	w.checks(movedMergeAfterHead, strings.Replace(movedMergeAfterRun("test", "success", 1), "/job/5", "/job/6", 1))
	w.put("log.6", "2026-12-09T06:20:14.9964726Z board-only: true (every path is under docs/)")
	return w
}

// enqueues is how often merge put PR 7's head in the queue.
func (w *movedMergeAfterWorld) movedMergeRunEnqueues() int {
	return strings.Count(w.read("fx/gh.log"), "pr merge 7 --repo o/r --auto --match-head-commit "+movedMergeAfterHead+"\n")
}

// If merge did not give the requeue the board's paths, a board-only PR, whose head ran no test, would stay
// dropped for a flake it cannot have caused.
func TestMovedMergeRunRequeuesABoardPR(t *testing.T) {
	w := movedMergeRunDropped(t)
	w.has("merge's output", w.merge(0, nil), "requeued: #7 at 1111111, once: the merge queue's run failed only on "+movedMergeRunFlaky+
		", which #7 cannot have broken: it changes only the board's files")
	if got, want := w.events(), "merge s requeued (flake: "+movedMergeRunFlaky+")|merge s ok|"; !strings.HasPrefix(got, want) || w.movedMergeRunEnqueues() != 2 {
		t.Errorf("events.tsv holds %q, enqueued %d times; want %q first, and twice", got, w.movedMergeRunEnqueues(), want)
	}
	if locks, _ := filepath.Glob(w.proj + "/.swarm/merge-*.lock"); len(locks) != 0 {
		t.Errorf("merge left the locks %q", locks)
	}
}

// main goes red while the PR is queued, and the queue drops the PR on a flake. If merge did not read main
// again before the second enqueue, the queue would merge over the red.
func TestMovedMergeRunRequeueReadsMain(t *testing.T) {
	w := movedMergeRunDropped(t)
	w.put("on-checks", `[ "$sha" != `+movedMergeAfterGroup+` ] || echo '`+movedMergeAfterPage("check_runs", movedMergeAfterRun("lint", "failure", 8))+
		`' > "$FX/`+movedMergeAfterTip+`.checks"`)
	w.has("merge's output", w.merge(1, nil), "merge: main is red at 7777777: lint (failure)")
	if got := w.events(); !strings.Contains(got, "merge s main is red at 7777777: lint (failure)") || w.movedMergeRunEnqueues() != 1 {
		t.Errorf("events.tsv holds %q, enqueued %d times; want the red main, and once", got, w.movedMergeRunEnqueues())
	}
}

// Every row of events.tsv ends in a key=value tail. If swarm.sh hold did not read a story's last row, or read
// its tail as part of the outcome, it would hold a story whose PR was closed unmerged, which is the lead's.
func TestMovedMergeRunHoldReadsPastTheTail(t *testing.T) {
	t.Parallel()
	f := movedMergeGatesNew(t)
	f.story("reopened", "kind: code", "status: ready")
	f.story("reset", "kind: code", "status: ready")
	f.write("proj/.swarm/events.tsv", "2026-10-29T06:00:00Z\treset\treopened\twz:pz\tok (re-scoped) ~~ round=2 verdict=pass\n"+
		"2026-10-29T06:00:00Z\treconcile\treopened\twz:pz\tok (reopened) ~~ round=2 verdict=pass\n"+
		"2026-10-29T06:00:00Z\treset\treset\twz:pz\tok (re-scoped) ~~ round=2 verdict=pass\n")
	for _, tc := range []struct {
		slug, want string
		code, held int
	}{
		{"reopened", "swarm: hold: reopened's PR was closed unmerged; it is the lead's: list it in your report\n", 1, 0},
		{"reset", "logged: hold reset: touches x\n", 0, 1},
	} {
		code, out := f.run("hold", tc.slug, "touches x")
		if held := strings.Count(f.events(), "hold "+tc.slug+" ok (touches x)"); code != tc.code || out != tc.want || held != tc.held {
			t.Errorf("hold %s: exit %d, %q, %d hold lines; want %d, %q, %d", tc.slug, code, out, held, tc.code, tc.want, tc.held)
		}
	}
}

// With merge_admin = on merge refuses what it cannot read of the base's rules, and reads a base whose name holds
// a slash as one path segment. If a failed read passed for no rule, --admin would skip one merge never saw.
func TestMovedMergeRunAdminReads(t *testing.T) {
	t.Parallel()
	f := movedMergeGatesNew(t, "merge_admin = on")
	compare := "compare.main..." + movedMergeGatesHead // its first read is of the PR's files
	for _, tc := range []struct{ answers, says, reads []string }{
		{[]string{"branch.fail", "gh: HTTP 502"}, []string{"--admin may not merge 1111111 into main: ", "HTTP 502"}, []string{"repos/o/r/branches/main/protection"}},
		{[]string{compare, `{"files":[{"filename":"docs/stories/s.md","status":"modified"}]}`, compare + ".2.fail", "gh: HTTP 502", "rules", `[{"type":"required_status_checks","parameters":{"strict_required_status_checks_policy":true,"required_status_checks":[]}}]`},
			[]string{"--admin may not merge 1111111 into main: ", "HTTP 502"}, []string{"repos/o/r/compare/main..." + movedMergeGatesHead}},
		{[]string{"base", "release/1.x", "rules", `[{"type":"workflows"}]`}, []string{"--admin may not merge 1111111 into release/1.x: ruleset rule workflows, which --admin would skip"},
			[]string{"repos/o/r/rules/branches/release%2F1.x?", "repos/o/r/branches/release%2F1.x/protection"}},
	} {
		f.fresh()
		f.set(tc.answers...)
		f.refused([]string{movedMergeGatesURL}, tc.says...)
		for _, path := range tc.reads {
			if len(f.calls(path)) == 0 {
				t.Errorf("with %q merge did not read %s", tc.answers, path)
			}
		}
	}
}

// _base-merged says by its exit alone whether a head is GitHub's merge of the base into the story's PR, any
// story's for an empty slug. If it dropped an argument or its answer, a head made elsewhere would pass for one.
func TestMovedMergeRunBaseMergedEntry(t *testing.T) {
	for _, tc := range []struct {
		slug, sha string
		code      int
	}{{"s", "aaa", 0}, {"", "aaa", 0}, {"t", "aaa", 1}, {"s", "bbb", 1}} {
		if code, out, errs := baseReadsRun(t, redScanBaseMerged, baseReadsEvents, tc.slug, tc.sha); code != tc.code || out+errs != "" {
			t.Errorf("_base-merged %q %s: exit %d, %q; want %d and nothing said", tc.slug, tc.sha, code, out+errs, tc.code)
		}
	}
}
