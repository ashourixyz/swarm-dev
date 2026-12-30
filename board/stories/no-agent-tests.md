---
kind: code
status: ready
epic: bash-tests-lead
port: true
depends_on: []
touches: [tests/no_agent_test.sh, tests/lead_queue_wait_test.sh, cmd/swarm/moved_lead_queue_no_agent_test.go, cmd/swarm/moved_lead_queue_test.go:movedLeadQueuePs, internal/sections/flow_lead_queue_test.go, cmd/swarm/no_agent_test.go:the comment on no_agent_test.sh, cmd/swarm/prompt_lines_test.go:the comment on lead_queue_wait_test.sh, internal/noagent/review_rounds_test.go, cmd/swarm/status_question_test.go, tests/plan_lines_test.sh, cmd/swarm/lead_plans_test.go:start mark with no pane, internal/start/start_test.go:mark of a failed start, internal/prqueue/plans_test.go:the comment on plan_lines_test.sh, internal/prqueue/testdata/plans/README.md:plan_lines_test.sh, .github/workflows/macos.yml:macos-shard list, AGENTS.md:macos-tests shard count, docs/reference-merging.md:macos-shard count]
estimate_lines: 295
---

# The no-agent and plan lines and the lead's waits are checked in Go, and three bash tests are gone

**Scope:**

Delete these bash tests and put a Go test in place for each case no Go test has.

