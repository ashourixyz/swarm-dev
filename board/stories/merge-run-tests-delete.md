---
kind: code
status: ready
epic: bash-tests-delete
port: true
risk: high
depends_on: []
touches: [tests/merge_base_update_test.sh, tests/merge_waiter_test.sh, tests/merge_lock_test.sh, tests/merge_requeue_test.sh, tests/merge_admin_test.sh, tests/review_head_test.sh, tests/events_tail_merge_test.sh, cmd/swarm/moved_merge_run_test.go, internal/merge/rules_test.go:TestBaseRulesReadsAsPython, internal/fixmain/reds_test.go:TestRedsRecord and its case names, internal/fixmain/testdata/reds/recorded.json:first case name]
estimate_lines: 285
---

# The bash tests of one merge run are gone

**Scope:**

- Delete the seven bash tests named below (873 lines). Go tests hold their rules, but some only over a stand-in: nothing shows that the merge command asks them. Write the cases under **Write** first. Names and line numbers are of main with #3162 and #3172 in it (3be885115). If a line moved, find the test by its name. Make every break in a copy of the worktree without `.git`.
- **Write** in a new cmd/swarm/moved_merge_run_test.go, each test named TestMovedMergeRun… (a moved_ file takes no other name), with t.Parallel where its harness lets it. Use the harnesses as they are; what a case needs beyond them goes in this file.
- (1) From merge_base_update_test.sh: main goes red while merge waits on the new head's CI. Merge exits 1, names the red check and makes no `pr merge` call. Harness: newMovedMergeBaseHub (cmd/swarm/moved_merge_base_merge_test.go:89), with an `after` entry on the new head's checks read that makes movedMergeBaseTip's checks red. Break: RedBase in direct (cmd/swarm/merge_branch.go:119) returns "".
- (2) From merge_waiter_test.sh, on the same hub with the lock held as movedMergeBaseWaits (cmd/swarm/moved_merge_base_merge_test.go:659) holds it: the PR is merged elsewhere while this merge waits for the lock, and it ends at once, says already merged and merges nothing; the PR is closed elsewhere, and it refuses at once. Break: Look in take (cmd/swarm/merge_branch.go:128) returns "".
- (3) From merge_waiter_test.sh: a merge that ends, merged or refused, leaves no claim under .swarm/merge-waiters/. Break: releaseClaim (cmd/swarm/merge.go:239) does nothing.
- (4) From merge_waiter_test.sh: SWARM_MERGE_WAIT_LIMIT passes during the CI wait that follows a base merge, and merge refuses before `pr merge`. Break: Clock in roundSteps (cmd/swarm/merge_branch.go:184) returns "".
- (5) From review_head_test.sh: `merge --head <reviewed>` on a new head that only merged the base in merges it and prints `review carried: <old> -> <new> (base merged only)`; a new head whose merge also adds a file is refused, and the refusal says `it now changes <file>`. Harness: real git through movedMergeGatesNew (cmd/swarm/moved_merge_gates_test.go:77), commitFiles and prHead, as TestMovedMergeGatesDroppedLines (cmd/swarm/moved_merge_gates_test.go:999) uses them. Break: mergesOnly (cmd/swarm/merge_front.go:196) answers not carried, with no reason.
- (6) From merge_requeue_test.sh, over movedMergeAfterNew (cmd/swarm/moved_merge_after_test.go:131) and its queue() (:514): a board-only PR that the queue drops on a flaky test is enqueued twice and merges, logged `requeued (flake: …)` then `ok`. The world's default files are board-only. Its gh answers no job log (`api --allow-escape-sequences repos/o/r/actions/jobs/<id>/logs`) and no `actions/runs/900`: put a gh that does in front of it, as tests/merge_requeue_test.sh:25-42 does. Break: BoardPaths in queueSteps (cmd/swarm/merge_branch.go:89) returns "".
- (7) From merge_requeue_test.sh:77-89, on the same set-up: main goes red while the PR is queued, the queue drops it, and merge refuses, names the red check and has enqueued it once. The world sources `on-checks` at each check-runs read, so it can turn main red then. Break: RedBase in queueSteps (cmd/swarm/merge_branch.go:62) returns "". This is the one test left that keeps the queue from merging over a red main.
- (8) From events_tail_merge_test.sh: `swarm.sh hold <slug> <why>` refuses a ready story whose last events.tsv row is reconcile's `ok (reopened)` with a ` ~~ k=v` tail, and holds one whose last row is another. TestConductorHold (internal/hold/hold_test.go:130) uses an untailed row and a stand-in reader. Break: LastEvent (cmd/swarm/hold.go:87) answers "".
- **Write** elsewhere:
- (9) From merge_admin_test.sh: rows `creation` and `non_fast_forward` in TestBaseRulesReadsAsPython (internal/merge/rules_test.go:69): --admin may pass a ruleset that holds them. Break: take each out of adminRules (internal/merge/rules.go:33).
- **Go has it.** One row for each rule, with the Go test that holds it:
- merge_base_update_test.sh: update-branch is pinned to the head merge read, and the new head's CI is waited for: TestMovedMergeBaseMerge (cmd/swarm/moved_merge_base_merge_test.go:833).
- merge_base_update_test.sh: the `base-merged` then `ok` events, and a PR in another repo: TestMovedMergeBaseMerge.
- merge_base_update_test.sh: a head that moves late or never, a hang, a 422 conflict, a stale or unreadable head: TestBaseUpdateIsBashs (internal/merge/baseupdate_test.go:117).
- merge_base_update_test.sh: a new head is taken only when GitHub made it (committer, parents, base tip, compare, files): TestNewHeadCheckIsBashs (internal/merge/basecheck_test.go:100).
- merge_base_update_test.sh: a file the merge does not take whole: TestMergedListsWhatTheMergeDoesNotTakeWhole (internal/merge/behind_test.go:196).
- merge_waiter_test.sh: a PR merged or closed elsewhere ends the lock wait, with (2): TestMergeLockEndsOnALookWhileItWaits (internal/merge/lock_test.go:362), TestWaiterCheckEndsOnAMergedPR (internal/merge/waiter_ends_test.go:71), TestWaiterCheckEndsOnAClosedPR (internal/merge/waiter_ends_test.go:84), TestBasePRNowReadsThePR (internal/merge/baseci_test.go:98).
- merge_waiter_test.sh: the wait limit ends it, with (4): TestWaiterCheckEndsPastTheLimit (internal/merge/waiter_ends_test.go:94). In the merge queue it stops the PR first: TestQueueEnqueueWaitsForTheStop (internal/merge/enqueue_test.go:410).
- merge_waiter_test.sh: a second merge of one PR refuses at once and names the first: TestWaiterClaimASecondMergeEndsAtOnceNamingTheFirst (internal/merge/waiter_ends_test.go:132).
- merge_waiter_test.sh: a merge frees only its own claim: TestWaiterReleaseRemovesOnlyItsOwn (internal/merge/waiter_ends_test.go:219).
- merge_lock_test.sh: a live holder is waited for, then refused with its pid: TestMergeLockRefusesALiveLockPastTheWait (internal/merge/lock_test.go:282).
- merge_lock_test.sh: a dead holder's lock is taken over: TestMergeLockTakesOverADeadPid (internal/merge/lock_test.go:203).
- merge_lock_test.sh: a lock with no pid goes by its age: TestMergeLockPidlessByAge (internal/merge/lock_test.go:220).
- merge_lock_test.sh: an old .clear goes: TestMergeLockRemovesAnOldClear (internal/merge/lock_test.go:256).
- merge_lock_test.sh: a refusal after the lock is taken frees it: TestDirectMatchesTheBash (internal/merge/direct_test.go:209).
- merge_requeue_test.sh: a flake on a file the PR does not touch is requeued once, with (6): TestQueueEnqueueAsBashRunsIt (internal/merge/enqueue_test.go:263) (flake), TestRequeueSaysFlake (internal/merge/requeue_test.go:180).
- merge_requeue_test.sh: a second drop, or a drop that is no flake, stops: TestQueueEnqueueAsBashRunsIt (flake-twice, flake-no), TestRequeueSaysNo (internal/merge/requeue_test.go:205), TestMovedMergeAfterTheQueueDropsIt (cmd/swarm/moved_merge_after_test.go:554).
- merge_admin_test.sh: --admin is on the pinned merge when merge_admin is on: TestMovedMergeAfterAdminReadsTheRules (cmd/swarm/moved_merge_after_test.go:639).
- merge_admin_test.sh: --admin is absent when it is off: TestMovedMergeBaseNextPR (cmd/swarm/moved_merge_base_merge_test.go:909), by its whole-line match. Its break is Admin fixed to true (cmd/swarm/merge_branch.go:122). TestMovedMergeGatesGraphQLMovedBase (cmd/swarm/moved_merge_gates_test.go:1723) counts calls by substring and stays green on it.
- merge_admin_test.sh: a required check that is absent or from another app: TestChecksJudgesAsPython (internal/merge/reads_test.go:179).
- merge_admin_test.sh: a strict base the PR is behind: TestAdminBehindByAsPython (internal/merge/fixed_test.go:266).
- merge_admin_test.sh: the rules --admin would skip, with (9): TestBaseRulesReadsAsPython. A base with a slash: TestPathSegmentQuotesAsPython (internal/merge/rules_test.go:167).
- merge_admin_test.sh: a red head, a money story and a moved head still refuse: TestRunOrder (internal/merge/run_test.go:257).
- review_head_test.sh: which merges carry a review and which do not, and no ref is left behind: TestMergesOnlyCarry (internal/merge/mergesonly_test.go:157), TestCarryReview (internal/merge/carry_test.go:79).
- review_head_test.sh: the words of both answers, with (5): TestRouteAsBash (internal/merge/route_test.go:455) (a carried pin, a refused pin).
- events_tail_merge_test.sh: base_merged_from and base_merged past a tail: TestBaseReadsEntries (cmd/swarm/base_reads_test.go:38), TestRecorded (internal/eventreads/eventreads_test.go:27).
- events_tail_merge_test.sh: red mains and their keys: TestFixReadsPrintTheLog (cmd/swarm/fix_reads_test.go:45), TestFixReadsText (cmd/swarm/fix_reads_test.go:96).
- events_tail_merge_test.sh: stacked parents: TestParentsWants (internal/stacked/parents_test.go:94), TestStackedParentsModes (cmd/swarm/stacked_parents_test.go:51).
- events_tail_merge_test.sh: the cut of the tail itself: TestReaderRows (internal/eventsoutcome/scan_test.go:354).
- **Also:** internal/fixmain/reds_test.go still has a recorder (TestRedsRecord (internal/fixmain/reds_test.go:135), its flag, redsTestDriver, redsTestInline and what only they use) that reads events_tail_merge_test.sh and a bin/lib/merge.sh main no longer has. Delete it, and rename the case `events_tail_merge_test.sh's events` there and in internal/fixmain/testdata/reds/recorded.json to `the tailed events`. The recorded answers do not change.
- Leave these comments, which other open plans edit: internal/merge/mergesonly_test.go:16, cmd/swarm/stacked_parents_test.go:6, and those in tests/merge_fixture.sh and tests/merge_test.sh.

