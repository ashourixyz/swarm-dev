---
kind: code
status: ready
epic: bash-tests-lead
port: true
depends_on: []
touches: [tests/watch_test.sh, tests/watch_opened_test.sh, tests/watch_poll_test.sh, tests/stalls_test.sh, tests/review_idle_test.sh, tests/lead_cmd_test.sh, tests/lead_handler_test.sh, tests/swarm_lead_gate_test.sh, tests/swarm_lead_rules_test.sh, tests/stall_age_helpers.sh, cmd/swarm/watch_test.go:merged and workLeft and named repo and poll, internal/watch/loop_test.go:events.tsv unwritable and and the comment on watch_test.sh, cmd/swarm/stalls_test.go:board table, cmd/swarm/moved_lead_file_test.go, cmd/swarm/lead_docs_test.go]
estimate_lines: 335
---

# watch, stalls and the lead's rules in commands/swarm.md are checked in Go, and nine bash tests are gone

**Scope:**

Delete these bash tests and put a Go test in place for each case no Go test has.

## tests/watch_test.sh (122 lines)
Covered by Go:
- merged: line once for a PR seen open that left the list; closed unmerged says nothing; other epic never says it -> TestMergedSaysEachMergeOnce (internal/watch/merged_test.go:25), TestMergedRecordsOnlyItsOwnListedPRs (internal/watch/merged_test.go:99), TestMergedKeepsToItsScopeAndRepo (internal/watch/merged_test.go:111), TestMergedTriesAFailedReadAgain (internal/watch/merged_test.go:130)
Left, to write in Go:
- cmd/swarm/watch_test.go: `watch --epic` returns `merged: <slug> <url>` with exit 0 once for a PR it saw open that left the list, through watchMergedState (cmd/swarm/watch_merged.go:21) and a gh stub, and not again on a second run.

## tests/watch_opened_test.sh (320 lines)
Covered by Go:
- opened line once; skip rules; bare watch; conflict/finished/stall lines -> TestHeadSaysEachLineAsBashDoes (internal/watch/heads_test.go:64), TestHeadBareWatchSaysNoOpened (internal/watch/heads_test.go:175)
- opened writes watch-seen and the pr-opened event; opened/merged/red-head/epic-done in one poll -> TestLoopSaysEachLineInOnePoll (internal/watch/loop_test.go:255)
- a story added or removed mid-run joins or leaves -> TestLoopRescopesHeadsEachPoll (internal/watch/loop_test.go:642), TestWatchRescopeScopeReadPerPoll (cmd/swarm/watch_test.go:336)
- epic-done rules -> TestEpicFailedListBlocksEpicDone (internal/watch/epic_test.go:11), TestEpicDoneAfterAnUncachedList (internal/watch/epic_test.go:26), TestEpicDoneReadsTheEpicsNewRepos (internal/watch/epic_test.go:42)
- epic-done polls on while a code story is left -> the rule: TestHolds (internal/next/holds_test.go:76); watchWire.workLeft is left, below
- lead repo with no clone left out; warning text -> TestNamesLeavesOutLeadReposAndReposWithNoClone (internal/watch/names_test.go:25), TestWatchNamesReadsTheStoriesAndClones (cmd/swarm/watch_names_test.go:26)
- stall rule skips pr-opened -> internal/stall stall_test.go:67
- watch stopped mid-read leaves no process -> TestWatchTermLeavesNothingRunning (cmd/swarm/watch_test.go:154)
- _ladder-step arms -> TestLadderStep* (cmd/swarm/ladder_step_test.go, internal/stepup/ladder_test.go), TestLadderStepRunsTheStepUpAsASwarmShOfItsOwn (cmd/swarm/ladder_step_test.go:81)
- _review-on-head, _story-env -> TestReviewOnHead (internal/watch/onhead_test.go:7), TestStoryEnvFiles (cmd/swarm/story_env_test.go:31)
Left, to write in Go:
- cmd/swarm/watch_test.go: watchWire.workLeft (cmd/swarm/watch.go:559), over real story files: work is left with a ready, a blocked or an in-review code story, and none with only a lead story. internal/watch/loop_test.go:181 fakes it, so no Go test runs it.
- Same test file: `watch --epic <e> <repo>`, a repo named, never says epic-done (watchScopeOf, cmd/swarm/watch.go:257).
- internal/watch/loop_test.go: with an events.tsv that cannot be written the opened: line still prints and the loop ends without an error.

## tests/watch_poll_test.sh (69 lines)
Covered by Go:
- nothing
Left, to write in Go:
- cmd/swarm/watch_test.go: watchPoll (cmd/swarm/watch.go:348) is 60 with no watch_poll and 180 with watch_poll = 180, and loop's Poll is that number.

