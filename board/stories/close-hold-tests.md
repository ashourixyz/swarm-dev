---
kind: code
status: ready
epic: bash-tests-lead
port: true
depends_on: []
touches: [tests/backlog_test.sh, tests/close_exact_tab_test.sh, tests/conductor_close_test.sh, tests/escalated_block_test.sh, tests/hold_test.sh, tests/lead_hold_test.sh, tests/step_lock_mixed_test.sh, internal/unblock/unblock_test.go:ClashParent and startable, internal/story/build_test.go:stacked worktree head, internal/closepanes/testdata/panes/story-shared-cut/run, internal/closepanes/testdata/panes/story-shared-cut/want, internal/closepanes/panes_test.go:TestPanesRecorded, internal/closepanes/tabs_test.go:agent that starts late, internal/closeagent/keep_test.go:the comment on conductor_close_test.sh, cmd/swarm/hold_test.go, cmd/swarm/step_up_test.go:cut name and by-hand lock, cmd/swarm/moved_conductor_close_test.go, cmd/swarm/close_test.go:unwritable block and real lead hold, cmd/swarm/restart_test.go:held step lock]
estimate_lines: 335
---

# Closing, holding and unblocking are checked in Go, and seven bash tests are gone

**Scope:**

Delete these bash tests and put a Go test in place for each case no Go test has.

## tests/backlog_test.sh (396 lines)
Covered by Go:
- unblock --startable refusals, running excluded, stacked on open parent, closed-unmerged, gone epic, scopes -> TestUnblockArgs (cmd/swarm/unblock_test.go:63), TestUnblockStartedElsewhere (cmd/swarm/unblock_test.go:301), TestUnblock (internal/unblock/unblock_test.go:237)
- epic depends_on wait; split parent -> TestGraphRecorded (internal/graph/graph_test.go:198), TestGraphNamedCases (internal/graph/graph_test.go:241)
- conduct --backlog refusals; names; parent label -> TestStart (internal/conduct/start_test.go:271), TestStartBacklogCut (internal/conduct/start_test.go:292)
- brief wording under merge human/agent, startable rule, max_load, held-ready -> TestConductBriefRecorded (internal/brief/conduct_test.go:102), TestConductMergeRecorded (internal/brief/conduct_merge_test.go:55)
- next waits on backlog conductor, names and collects report -> internal/next/front_test.go; internal/next/testdata/step/expected.tsv; internal/conduct/start_test.go
- story --strict clash between backlog stories -> TestOverlapComparesWholeParts (internal/touchesrows/clash_test.go:39), TestOverlapCheckStrict (internal/touchesrows/overlap_test.go:73)
- stacked start brief Merge after, stacked_on; started-elsewhere refusal -> TestStartMatchesTheBash (internal/stack/stack_test.go:185), TestBuildRefusals (internal/story/build_test.go:302)
- reused slug cases and force-push line -> TestWhyAndClear (internal/oldbuild/oldbuild_test.go:125), TestBuildBriefs (internal/story/build_test.go:381)
- max_load hold -> TestHold (internal/loadhold/loadhold_test.go:61)
Left, to write in Go:
- internal/unblock/unblock_test.go, ClashParent (internal/unblock/unblock.go): two open PRs that clash, a running build with no PR yet, and one open PR beside a build in another repo each start plain, not stacked.
- Same file, with a repo that records its calls: `--startable` never fetches.
- internal/story/build_test.go, over a real git repo: a strict stacked start makes the worktree at origin/story/<parent>'s head.

## tests/close_exact_tab_test.sh (233 lines)
Covered by Go:
- cut name shared by two names refused, nothing closed -> TestCut (internal/closeagent/cut_test.go:23), TestPanesRecorded (internal/closepanes/panes_test.go:282), TestCloseRefusedCutNameDies (cmd/swarm/close_test.go:401)
- full name that is another's cut is itself -> TestCut (internal/closeagent/cut_test.go:23)
- long name with nothing live closes by own record -> TestPanesRecorded (internal/closepanes/panes_test.go:282)
- conductor tabs by brief, cut with one/two briefs -> TestPanesRecorded (internal/closepanes/panes_test.go:282), TestPanesConductRoles (internal/closepanes/panes_test.go:287), TestMovedCloseConductor (cmd/swarm/moved_close_test.go:458)
- working agent in tab keeps it -> TestCloseTabLiveReasons (internal/closepanes/tabs_test.go:233)
- close with ladder on refused: nothing counted -> TestCloseLadderPartwayAndBusyDie (cmd/swarm/close_test.go:424), TestCloseKeepsABuildWithAnOpenPR (cmd/swarm/close_test.go:231)
Left, to write in Go:
- internal/closepanes/testdata/panes/story-shared-cut (new), a case like epic-shared-cut: closing one of two names that share their first 32 characters never takes the other's record when herdr lists the cut name on the other's pane (refused).
- internal/closepanes/tabs_test.go, beside TestCloseTabLiveReasons: an agent that starts between the read of the tab and its close keeps the tab.
- cmd/swarm/step_up_test.go: a step-up of a story whose cut name herdr lists live closes nothing, drops the .step-up marker and says its builder pane was not closed, so nothing was stepped up.

