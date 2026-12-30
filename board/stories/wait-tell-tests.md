---
kind: code
status: ready
epic: bash-tests-lead
port: true
depends_on: []
touches: [tests/api_model_error_test.sh, tests/wait_bounds_test.sh, tests/wait_signals_test.sh, tests/wait_stall_test.sh, tests/tell_lock_test.sh, tests/tell_queue_test.sh, tests/tell_queue_fixture.sh, internal/waitagent/agent_test.go:TestAgentAuthBeforeResume, cmd/swarm/wait_test.go:bounds and resume, cmd/swarm/moved_wait_signals_test.go, cmd/swarm/wait_asked_test.go:claim and exits, cmd/swarm/tell_test.go:held queue lock, internal/tell/tell_test.go:born before the state and and the comment on tell_queue_test.sh, cmd/swarm/moved_tell_queue_test.go, AGENTS.md:the wait entry signal sentence, Makefile:SERIAL]
estimate_lines: 310
---

# Waits on one agent and queued tells are checked in Go, and six bash tests are gone

**Scope:**

Delete these bash tests and put a Go test in place for each case no Go test has.

## tests/api_model_error_test.sh (103 lines)
Covered by Go:
- model error vs API error classification -> TestStopIsPaneStop (internal/screen/stop_test.go:138)
- model error: 'stuck: model error' cut to 200, exit 4, no resume -> TestModelStuck (internal/waitagent/rules_test.go:236), TestAgentModelError (internal/waitagent/agent_test.go:273), TestSettlePaneStops (internal/waitagent/settle_test.go:159)
- other API errors get three resumes then stuck -> TestAgentThreeResumesThenStuck (internal/waitagent/agent_test.go:214), TestMovedWaitAPIStop (cmd/swarm/moved_wait_test.go:716)
- expired login behind an api error returns auth -> TestAgentAuthBeforeResume (internal/waitagent/agent_test.go:283), TestMovedWaitAPIStop (cmd/swarm/moved_wait_test.go:716)
- incident row per stop -> TestPaneCheckEntry (cmd/swarm/pane_check_test.go:131)
Left, to write in Go:
- internal/waitagent/agent_test.go TestAgentAuthBeforeResume (:283): an expired login behind a model error returns auth too (the agentModelError clause, internal/waitagent/agent.go:231).

## tests/wait_bounds_test.sh (182 lines)
Covered by Go:
- wait --stall PR updatedAt gh bounded 30 s -> TestWaitAgentStalled (cmd/swarm/wait_test.go:25)
- process-info reads use herdr bound -> TestWaitAgentStalled (cmd/swarm/wait_test.go:25)
- git log/status bound -> TestStallReadsHeld (cmd/swarm/stall_reads_test.go:230)
- wait --past git/gh bounded; cut status reads not pushed -> TestPastPushed (internal/waitagent/past_test.go:266), TestPastPushedStatusCut (internal/waitagent/past_test.go:245), TestPastPushedGhBound (internal/waitagent/past_test.go:302)
- nudge_reason gh pr list bounded -> TestNudgeReasonCalls (internal/waitagent/rules_test.go:138)
- hung call cut at bound -> TestRunKillsAtBound (internal/adapter/git/git_test.go:81), TestRunGroupKillsAtBound (internal/adapter/git/git_test.go:126), TestWaitsCutAtBound (internal/adapter/herdr/waits_test.go:62)
- hung first gh read in wait --past ends as failed -> TestMovedWaitPast (cmd/swarm/moved_wait_test.go:859)
- pane read bound in report path -> TestPaneCheckBoundOutsideAReport (cmd/swarm/pane_check_test.go:366)
Left, to write in Go:
- cmd/swarm/wait_test.go, with a runner that records its bounds: the pane read, the key send and the process info run under paneCheckBound, and one herdr wait of n ms runs under n ms rounded up to seconds plus paneCheckBound; one that ran out reads as a failed read, never as an empty pane.

