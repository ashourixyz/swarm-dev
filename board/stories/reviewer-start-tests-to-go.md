---
kind: code
status: ready
epic: bash-tests-builds
port: true
depends_on: []
touches: [tests/review_agent_test.sh, tests/review_agent_part2_test.sh, tests/test_shard_test.sh:review_agent_test parts, AGENTS.md:review_agent_test parts paragraph, Makefile:SERIAL, cmd/swarm/moved_review_agent_test.go, cmd/swarm/moved_review_head_test.go, internal/brief/review_commands_test.go, internal/prqueue/kept_arm_test.go]
estimate_lines: 335
---

# The bash tests of a review agent's start, rounds and hand-off are Go tests

**Scope:**

### tests/review_agent_test.sh (1,533 lines; tests/review_agent_part2_test.sh is a 9-line file that sources it with TEST_PART=2, so its cases are lines 800-1533)
Covered:
- start refused (behind, dirty, other repo, record fails, board story): TestAtHeadMatchesBash (internal/reviewagent/athead_test.go:453), TestStart (internal/reviewagent/start_test.go:193), TestUnreviewedRecordsAndSection (internal/review/unreviewed_test.go:45)
- brief text, sentence by sentence (l.224-516, 1071-1229, 1340-1380): TestReviewGatesRoundLine (internal/brief/review_gates_test.go:63), TestReviewGatesFollowMoved (internal/brief/review_gates_test.go:86), TestReviewGatesCodexLoopGate (internal/brief/review_gates_test.go:90), TestReviewGreen (internal/brief/review_green_test.go:45), TestReviewHead (internal/brief/review_head_test.go:53), TestReviewTail (internal/brief/review_tail_test.go:42), TestReviewRules (internal/brief/review_rules_test.go:38), TestHandoffRecorded (internal/brief/review_handoff_test.go:78), TestReviewBriefEntry (cmd/swarm/review_brief_test.go:51)
- the builder brief's codex and push lines (l.262-284): TestRules (internal/brief/rules_test.go:67)
- failed starts (l.581-698): TestStart (internal/reviewagent/start_test.go:193); a clash on 32 characters: TestNameClash (internal/agentnames/agentnames_test.go:99)
- wait review-<slug>, and --past: TestCommandReviewAgent (internal/waitagent/command_test.go:250), TestCommandReviewSlugBuilder (internal/waitagent/command_test.go:277), TestCommandIdle (internal/waitagent/command_test.go:290), TestMovedWaitPast (cmd/swarm/moved_wait_test.go:859)
- --next: TestNextMatchesBash (internal/reviewagent/next_test.go:8), TestRoundsRecorded (internal/review/rounds_test.go:133)
- --recheck: TestRecheckMatchesBash (internal/reviewagent/recheck_test.go:10), TestRecheckBounds (internal/reviewagent/recheck_test.go:14), TestRecheckMatchesTheAwk (internal/review/recheck_test.go:46)
- a queued findings tell: TestMovedTellQueuedTellEnds (cmd/swarm/moved_tell_test.go:629), TestMovedTellNudgeForms (cmd/swarm/moved_tell_test.go:950), TestClaim (internal/tellqueue/queue_test.go:281), TestLater (internal/tellqueue/queue_test.go:323)
- review --head and a moved head: TestHeadsRecorded (internal/review/heads_test.go:219), TestHeadsRefusesBadInput (internal/review/heads_test.go:240), TestMark (internal/review/mark_test.go:158), TestReviewMarkState (cmd/swarm/review_test.go:60), TestAfterPassMarksAHeadThatOnlyMergesTheBaseIn (internal/review/ready_test.go:96), TestMergesOnlyTakesCleanMerges (internal/merge/mergesonly_test.go:69), TestMergesOnlyWalkRefuses (internal/merge/mergesonly_test.go:90), TestMergesOnlyCarry (internal/merge/mergesonly_test.go:157), TestMergesOnlyEntryPrints (cmd/swarm/merges_only_test.go:33)
- fast-forward of a clean worktree, dirty refused (l.1473-1530): TestAtHeadMatchesBash (internal/reviewagent/athead_test.go:453), TestAtHeadStartAhead (internal/reviewagent/athead_test.go:502)
- pass file, grants' held line: TestPass (internal/review/pass_test.go:56), TestOnHead (internal/review/pass_test.go:64), TestGrant (internal/release/grant_test.go:372), TestProtectedHoldUnderMergeAgent (internal/merge/protectedhold_test.go:160)
- policy review: TestLineEveryRole (internal/policy/policy_test.go:14)
Left, in cmd/swarm/moved_review_agent_test.go (TestMovedReviewAgent...), on movedAgentsRig (cmd/swarm/moved_agents_test.go:106), which already has stub herdr, gh and claude, project proj, story s and its worktree. These are whole-program:
1. One `review-agent s <url>` start (l.225-237, 455-458, 483): the tab create call in s's worktree under the epic's label, agent start with review's model and effort, an agents.tsv row with role review, the brief file, an events line with round=1, .swarm/reviews/s.head, and an old findings file gone. Every `swarm.sh` call in the written brief names SWARM_PROJECT, but for `swarm.sh codex-review` and `swarm.sh findings` (l.1121-1126).
2. What the start feeds the brief (l.466-516), one table over the rig: a stacked PR gives the stacked note; an ok tell:findings line makes it round 2; `risk: high` leaves out the merge hold; `escalate_ladder` set adds the ladder lines.
3. `--recheck` with a green check whose pull_request workflow pr.yml has no run on the head (l.1004-1009): refuses with `CI on <sha7> has not finished: .github/workflows/pr.yml`, and changes no file under .swarm/reviews.
4. The brief's own commands (l.285-301, 809-930, 1197-1215): take each backquoted `swarm.sh` command out of the written brief, change only its placeholders, and run it from the review pane:
   - tell findings, `wait --stall --past` and --next each do their step. Under merge = agent, the brief's merge step with --head makes one gh merge call, with `--match-head-commit <head>`, and `wait review-s` returns idle once the pass file is there.
   - Both log-finding lines, run by sh from another folder with SWARM_PROJECT unset in the environment: each adds exactly one row to this project's .swarm/findings.tsv, one `fixed` and one `declined`, both by codex.
   - A push past the start head H1 before any findings (l.1231-1377): `wait-pr --head H2`, then --next, which prints round 1 again at H2, then the dropped-lines command it prints, then `review --head H2`. After it .swarm/reviews/s.head reads H2, the story is in review, and `_review-pass s <H1>` is no pass.
   - The PR's head one clean base merge ahead, on origin only (l.1498-1530): --next fast-forwards the clean worktree, prints the round again on that head and tells no one.