## tests/conductor_close_test.sh (268 lines)
Covered by Go:
- working/waiting/unknown/gone-session/no-list refusals -> TestBusy (internal/closeagent/keep_test.go:247)
- Finish PR open or unreadable refuses; merge=human never asks gh -> TestBusyFinish (internal/closeagent/keep_test.go:313), TestCloseWireOrigin (cmd/swarm/close_test.go:516)
- idle conductor closes, list read once -> TestCloseConductorReadsThePanesOnce (cmd/swarm/close_test.go:357)
- waiter closes conduct-e once idle after merge exit; left open past limit; long name; review-s; pid file -> TestWaitConductorCollected (internal/idleclose/idleclose_test.go:374), TestWaitHerdrListUnreadable (internal/idleclose/idleclose_test.go:334), TestWaitConductorHerdrName (internal/idleclose/idleclose_test.go:355), TestWaitClosesReviewPane (internal/idleclose/idleclose_test.go:233), TestWaitPidFile (internal/idleclose/idleclose_test.go:472)
- archive failure does not stop the waiter start -> internal/reconcile build_test.go:112; internal/sessionarchive archive_test.go:176
Left, to write in Go:
- cmd/swarm/moved_conductor_close_test.go (new, whole program), on movedMergeAfterWorld (cmd/swarm/moved_merge_after_test.go:131): a kill of the pid in .swarm/closing/conduct-e.pid ends the waiter whole.
- Same file: `merge --board` of the Finish PR from conduct-e's own pane starts a waiter that closes nothing while the merge runs, and the lead's `close conduct-e` is refused while that PR is open.

## tests/escalated_block_test.sh (107 lines)
Covered by Go:
- close paused/impossible writes block to .swarm/escalated/<slug>, kind: lead in board state, story file untouched -> TestBlock (internal/leadblock/block_test.go:59)
- held block text offers reset/drop -> moved_close_test.go:1103 blockHas '- Lift the hold: run `swarm.sh reset s <reason>`' and '- Or drop it'
- next names escalated/held/impossible from block -> internal/next/step_test.go ImpossibleBlock/IsEscalated rows; internal/boardstate/story_test.go:143 ImpossibleBlock reading .swarm/escalated; internal/next/holds_test.go:170
- reset deletes .swarm/escalated/<slug> -> internal/reset/reset_test.go:56 (os.Stat after reset)
- unwritable block dir: Escalate/Held/Block return error naming dir, nothing recorded -> TestEscalateBlockFails (internal/leadblock/escalate_test.go:104), TestHeldBlockFails (internal/leadblock/held_test.go:61)
Left, to write in Go:
- cmd/swarm/close_test.go, on closeTestSetup (:79), whose HeldStory and BackToReady are the real ones: with a file where .swarm/escalated/ should be, `close s paused` on a failed build exits 1 naming that folder, clears nothing and leaves the story's board state as it was. Leave internal/closeagent/close_test.go alone: delete-dead-go-funcs (#3162) changes it.

## tests/hold_test.sh (57 lines)
Covered by Go:
- hold on ready story logs one ok line; missing/blocked/blank-why/closed-unmerged fail and log nothing -> TestConductorHold (internal/hold/hold_test.go:130), TestConductorHoldUnreadableLog (internal/hold/hold_test.go:163)
- conductor brief tells it to hold each startable story it does not start -> internal/brief conduct_merge goldens
Left, to write in Go:
- cmd/swarm/hold_test.go (new), one table over holdPublicCmd (cmd/swarm/hold.go:50), which no test calls: the conductor's form logs `ok (<why>)`, and a refusal exits 1 and logs nothing.

## tests/lead_hold_test.sh (104 lines)
Covered by Go:
- unblock --startable skips a lead-held story, a later conductor hold does not lift it, release makes it startable again -> TestLeads (internal/hold/hold_test.go:33), TestUnblock (internal/unblock/unblock_test.go:237)
- next lists 'lead-hold: <slug> (<why>): ...' and drops it after release -> TestLine (internal/hold/hold_test.go:70), TestWorkLeftLeadHold (internal/next/holds_test.go:349)
- by-hand step-up of a held story is refused -> internal/stepup/story_test.go (case 'lead-hold', story.go:129)
- closing a held story's builder with escalate_ladder counts no attempt, logs no idle-no-pr, starts no rung, prints paused: -> the rule: TestCloseLeadHold (internal/closeagent/close_test.go:391); closeWire.held is left, below
Left, to write in Go:
- cmd/swarm/close_test.go: with a real `hold` line of the lead's in events.tsv, the close of s's failed build prints paused: with the hold's why, runs no step-up and counts no attempt (closeWire.held, cmd/swarm/close.go:312, which no Go test runs).
- cmd/swarm/hold_test.go, the same table: --lead logs `lead (<why>)`, --release logs `released`; a bad slug or a blank why exits 3 and a release of a story not held exits 4, with nothing logged.