## tests/wait_signals_test.sh (181 lines)
Covered by Go:
- (b) outside herdr (HERDR_ENV unset or 0) every form but --lead refuses: wait a, --stall, --idle, --until-report, no herdr call; --past <sha> a --until-report refused first -> TestCommandOutsideHerdr (internal/waitagent/command_test.go:170), TestCommandPastUntilBeforeHerdr (internal/waitagent/command_test.go:186), TestWaitOutsideHerdr (cmd/swarm/wait_test.go:166)
- (c) API-error stop resumed three times then 'stuck: api error' exit 4 -> TestMovedWaitAPIStop (cmd/swarm/moved_wait_test.go:716)
- (c) resume goes out once with no wait; tell's settle naps 5 s scaled before each read -> TestDeliverOnce (internal/prompt/deliver_test.go:123)
- signal catch mechanics: TERM/HUP/INT cancel the context, run cleanup once, exit 143/129/130, stay quiet after stop -> TestSignalsReportCatchEndsTheReport (cmd/swarm/signals_test.go:405), TestSignalsReportStopEndsTheCatch (cmd/swarm/signals_test.go:450)
Left, to write in Go:
- cmd/swarm/moved_wait_signals_test.go (new, whole program), modelled on TestWaitPrTermLeavesNothingRunning (cmd/swarm/wait_pr_test.go:153): TERM, HUP and INT, to the pid and to its group, end a `wait` at once with 143, 129 and 130 and leave no herdr child.
- cmd/swarm/wait_test.go: the resume a wait sends goes through prompt.DeliverOnce with no settle nap before it.

## tests/wait_stall_test.sh (297 lines)
Covered by Go:
- stalled returns exit 3 with 'stalled: working N min...' line; counts from own start; PR updated/recent edit/test in pane/session log = sign of life; resume line -> TestWaitAgentStalled (cmd/swarm/wait_test.go:25), TestWaitStallRowsFresh (cmd/swarm/wait_test.go:74), TestMovedWaitStallSigns (cmd/swarm/moved_wait_test.go:667)
- a nudge line is no sign of life; ok tell is, failed/queued tell is not -> TestSignTime (internal/stall/stall_test.go:42), TestTailedOkTellIsSignOfLife (internal/stall/events_tail_test.go:114), TestFailedTellIsNoSignOfLife (internal/stall/events_tail_test.go:122)
- bare wait polls herdr in ms slices, herdr's done not the answer while session busy, idle after wake is idle, idle session not stall-checked, deadline returns busy -> TestHerdrStepAtLeastOneMillisecond (internal/waitagent/herdr_test.go:168), TestHerdrStallAfterSecondStep (internal/waitagent/herdr_test.go:242), TestSettleStall (internal/waitagent/settle_test.go:186), TestSettleDeadlineBusy (internal/waitagent/settle_test.go:274), TestSettleHerdr (internal/waitagent/settle_test.go:101), TestMovedWaitSession (cmd/swarm/moved_wait_test.go:635)
- codex agent: herdr notice ignored, timed-out step stepped past, real failure ends stepping, stall between steps -> TestHerdrTimesOutEveryStep (internal/waitagent/herdr_test.go:203), TestHerdrStepFailures (internal/waitagent/herdr_test.go:183), TestHerdrStepFailsMidway (internal/waitagent/herdr_test.go:216), TestHerdrStallAfterSecondStep (internal/waitagent/herdr_test.go:242)
- ends with line when agent retired / pane closed / story left board / already done with nothing live; second wait claim refused naming pid -> TestWaitEndsOnlyOnceItsAgentIsDoneOrGone (internal/stall/wait_ends_test.go:21), TestWaitEndsClaimLetsOneWaitRunPerAgentAndPane (internal/stall/wait_ends_test.go:105), TestWaitEndsClaimAdmitsOneOfTwoWaitsStartingTogether (internal/stall/wait_ends_test.go:149), TestAgentEndedOnSettled (internal/waitagent/agent_test.go:379), TestAgentHeld (internal/waitagent/agent_test.go:370), TestWaitPlainEndsOnAFinishedBuilder (cmd/swarm/wait_asked_test.go:142)
- cut agent name maps to the story not done -> TestIsBuilderNewestLineWins (internal/waitagent/builder_test.go:41)
Left, to write in Go:
- cmd/swarm/wait_asked_test.go: the wait entry claims .swarm/stall-waits/<agent>@<pane>; a second wait on it exits 7 naming the pid, and one whose agent is done or gone exits 6 with its line.