**Done when:**
- `git ls-files tests/merge_base_update_test.sh tests/merge_waiter_test.sh tests/merge_lock_test.sh tests/merge_requeue_test.sh tests/merge_admin_test.sh tests/review_head_test.sh tests/events_tail_merge_test.sh` prints nothing, and `git grep -nE '(^|[^a-z_])(merge_base_update|merge_waiter|merge_lock|merge_requeue|merge_admin|review_head|events_tail_merge)_test\.sh' -- . ':!board' ':!docs/port-leftovers' ':!scripts/test-map.tsv' ':!tests/dropped_holds_cases'` prints only lines in the files the scope says to leave (internal/merge/mergesonly_test.go, cmd/swarm/stacked_parents_test.go, tests/merge_fixture.sh, tests/merge_test.sh) or in a bash test another story of this epic deletes.
- The PR has a table for each deleted file with one row for each rule or case it checks: the Go test and case that holds it, or the reason its subject is gone. Checks that one Go case holds share a row (a row for each `ok` line would pass GitHub's 65,536 characters). A check in no row, or one no named test holds, fails this: write it in Go, or keep the file and say so.
- Each case under **Write** has, for each break the scope gives it, two FAIL lines in the PR: the bash file's, run in the copy before the file goes, and the new Go test's. Where the scope says the bash never checked it, the Go FAIL line alone.
- Each row under **Go has it** has one break of its rule in the PR and the FAIL line it gives in a test the row names. Where the bash ran a swarm.sh command and the row's tests are all outside cmd/swarm, it also has the FAIL line of a cmd/swarm test once the command's call of that rule is cut (rows behind one call share that break; an entry the scope says nothing calls needs none). A break the bash catches and no Go test does is a case to write here. If such cases take the new Go past 300 lines, stop and tell the lead, who splits the story.
- `gofmt -l .` prints nothing, and go vet, errcheck, `make check`, go test over each changed package and `scripts/select-tests.sh --run` pass. No product code changes.
- The PR body gives each new test's own seconds (`go test -v`), and the times of the go-checks-shard and go-checks-main jobs on this PR's head beside main's last run. No package's tests pass 5 min in one of them. If the new tests would take one past it, stop and say so: the lead adds a shard to .github/workflows/go.yml.