## tests/stalls_test.sh (219 lines)
Covered by Go:
- --ready who-merges rules: merge = agent -> the swarm; merge = human with an agreed HLD grant -> the swarm; costs: money hold; held by swarm.sh merge (protected path); carried pass over a base merge; draft HLD -> the user -> TestMerger (internal/stalls/ready_test.go:23), TestMergerProtectedAtHead (internal/stalls/ready_test.go:52), TestReadyLinesPassOnHead (internal/stalls/ready_test.go:83), TestMergerGrantsAndStackedOn (internal/stalls/ready_test.go:112), TestMergerMergeProtected (internal/stalls/ready_test.go:129), TestMergerAcrossListingItems (internal/stalls/ready_test.go:158), TestReadyLinesConflictAndHeldBy (internal/stalls/ready_test.go:191)
- --ready lists passed and held, not unreviewed/stale/red -> TestReadyLinesPassOnHead (internal/stalls/ready_test.go:83), TestOpenPRsGreen (internal/stalls/ready_test.go:174)
- each stall kind has its line (blocked-with-merged-deps with age from last merge, unmerged passed PR, ready with no build, idle conductor with startable story); quiet board prints nothing -> TestEachKindHasItsLine (internal/stalls/stalls_test.go:115), TestQuietBoardHasNoLine (internal/stalls/stalls_test.go:133), TestBlockedAgeRunsFromTheLastMerge (internal/stalls/stalls_test.go:151), TestUnmergedNeedsAPassOnTheHead (internal/stalls/stalls_test.go:165), TestIdleConductorTakesItsReadyLines (internal/stalls/stalls_test.go:189)
- gh read once, none while REST budget spent; usage refusal for any other argument; no herdr read with no running conductor -> TestStallsReadsPRsWithinTheBudget (cmd/swarm/stalls_test.go:82), TestStallsArguments (cmd/swarm/stalls_test.go:105)
Left, to write in Go:
- cmd/swarm/stalls_test.go, one table over stallsProject (:53) through stallsCmd: a conductor whose name herdr cut at 32 characters is matched to its epic and its pane; a blocked story whose dependencies merged, and a ready one with no build, read from real board files, events.tsv and worktree folders; `--ready` makes one gh read, with statusCheckRollup, mergeable and isDraft, and no herdr read. In each row the project and its worktrees are byte for byte as before and no lock is left.

## tests/review_idle_test.sh (108 lines)
Covered by Go:
- idle past stall_minutes with no review file gives the line; review file written or stop note, working, background, under stall_minutes, no brief, done, lead story give none -> TestReviewIdleLine (internal/stalls/reviewidle_test.go:29)
- review file older than the brief hides nothing -> TestReviewIdleStaleFindings (internal/stalls/reviewidle_test.go:64)
- wait --lead names the stop grace, over two polls -> TestLeadQueueReviewIdleGrace (cmd/swarm/lead_queue_test.go:168)
Left, to write in Go:
- cmd/swarm/stalls_test.go, the board table: `stalls` prints the review-idle line after stall_minutes on the board leadQueueTestIdleBoard makes (cmd/swarm/lead_queue_test.go:143).
- Same table: none while that session's last entry has stop_reason tool_use, though herdr reads idle.
- TestLeadQueueReviewIdleGrace (cmd/swarm/lead_queue_test.go:168) already drives reviewAgents for wait --lead, so write no more than these two.

## tests/lead_cmd_test.sh (105 lines)
Covered by Go:
- first session takes lead, second takes over, reruns write nothing, one events line -> TestLeadCmdStart (cmd/swarm/lead_cmd_test.go:212), TestLeadCmdTakeOver (cmd/swarm/lead_cmd_test.go:169), TestLeadCmdPair (cmd/swarm/lead_cmd_test.go:304)
- refusals -> TestLeadCmdRefusals (cmd/swarm/lead_cmd_test.go:231)
- take-back and its races -> TestLeadCmdTakeBack (cmd/swarm/lead_cmd_test.go:381), TestLeadCmdTakeBackRefusals (cmd/swarm/lead_cmd_test.go:424), TestLeadCmdTakeBackRace (cmd/swarm/lead_cmd_test.go:411), TestLeadCmdSupersededProcess (cmd/swarm/lead_cmd_test.go:356)
- SWARM_FORBID_PROJECT gets no lead file -> TestMainFrameStops (cmd/swarm/main_test.go:583)
Left, to write in Go:
- cmd/swarm/moved_lead_file_test.go (new, whole program): a session that never ran `swarm.sh lead` runs next and status, and the lead file is as it was.
- cmd/swarm/lead_docs_test.go: the take-back rule's words in commands/swarm.md (lead_cmd_test.sh:85-91).