## tests/tell_lock_test.sh (63 lines)
Covered by Go:
- mkdir <base>.lock protocol, 50 tries, old lock cleared -> TestLockMakesBaseLock (internal/tells/files_test.go:94), TestLockGivesUpAfterFiftyTries (internal/tells/files_test.go:118), TestLockClearsOneOlderThanAMinute (internal/tells/files_test.go:137)
- busy findings tell dies naming the lock, queues nothing -> TestQueueDies (internal/tellqueue/queue_test.go:179)
- idle tell cannot take the lock to replace a queued one -> TestUnqueueLockHeld (internal/tellqueue/queue_test.go:249), TestTellUnqueueCodes (internal/tell/tell_test.go:246)
- note with held inbox lock lands and warns -> TestAHeldLockWarnsAndStartsNoCheck (internal/notes/wake_test.go:148)
Left, to write in Go:
- cmd/swarm/tell_test.go: a tell of findings to a busy builder with b1.lock held dies naming the lock and logs that line; a lock over a minute old is cleared.

## tests/tell_queue_test.sh (237 lines)
Covered by Go:
- findings tell to a busy builder is queued (exit 0, nothing sent, logged queued not ok, no round); sent once when idle with the 'From the conductor:' header; one round; only .sent left; two looks while busy send nothing -> TestTellByState (internal/tell/tell_test.go:101), TestTellQueuedEntry (internal/tell/tell_test.go:159), TestTellLogsTheQueuedLine (cmd/swarm/tell_test.go:428), TestTellQueuedGoesPastAHungTask (cmd/swarm/tell_test.go:595), TestMovedTellQueuedTellEnds (cmd/swarm/moved_tell_test.go:629)
- a look with no agent list drops nothing -> TestNoListHandsOn (internal/tellcheck/check_test.go:200)
- two findings queued for a busy builder: one prompt, only the newer, one round -> TestQueueKeepsTheNewerInEitherOrder (internal/tellqueue/queue_test.go:132)
- findings told at once to an idle builder replace queued ones, never sent after them; one round -> TestUnqueue (internal/tellqueue/queue_test.go:205), TestTellUnqueueCodes (internal/tell/tell_test.go:246)
- queue lock held: direct tell refused, nothing sent, queued kept -> TestTellUnqueueCodes (internal/tell/tell_test.go:246), TestUnqueueLockHeld (internal/tellqueue/queue_test.go:249)
- older tell sent at once than the last .sent / than a queued one's born: replaced, nothing sent, queued kept -> TestTellOlderDirectReplaced (internal/tell/tell_test.go:232), TestUnqueue (internal/tellqueue/queue_test.go:205), TestNewerSentReadsOnlyWholeDigitBorns (internal/tellqueue/queue_test.go:270)
- newer tell queued behind a queued one's delivery that is sending, or behind a direct tell on its way (.claimed/.direct marks); dead marks hold nothing up; waits for next look -> TestUnqueue (internal/tellqueue/queue_test.go:205), TestInflightDeadMarks (internal/tellqueue/queue_test.go:258), TestClaim (internal/tellqueue/queue_test.go:281), TestTellClaimCodes (internal/tell/tell_test.go:271), TestStampKeepsCheckLive (internal/tellcheck/check_test.go:257)
- queued delivery after a newer tell went: sends nothing, 'replaced' logged; delivery that finds the builder busy again leaves it on its way; claiming delivery sends from the queued sender and records .sent; another check's tell not claimed -> TestTellClaimCodes (internal/tell/tell_test.go:271), TestClaim (internal/tellqueue/queue_test.go:281), TestTellQueuedToMovedPane (internal/tell/tell_test.go:206), TestBusyAgainGoesOnNextLook (internal/tellcheck/check_test.go:144)
- a tell a dead check left on its way is sent by the next check -> TestLeftSendingPutBack (internal/tellcheck/check_test.go:314), TestMovedTellQueuedTellEnds (cmd/swarm/moved_tell_test.go:629)
- queued tell to a closed pane or to a name a new pane holds: sent to no pane, wait --lead prints one undelivered line with the text kept, logged undelivered, no round -> TestPaneMovedDropped (internal/tellcheck/check_test.go:225), TestMovedTellGoneReachesTheLeadOnce (cmd/swarm/moved_tell_test.go:809), TestMovedTellStoppedCheckGoesToTheLead (cmd/swarm/moved_tell_test.go:768)
- queued delivery goes to the pane its check read (TELL_PANE), not a new pane that took the name -> TestTellQueuedToMovedPane (internal/tell/tell_test.go:206), TestDeliverQueuePane (internal/telldeliver/deliver_test.go:209)
Left, to write in Go:
- internal/tell/tell_test.go: a tell's born time is taken before the read of the agent's state (internal/tell/tell.go:161), so a newer tell sent in between wins.
- cmd/swarm/moved_tell_queue_test.go (new, whole program), two cases: a newer tell queued behind a delivery on its way lands after it, two rounds in that order; a second undelivered tell of one kind wakes wait --lead again.