## tests/step_lock_mixed_test.sh (151 lines)
Covered by Go:
- all four commands use .swarm/locks/step-up-<slug> -> TestLockDir (internal/ladder/ladder_test.go:54)
- restart refused while lock held -> the rule: TestRestart (internal/restart/restart_test.go:60), whose lock is a bool; the real lock is left, below
- step-up --resume refused -> TestResumeLockHeld (internal/stepup/resume_test.go:93)
- _ladder-step exits 5 on held lock; takes over a dead holder -> TestLadderStepTakesTheLockOnce (internal/stepup/ladder_test.go:118)
- _top-rung-hold refused, lock freed -> internal/leadblock toprung_test.go:174-188
- dead pid taken over, empty pid file refused, freed after -> TestTakePidTakesOverOnlyALockWhosePidHasGone (internal/dirlock/pidlock_test.go:63), TestTakePidTakesAFreeLockAndWritesThePidGiven (internal/dirlock/pidlock_test.go:46)
Left, to write in Go:
- cmd/swarm/restart_test.go: the Lock that restartWire.deps gives (cmd/swarm/restart.go:169) refuses while .swarm/locks/step-up-<slug>/pid names a live process, takes the lock once it is gone, and Unlock removes it.
- cmd/swarm/step_up_test.go: a by-hand `step-up s1 no-pr` with no --resume takes no lock, so it runs while .swarm/locks/step-up-s1 is held.

## Also
- The comment at internal/closeagent/keep_test.go:245 names conductor_close_test.sh: fix it.
- Keep tests/merge_fixture.sh: other tests load it.

Rules for every case. Delete the covered cases, never rewrite them. Before you delete one, break the rule and see the Go test named here go red; one break may serve every case that test holds. A test outside cmd/swarm runs its rule over stand-ins, so also break the line of cmd/swarm that hands the rule its input and run that command's cmd/swarm tests: if they all stay green, the case is left, so add a short in-process case for that line beside them. Standard library only (go.yml keeps go.sum empty, so no testify). Extend the named test's table where it has one. Write a stub program with writeExecutable, which holds ForkLock. In cmd/swarm a test in a moved_*_test.go file starts with TestMoved and no other test does; TestMoved tests run on Linux on each PR and in the queue, and on macOS on main only; the others run on macOS in the queue too. A bug a move turns up is filed on its own, not fixed here. Leave scripts/test-map.tsv as it is: test selection skips a listed test that is gone. Leave docs/port-leftovers/ and comments in other bash tests as they are.

**Done when:**
- `git ls-files -- tests/backlog_test.sh tests/close_exact_tab_test.sh tests/conductor_close_test.sh tests/escalated_block_test.sh tests/hold_test.sh tests/lead_hold_test.sh tests/step_lock_mixed_test.sh` prints nothing, and `git grep -nE '(^|[^a-z_])(backlog|close_exact_tab|conductor_close|escalated_block|hold|lead_hold|step_lock_mixed)_test[.]sh' -- ':!board' ':!docs/port-leftovers' ':!scripts/test-map.tsv'` prints only comments in bash files that stay.
- Each case under 'Left' has its Go test at the place the scope names, and the PR has a row for each: the break in the product, the bash test's FAIL line and the Go test's FAIL line under it, made in a worktree copy without .git. The breaks: stack on a parent with no PR; fetch in --startable; match a pane by its cut name alone; close a tab from the first read; let BackToReady run after a failed HeldStory; make closeWire.held always say no hold; give restart another story's lock; log a refused hold; take the lock without --resume; detach the waiter's child from its pid; drop the Finish PR check in close.
- The PR has a table of the covered cases: each row names the Go test, a break and that test's FAIL line. One break may serve every case the test holds. For a rule whose named test is outside cmd/swarm, a row also gives the break in cmd/swarm's wiring of it and the cmd/swarm test that goes red.
- `go test` passes for each package changed, scripts/select-tests.sh --run passes, and CI is green.
- The PR gives, from CI's runs on main before and on this head after, each go-checks-shard's and go-checks-main's test step and the whole PR run, and main's latest macos-shard and merge-group times beside them. No test step on this head is over 5 min. The whole run is at most 10.3 min, or the PR names the wait for a runner that took it past.