Left, in cmd/swarm/moved_review_head_test.go (TestMovedReviewHead...), whole-program, on movedMergeGatesNew (cmd/swarm/moved_merge_gates_test.go:77), whose fake gh has check runs, workflows, compare and threads. No Go test reaches reviewHeads or reviewCIHead (cmd/swarm/review.go:198, 249) today:
5. `review s --head <reviewed> <url>` when the PR's head has moved (l.1382-1470), one table: one clean base merge with green CI is taken (the `accepted:` line, a base-accepted event, the story in review, `_review-pass` passes on the new head); the same head with no pull_request run on it is refused as not finished; a head with a commit of the PR's own is refused. A refusal leaves the story as it was. TestMovedMergeGatesDroppedLines (cmd/swarm/moved_merge_gates_test.go:999) shows how to make the clone and the base merges.
Left, in internal/brief/review_commands_test.go, on the text ReviewBrief gives:
6. The kinds snippet (l.311-318), run by sh over a findings.tsv: only kinds with a fixed, escaped or pre-outcome row; with no log, nothing and no error.
7. The delivery-wait line (l.851-863), run by sh with an `ls` that renames f1.findings.sending.7.7 to .claimed before it lists, and a `sleep` that returns at once: it looks again and ends listing only the .sent mark.
Left, in internal/prqueue/kept_arm_test.go:
8. commands/swarm.md's `kept:` arm (l.1217-1228): starts one review agent, waits on it, reads `head moved:` and `stopped:` before a pass, reads each head again before a multi-PR review, and never tells findings or merges beside it.

Also in this PR:
- AGENTS.md:521-526, the paragraph on running this test in parts: remove it.
- Makefile:18-22: take the file out of SERIAL and out of the comment above it.
- tests/test_shard_test.sh:9-10 and :84-94: remove the check that this test's parts exist. Leave the part support in scripts/select_tests.py.

For every file above:
- Delete the bash file in this PR, with its Go tests in place. A helper under tests/ stays: others may source it.
- Leave its name in scripts/test-map.tsv and tests/select_tests_test.sh: the selector skips a test that is gone (#3173), and that test makes a stand-in for each name the map lists.
- Leave the names too in docs/port-leftovers/, board/, testdata/, tests/fixtures/ and tests/dropped_holds_cases*: they are records.
- Fold cases into tables. Write a stub program with writeExecutable, which holds ForkLock. A case that needs herdr sets HERDR_ENV=1 itself. Write no new SWARM_ name in a comment.
- macOS: a TestMoved test, in a moved_*_test.go file, runs on Linux on each PR and in the queue, and on macOS on main only. The other new tests run on macOS in the queue too, so keep them quick.

**Done when:**
- The bash files are gone: tests/review_agent_test.sh, tests/review_agent_part2_test.sh. `git grep` finds their names only in the records and files the scope leaves.
- The PR has a table with a row for each numbered case: its Go test, a break in the product, and the FAIL line of both the bash test and the Go test under that break, taken in a copy of the worktree before the bash file went.
- The PR names, for each Covered line, the Go test on main that holds it; no break is asked. A line whose Go test is gone, or does not check it, becomes a case.
- `make test TESTS=tests/test_shard_test.sh` passes with no parts check, and `make -n test` names no review_agent file.
- If the start stops writing .swarm/reviews/s.head, or passes round 1 whatever the log says, TestMovedReviewAgent goes red; the PR shows both FAIL lines.
- With reviewCIHead (cmd/swarm/review.go:249) made to answer green always, tests/review_agent_test.sh and TestMovedReviewHead both fail; the PR shows both.
- `go vet ./...`, the packages this PR changes under `go test`, and `scripts/select-tests.sh --run` all pass.
- The PR gives the seconds its new tests take by themselves, and the four go-checks-shard times on its head beside main's last run. No shard passes 5 min (they took 155-193 s on 2026-12-30).