## tests/no_agent_test.sh (795 lines)
Covered by Go:
- no-agent: line fires for a ready story whose builder is gone (close line, pane gone with no close, first poll writes the event and the next fires), silent for listed/idle builder, not-started, cleared by a counted close, reopened by reconcile, held_for, kind: lead, queued, merge=human review, CI window after a push -> TestEventsMatchBash (internal/noagent/events_test.go:134)
- story never started costs no git read; a close-ended one reads refs/heads/story/<slug>; herdr/ps list failing is silent and writes no events line; no gh call -> TestNoAgentLinesReadFails (cmd/swarm/no_agent_test.go:136)
- upgrade running here: its scope silent, its ok line counts as a start, outside-scope and step-up failed still fire -> events_test.go noagent-upgrade-all/-backlog/-epic/-reopen; lines_test.go lines-upgrade-all/-backlog/-epic/-gone/-no-pid
- a tell/wait-pr/wait-pr --head/merge/swarm.sh agent/review-agent process running answers for the story (pr list [a,b] split on commas) -> TestBusy (internal/noagent/procs_test.go:46), TestLeadWaitPollPsPrivate (cmd/swarm/lead_wait_test.go:701)
- the exit text for each shape: restart+hold, hold only (held_by, only a branch left, first start failed), review-agent with/without findings pass, merge --head <sha>, two PRs, no PR URL (gh pr list -R <origin> --head story/<slug>), costs: money / grants -> TestExit (internal/noagent/exit_test.go:210), TestTheirs (internal/noagent/exit_test.go:228), TestGranted (internal/noagent/exit_test.go:269), TestNoReviewPR (internal/noagent/exit_test.go:299), TestNoAgentGranted (cmd/swarm/no_agent_test.go:186)
- step-up failed: line (dead pid, other program's pid, another story's step-up, no pid line, closed marker, kept pane, marker gone, alive-now pid missing from ps), resume exit, no double wake, kind: lead and in-review stories get none -> TestStepUpRunning (internal/noagent/procs_test.go:81), TestStepUpClosed (internal/noagent/procs_test.go:94)
- no-review: line (failed start, start went with no findings pass, preflight failure naming/not naming the PR, unclear start, mktemp, still-reviewing refusals, close, pass, round 2 after --next, escalate findings step-up, wait-pr on the earlier brief busy) -> TestEventsMatchBash (internal/noagent/events_test.go:134), TestNoReviewPR (internal/noagent/exit_test.go:299), TestLinesWorkingReviewAgent (internal/noagent/lines_test.go:335), TestLinesGreenPRWithNoReview (internal/noagent/lines_test.go:522), TestNoAgentTry (cmd/swarm/no_agent_test.go:210)
- lead-woken event written once per printed line, seen file dedupe, fresh run with no seen file, held line with ', exit: ' cause not printed, usage line exception -> TestLinesFold (internal/leadlines/lines_test.go:166), TestLinesHolds (internal/leadlines/lines_test.go:145)
- state file status over front matter unless status@base differs -> lines_test.go TestLinesMatchBash lines-unreadable (stories c, d, e with status@base: ready/blocked rows)
- hung herdr list is cut at the list bound and a held story still wakes; list failing is silent -> TestLeadWaitHeldStory (cmd/swarm/lead_wait_test.go:189)
- the unsent-brief line and its exit; one start of wait --lead per poll, no _lead-queue/_no-agent-lines process -> TestNoAgentUnsent (cmd/swarm/no_agent_test.go:241)
Left, to write in Go:
- internal/noagent/review_rounds_test.go (new), one table over ReviewEvents (internal/noagent/events.go:300) that writes each case's events.tsv and compares the Review's OK, URL, Under and Wrote fields:
  - a review-agent:recheck refused with a full round due counts as no findings round, so Under is false (no_agent_test.sh:596-604);
  - nr-s: a tell before a start in the same second belongs to the last round; a tell after the start is a round under way (:480-499);
  - nr-m: a tell just before the start leaves no round under way (:501-505);
  - nr-2: round 2's start failed after round 1's tell, so the start is not OK and no round is under way (:518-527).
  Leave events_test.go and testdata/events alone: delete-dead-go-funcs (#3162) changes that file.
- cmd/swarm/moved_lead_queue_no_agent_test.go (new), on movedLeadQueue: one poll over a story whose builder is gone and one whose review agent never started prints both lines and lists herdr's agents twice, the next poll prints none and lists once, and neither calls gh.
- Same file: with herdr's list hung, SWARM_LEAD_LIST_WAIT=1 cuts it and a held: line still prints. No Go test sets that variable.

## tests/lead_queue_wait_test.sh (576 lines)
Covered by Go:
- per-day median/max, kept/held/escalated/merge items, window totals p90 -> TestWaitsAsPython (internal/leadqueue/waits_test.go:171)
- merge=agent only money reviews count; merge_costs -> TestWaitsMergeCosts (internal/leadqueue/waits_test.go:243), TestBoardCostsThreeAnswers (internal/leadqueue/board_test.go:312)
- board-state/costs forms/deleted story/CRLF -> TestBoardAsPythonRecorded (internal/leadqueue/board_test.go:233)
- no-agent table -> TestNoAgentMatchesPython (internal/leadqueue/noagent_test.go:105)
- _held-story prints held line, logs held, writes block -> TestLeadWaitHeldStory (cmd/swarm/lead_wait_test.go:189)
- prompt: line re-printed after question_minutes, and the rule of status's question: line -> TestPromptLines (internal/next/report_test.go:425), TestQuestionsMatchBash (internal/questionwaits/questions_test.go:92)
- idle builder with unsent brief: one pane read, one Enter, resend line -> TestMovedLeadQueueResendDeliveries (cmd/swarm/moved_lead_queue_unsent_test.go:53), TestMovedLeadQueueUnsentMarker (cmd/swarm/moved_lead_queue_unsent_test.go:368)
Left, to write in Go:
- cmd/swarm/moved_lead_queue_no_agent_test.go: one poll with a brief to resend and a prompt to print runs `ps -A -ww` once, plus the resend's check before its Enter, and the next poll reads it again. Have movedLeadQueuePs log its calls.
- cmd/swarm/status_question_test.go (new), on statusTestSetup (cmd/swarm/status_test.go:76): status prints `question: <agent> waiting 11 min, exit: ...` under Waiting on you for an agent on a prompt whose .swarm/lead/stuck row is 11 min old, and none once its session shows later work (statusWire.questions, cmd/swarm/status.go:292; lead_queue_wait_test.sh:547-551). #3162 changes statusDeps's callers in status_test.go, so call the fixture's run alone.
- internal/sections/flow_lead_queue_test.go (new): flowLeadQueue over one events.tsv, board and board-state prints the per-day table, the no-agent table and the totals, with a local-day TZ, an open item counted to now, and --until counting to the midnight after it. internal/leadqueue has the numbers, so one board is enough.

## tests/plan_lines_test.sh (211 lines)
Covered by Go:
- planned: line cases (fresh, older, malformed, .partial, worktree, HLD plan) -> TestPlanLinesAsBash (internal/prqueue/plans_test.go:211)
- plan-missing, 13 skeptic cases -> TestPlanLinesAsBash (internal/prqueue/plans_test.go:211), TestPlanLinesStartGrace (internal/prqueue/plans_test.go:236)
- no herdr list keeps seen lines -> TestPlanLinesAsBash (internal/prqueue/plans_test.go:211)
- _plan-lines entry grace flag and scope labels -> TestLeadPlansPlansEntry (cmd/swarm/lead_plans_test.go:271)
- start marks written -> TestMark (internal/codexstart/codexstart_test.go:97), and by a start: TestStartScopeCodex (internal/start/start_test.go:404)
Left, to write in Go:
- cmd/swarm/moved_lead_queue_no_agent_test.go: a planned: and a plan-missing: line print on a run's first read, log lead-woken with ok (planned) and ok (plan-missing), and print once.
- internal/start/start_test.go: a codex start in tab scope-e whose herdr start fails still leaves .swarm/e/started/<name>. TestStartScopeCodex has the start that works.
- cmd/swarm/lead_plans_test.go: a start mark with no pane in the scope-e record (a sibling's start pruned it) still gets its plan-missing: line.

## Also
- .github/workflows/macos.yml:40: make macos-shard's list [1, 2, 3, 4]. On main its shards spent 218 to 403 s in cmd/swarm on 2026-12-30, past the epic's 5 min before any test moves. Say four in the comment above it, in AGENTS.md's macos-tests lines and in docs/reference-merging.md:1021. The job names and the required check, macos-tests, stay. If shard-cmd-swarm-go has already raised the list, skip this.
- Comments that name these files: cmd/swarm/no_agent_test.go:7 (it says the bash test still drives the entries, so say what does now), cmd/swarm/prompt_lines_test.go:7, cmd/swarm/lead_plans_test.go:7, internal/prqueue/plans_test.go:197 and internal/prqueue/testdata/plans/README.md:5 (the last three name plan_lines_test.sh).

Rules for every case. Delete the covered cases, never rewrite them. Before you delete one, break the rule and see the Go test named here go red; one break may serve every case that test holds. A test outside cmd/swarm runs its rule over stand-ins, so also break the line of cmd/swarm that hands the rule its input and run that command's cmd/swarm tests: if they all stay green, the case is left, so add a short in-process case for that line beside them. Standard library only (go.yml keeps go.sum empty, so no testify). Extend the named test's table where it has one. Write a stub program with writeExecutable, which holds ForkLock. In cmd/swarm a test in a moved_*_test.go file starts with TestMoved and no other test does; TestMoved tests run on Linux on each PR and in the queue, and on macOS on main only; the others run on macOS in the queue too. A bug a move turns up is filed on its own, not fixed here. Leave scripts/test-map.tsv as it is: test selection skips a listed test that is gone. Leave docs/port-leftovers/ and comments in other bash tests as they are.

**Done when:**
- `git ls-files -- tests/no_agent_test.sh tests/lead_queue_wait_test.sh tests/plan_lines_test.sh` prints nothing, and `git grep -nE '(^|[^a-z_])(no_agent|lead_queue_wait|plan_lines)_test[.]sh' -- ':!board' ':!docs/port-leftovers' ':!scripts/test-map.tsv'` prints only comments in bash files that stay.
- Each case under 'Left' has its Go test at the place the scope names, and the PR has a row for each: the break in the product, the bash test's FAIL line and the Go test's FAIL line under it, made in a worktree copy without .git. The breaks: count a recheck row as a findings round; sort same-second rows the other way; list herdr once more in the no-agent step; ignore SWARM_LEAD_LIST_WAIT; read ps in prompt_lines again; give status's questions an empty stuck path; write the start mark after the pane opens; drop the plan lines from the poll; swap the tables or drop --until in flowLeadQueue.
- The PR has a table of the covered cases: each row names the Go test, a break and that test's FAIL line. One break may serve every case the test holds. For a rule whose named test is outside cmd/swarm, a row also gives the break in cmd/swarm's wiring of it and the cmd/swarm test that goes red.
- `go test` passes for each package changed, scripts/select-tests.sh --run passes, and CI is green.
- The PR gives, from CI's runs on main before and on this head after, each go-checks-shard's and go-checks-main's test step and the whole PR run, and main's latest macos-shard and merge-group times beside them. No test step on this head is over 5 min. The whole run is at most 10.3 min, or the PR names the wait for a runner that took it past.
- macos.yml's shard list is [1, 2, 3, 4], and `make test TESTS=tests/go_shard_test.sh` passes, which reads that list and runs each cmd/swarm test in exactly one of its shards.