## tests/lead_handler_test.sh (208 lines)
Covered by Go:
- wait --lead prints held:, escalated:, merge:, kept:, no-agent:, no-review:, step-up failed:, unsent brief:, idle:, prompt:, unmerged:, conflict:, planned:, plan-missing:, plan-stalled:, unread:, idle-builder: lines -> internal/prqueue/prs_test.go, threads_test.go (unread:), plans_test.go:235 (plan-missing/stalled), internal/noagent/lines_test.go (no-agent, no-review); internal/leadqueue/noagent_test.go (step-up failed), internal/leadblock/escalate_test.go, cmd/swarm/moved_lead_queue_unsent_test.go, internal/leadagents/idlebuilder_test.go, cmd/swarm/lead_queue_test.go
- wait --lead prints no kind outside KINDS -> goes: it read only the test's own list
- next's gate line for a later epic: set it active with agreed: <today>; agreed-today variant; board outside a repo -> TestWaitingOnUser (internal/next/waiting_test.go:63)
- next's gate line for a draft epic under lead_epics = on -> TestWaitingOnUser (internal/next/waiting_test.go:63)
Left, to write in Go:
- cmd/swarm/lead_docs_test.go: the `wait --lead` paragraph of commands/swarm.md has a `<kind>: ` arm for each kind in the bash test's KINDS (:19); the plan-hld arm reads the grants from origin's copy (:142-146); the gate arm's phrases (:148-181).

## tests/swarm_lead_gate_test.sh (65 lines)
Covered by Go:
- nothing
Left, to write in Go:
- cmd/swarm/lead_docs_test.go: the `swarm.sh lead` paragraph comes before the seven steps the bash test names, and its superseded: arm has its eight parts.

## tests/swarm_lead_rules_test.sh (75 lines)
Covered by Go:
- nothing
Left, to write in Go:
- cmd/swarm/lead_docs_test.go: the bash test's rules, one regexp a row over commands/swarm.md with its white space joined.

## Also
- cmd/swarm/lead_docs_test.go (new) is one table of {part of the file, regexp}, read through tellRepo, as TestMovedWaitStepInSwarmMd does.
- Delete tests/stall_age_helpers.sh (82 lines): only watch_opened loads it.
- The comment at internal/watch/loop_test.go:26 names watch_test.sh: fix it.

Rules for every case. Delete the covered cases, never rewrite them. Before you delete one, break the rule and see the Go test named here go red; one break may serve every case that test holds. A test outside cmd/swarm runs its rule over stand-ins, so also break the line of cmd/swarm that hands the rule its input and run that command's cmd/swarm tests: if they all stay green, the case is left, so add a short in-process case for that line beside them. Standard library only (go.yml keeps go.sum empty, so no testify). Extend the named test's table where it has one. Write a stub program with writeExecutable, which holds ForkLock. In cmd/swarm a test in a moved_*_test.go file starts with TestMoved and no other test does; TestMoved tests run on Linux on each PR and in the queue, and on macOS on main only; the others run on macOS in the queue too. A bug a move turns up is filed on its own, not fixed here. Leave scripts/test-map.tsv as it is: test selection skips a listed test that is gone. Leave docs/port-leftovers/ and comments in other bash tests as they are.

**Done when:**
- `git ls-files -- tests/watch_test.sh tests/watch_opened_test.sh tests/watch_poll_test.sh tests/stalls_test.sh tests/review_idle_test.sh tests/lead_cmd_test.sh tests/lead_handler_test.sh tests/swarm_lead_gate_test.sh tests/swarm_lead_rules_test.sh tests/stall_age_helpers.sh` prints nothing, and `git grep -nE '(^|[^a-z_])(watch|watch_opened|watch_poll|stalls|review_idle|lead_cmd|lead_handler|swarm_lead_gate|swarm_lead_rules)_test[.]sh' -- ':!board' ':!docs/port-leftovers' ':!scripts/test-map.tsv'` prints only comments in bash files that stay.
- Each case under 'Left' has its Go test at the place the scope names, and the PR has a row for each: the break in the product, the bash test's FAIL line and the Go test's FAIL line under it, made in a worktree copy without .git. The breaks: print merged: on every run; set the scope's epic with a repo named; make workLeft always false; return the append's error from the loop; ignore watch_poll; match the conductor by its full name only; drop a --ready field; read the idle session without its open turn; claim the lead in next; delete one arm, rule or phrase from commands/swarm.md, or move the lead paragraph down.
- The PR has a table of the covered cases: each row names the Go test, a break and that test's FAIL line. One break may serve every case the test holds. For a rule whose named test is outside cmd/swarm, a row also gives the break in cmd/swarm's wiring of it and the cmd/swarm test that goes red.
- `go test` passes for each package changed, scripts/select-tests.sh --run passes, and CI is green.
- The PR gives, from CI's runs on main before and on this head after, each go-checks-shard's and go-checks-main's test step and the whole PR run, and main's latest macos-shard and merge-group times beside them. No test step on this head is over 5 min. The whole run is at most 10.3 min, or the PR names the wait for a runner that took it past.
