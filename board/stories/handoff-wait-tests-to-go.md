---
kind: code
status: ready
epic: bash-tests-builds
port: true
depends_on: []
touches: [tests/review_handoff_gaps_test.sh, tests/review_start_ahead_test.sh, tests/conduct_preflight_test.sh, tests/plan_epic_children_test.sh, tests/epic_wait_test.sh, internal/brief/held_note_test.go, internal/noagent/lines_test.go:TestLinesTails, cmd/swarm/review_ahead_test.go, internal/next/conduct_test.go:TestConductReviewGroups, internal/next/split_parent_test.go, cmd/swarm/moved_wait_repo_test.go, internal/sessions/unreadable_test.go, cmd/swarm/lead_plans_test.go:header comment, internal/brief/review_handoff_test.go:header comment]
estimate_lines: 190
---

# The bash tests of hand-off gaps, waits and child epics are Go tests

**Scope:**

### tests/review_handoff_gaps_test.sh (701 lines)
Covered:
- brief and conductor-rule text: TestHandoffRecorded (internal/brief/review_handoff_test.go:78), TestReviewHead (internal/brief/review_head_test.go:53), TestReviewTail (internal/brief/review_tail_test.go:42), TestReviewGatesRoundLine (internal/brief/review_gates_test.go:63), TestConductStopRules (internal/brief/conduct_stop_test.go:35)
- a passed head, and a refused start that touches no file, retries, naps, findings put back: TestStart (internal/reviewagent/start_test.go:193)
- worktree refusals: TestAtHeadMatchesBash (internal/reviewagent/athead_test.go:453), TestNextMatchesBash (internal/reviewagent/next_test.go:8)
- a fix-main stop note goes to the conductor that started it: TestStoryRecorded (internal/conductornote/story_test.go:62)
- wait --lead's stopped: line: TestStopsAgainstBash (internal/prqueue/stops_test.go:181), TestStopsToldNote (internal/prqueue/stops_test.go:300), TestLeadPlansStopsEntry (cmd/swarm/lead_plans_test.go:150)
- a failed review start gives a no-review: line, a findings tell after it gives none: TestLinesTails (internal/noagent/lines_test.go:599)
Left:
1. internal/brief/held_note_test.go: review's `held: s1 waits for p to merge` line, built from internal/review's own text, matches the `held:` form the conductor's stop rule names (internal/brief/conduct_stop.go:121-128).
2. internal/noagent/lines_test.go: TestLinesTails starts from a failed review start. Add a story whose review start was ok and whose agent is gone, with a `log-finding` row for dropped-lines and an ok tell:findings (l.571-587): no no-review: line.
### tests/review_start_ahead_test.sh (172 lines)
Covered: a worktree ahead of gh's head, read twice, and every refusal: TestAtHeadStartAhead (internal/reviewagent/athead_test.go:502), TestAtHeadMatchesBash (internal/reviewagent/athead_test.go:453), TestAtHeadFetchBound (internal/reviewagent/athead_test.go:471)
Left, cmd/swarm/review_ahead_test.go:
3. The review-agent entry gives the start the head AtHead settled on, not the first one read: `newReviewAgentWire(...).startDeps(slug, pr).AtHead()` (cmd/swarm/review_agent.go:200), with reviewAgentHost and reviewAgentRepo swapped for ones whose second read has caught up. Its Head is what goes to .swarm/reviews/<slug>.head.
### tests/conduct_preflight_test.sh (143 lines)
Covered:
- the merge rule's line, and which rules pass: TestStop (internal/allowrule/allowrule_test.go:156), TestAllowedAsTheBashRecorded (internal/allowrule/allowrule_test.go:79), TestMergeRuleForms (cmd/swarm/merge_rule_test.go:53)
- next says it once and starts none: TestConduct (internal/next/conduct_test.go:82), TestConductReadyStartsOnceAndWritesNoEvent (internal/next/conduct_test.go:187)
- conduct dies with it before any herdr call: TestStart (internal/conduct/start_test.go:271), TestConductRefusedWhileAnotherStarts (cmd/swarm/conduct_test.go:187)
Left, internal/next:
4. A story in review whose epic has no conductor, under merge = agent with no rule: ConductReview says the line once and starts none (internal/next/conduct.go:291). TestConductReviewGroups (internal/next/conduct_test.go:287) never sets the rule: add a rule field and two rows, one with two epics.
### tests/plan_epic_children_test.sh (87 lines)
Covered:
- a split parent is open while a child is, and loops: TestGraphNamedCases (internal/graph/graph_test.go:241); the forms of parent: : TestRecorded (internal/graph/lists_test.go:128)
- a child that depends on its parent is not held by it: TestFront (internal/next/front_test.go:88), TestScanRules (internal/unblockscan/unblockscan_test.go:52)
Left, internal/next/split_parent_test.go:
5. next plans the ready child first. An epic that depends on the split parent waits until both children are gone, and is then planned.
### tests/epic_wait_test.sh (262 lines)
Covered:
- who is nudged, how often, and a nudge that fails: TestNudgeReason (internal/waitagent/rules_test.go:101), TestNudgeReasonCalls (internal/waitagent/rules_test.go:138), TestAgentThreeNudgesThenIdle (internal/waitagent/agent_test.go:174), TestAgentFailedNudge (internal/waitagent/agent_test.go:191), TestWaitPlainHoldsAfterItsNudge (cmd/swarm/wait_asked_test.go:182)
- an expired login, and what clears it: TestLoginAndTurnLogs (internal/sessions/sessions_test.go:390), TestAgentAuthBeforeResume (internal/waitagent/agent_test.go:283), TestLoginIncident (internal/waitagent/rules_test.go:191), TestMovedWaitAPIStop (cmd/swarm/moved_wait_test.go:716)
- goal on: TestAgentGoalOnNoNudge (internal/waitagent/agent_test.go:198)
Left:
6. cmd/swarm/moved_wait_repo_test.go (TestMovedWaitRepo...), on movedWaitFx (cmd/swarm/moved_wait_test.go:73), for a story whose `repo:` is under repos_dir (l.160-184): a PR in that repo's origin stops the nudges; a PR only in another repo does not; and a retry whose only PR is closed is nudged 3 times, each logged.
7. internal/sessions/unreadable_test.go: a transcript at mode 0 is not auth, and gives no error text (l.235). Skip it when the test runs as root.