## Also
- Delete tests/tell_queue_fixture.sh (110 lines): only tell_lock and tell_queue load it.
- AGENTS.md:417 says tests/wait_signals_test.sh holds the wait entry's signal catch: name the Go test.
- Take tests/wait_stall_test.sh out of Makefile's SERIAL (:22) and its comment (:18). ci.yml's 14 shards stay.
- The comment at internal/tell/tell_test.go:99 names tell_queue_test.sh: fix it.

Rules for every case. Delete the covered cases, never rewrite them. Before you delete one, break the rule and see the Go test named here go red; one break may serve every case that test holds. A test outside cmd/swarm runs its rule over stand-ins, so also break the line of cmd/swarm that hands the rule its input and run that command's cmd/swarm tests: if they all stay green, the case is left, so add a short in-process case for that line beside them. Standard library only (go.yml keeps go.sum empty, so no testify). Extend the named test's table where it has one. Write a stub program with writeExecutable, which holds ForkLock. In cmd/swarm a test in a moved_*_test.go file starts with TestMoved and no other test does; TestMoved tests run on Linux on each PR and in the queue, and on macOS on main only; the others run on macOS in the queue too. A bug a move turns up is filed on its own, not fixed here. Leave scripts/test-map.tsv as it is: test selection skips a listed test that is gone. Leave docs/port-leftovers/ and comments in other bash tests as they are.

**Done when:**
- `git ls-files -- tests/api_model_error_test.sh tests/wait_bounds_test.sh tests/wait_signals_test.sh tests/wait_stall_test.sh tests/tell_lock_test.sh tests/tell_queue_test.sh tests/tell_queue_fixture.sh` prints nothing, and `git grep -nE '(^|[^a-z_])(api_model_error|wait_bounds|wait_signals|wait_stall|tell_lock|tell_queue)_test[.]sh' -- ':!board' ':!docs/port-leftovers' ':!scripts/test-map.tsv'` prints only comments in bash files that stay.
- Each case under 'Left' has its Go test at the place the scope names, and the PR has a row for each: the break in the product, the bash test's FAIL line and the Go test's FAIL line under it, made in a worktree copy without .git. The breaks: drop the model-error clause; give a pane read no bound; ignore TERM in wait's catch or leave its child; nap before a resume; skip the claim; take born after the state read; sort the queue newest first; key the undelivered line by kind alone.
- The PR has a table of the covered cases: each row names the Go test, a break and that test's FAIL line. One break may serve every case the test holds. For a rule whose named test is outside cmd/swarm, a row also gives the break in cmd/swarm's wiring of it and the cmd/swarm test that goes red.
- `go test` passes for each package changed, scripts/select-tests.sh --run passes, and CI is green.
- The PR gives, from CI's runs on main before and on this head after, each go-checks-shard's and go-checks-main's test step and the whole PR run, and main's latest macos-shard and merge-group times beside them. No test step on this head is over 5 min. The whole run is at most 10.3 min, or the PR names the wait for a runner that took it past.