Also in this PR: drop the bash file's name from the comments in cmd/swarm/lead_plans_test.go:7 and internal/brief/review_handoff_test.go:13.

For every file above:
- Delete the bash file in this PR, with its Go tests in place. A helper under tests/ stays: others may source it.
- Leave its name in scripts/test-map.tsv and tests/select_tests_test.sh: the selector skips a test that is gone (#3173), and that test makes a stand-in for each name the map lists.
- Leave the names too in docs/port-leftovers/, board/, testdata/, tests/fixtures/ and tests/dropped_holds_cases*: they are records.
- Fold cases into tables. Write a stub program with writeExecutable, which holds ForkLock. A case that needs herdr sets HERDR_ENV=1 itself. Write no new SWARM_ name in a comment.
- macOS: a TestMoved test, in a moved_*_test.go file, runs on Linux on each PR and in the queue, and on macOS on main only. The other new tests run on macOS in the queue too, so keep them quick.

**Done when:**
- The bash files are gone: tests/review_handoff_gaps_test.sh, tests/review_start_ahead_test.sh, tests/conduct_preflight_test.sh, tests/plan_epic_children_test.sh, tests/epic_wait_test.sh. `git grep` finds their names only in the records and files the scope leaves.
- The PR has a table with a row for each numbered case: its Go test, a break in the product, and the FAIL line of both the bash test and the Go test under that break, taken in a copy of the worktree before the bash file went.
- The PR names, for each Covered line, the Go test on main that holds it; no break is asked. A line whose Go test is gone, or does not check it, becomes a case.
- With ConductReview made to skip MergeRuleStop, tests/conduct_preflight_test.sh and TestConductReviewGroups both fail; the PR shows both.
- With hasChildEpics (internal/graph/graph.go:293) made to return false, tests/plan_epic_children_test.sh and internal/next/split_parent_test.go both fail; the PR shows both.
- `go vet ./...`, the packages this PR changes under `go test`, and `scripts/select-tests.sh --run` all pass.
- The PR gives the seconds its new tests take by themselves, and the four go-checks-shard times on its head beside main's last run. No shard passes 5 min (they took 155-193 s on 2026-12-30).
