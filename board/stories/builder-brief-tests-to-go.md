---
kind: code
status: ready
epic: bash-tests-builds
port: true
depends_on: []
touches: [tests/epic_briefs_test.sh, tests/guard_forms_test.sh, tests/epic_goal_test.sh, tests/restart_test.sh, tests/test_shard_test.sh:SLOW names, Makefile:SLOW, docs/reference-merging.md:the guard forms test, internal/brief/story_rules_test.go, internal/brief/guard_forms_test.go, cmd/swarm/moved_story_start_test.go, cmd/swarm/moved_restart_test.go, internal/eventreads/restart_line_test.go, internal/review/rounds_restart_test.go, internal/goal/goal_test.go:SendMax comment, internal/restart/start_test.go:header comment]
estimate_lines: 325
---

# The bash tests of the builder brief, its goal and a restart are Go tests

**Scope:**

### tests/epic_briefs_test.sh (640 lines)
Covered:
- load, mutation, draft, base-merge, push, stop-run, select-tests and codex-skip text: TestRules (internal/brief/rules_test.go:67), TestDraftRule (internal/brief/story_test.go:258), TestStoryBriefPushesFirst (internal/brief/story_test.go:216)
- conductor briefs in each merge mode: TestConductBriefRecorded (internal/brief/conduct_test.go:102), TestConductRulesRecorded (internal/brief/conduct_rules_test.go:56), TestConductMergeRecorded (internal/brief/conduct_merge_test.go:55), TestConductStopRules (internal/brief/conduct_stop_test.go:35)
- trailers, sign_commits, project rules, Go siblings: TestConfigTrailers (internal/brief/story_test.go:274), TestStoryBriefTail (internal/brief/story_test.go:163), TestStoryBriefSiblings (internal/brief/story_test.go:192), TestStoryBriefWarns (internal/brief/story_test.go:245), TestProjectRulesAsBashPrintedThem (internal/brief/project_test.go:70)
- the review brief carries no checklist line: TestChecklist (internal/brief/scope_test.go:61), TestReviewBriefReads (internal/brief/review_test.go:118)
- sonnet_share, escalate_after, attempts, kind: verify: TestRole (internal/story/story_test.go:321), TestRoleRefused (internal/story/story_test.go:357); builder_subagent_model: TestClaudeFlagsSubagentModel (internal/agentenv/args_test.go:34)
Left, internal/brief/story_rules_test.go:
1. Four sentences of internal/brief/story.go:69-77 that no Go test names: read the header comment again before the push; run a long test run in the background; push what is ready; and, for a branch past its checkout, `git pull --ff-only origin story/<slug>`.
2. rules.md has at least 15 rules, each with a Why, and the 15 phrases the bash names.
3. Tagged rules only are taken from AGENTS.md, CLAUDE.md and .claude/CLAUDE.md; a CLAUDE.md that links to AGENTS.md reaches the brief once; a file with no final newline does not run into the next.
4. The bash file's pins of docs/method.md, docs/reference*.md and commands/swarm.md, as rows of one table.
### tests/guard_forms_test.sh (178 lines)
Covered: what the guard refuses, given a command: TestMergeRules (internal/guard/mergerules_test.go:59), TestLossrulesCdFromOutside (internal/guard/lossrules_test.go:335), TestPathHashTestdataCoversItsCases (internal/pathhash/pathhash_test.go:46)
Left, internal/brief/guard_forms_test.go: no Go test gives the guard what a brief says.
5. For the builder's brief (both merge settings), the review agent's and both conductors', take the guard rule out of the text and list its backquoted forms. They are exactly the ones the bash lists for that brief (l.75-95). Fill the placeholders (l.105-118) and give each to the guard's rules (guard.Rules, internal/guard/rules.go:67): `cd <dir>; <command>` is refused, the others pass, and the delete by variable is not a guard matter. A brief with no guard rule fails the test. The text pins of l.135-142 and the backlog conductor's inbox name (l.167) are rows beside it.
6. The review brief's three `wait --stall --past` commands, each naming the project, pass the guard (l.151-158). So does a lone `swarm.sh merge`; one joined to another command, merge text in a gh api comment and merge text sent to a file are refused (l.170-178), unless TestMergeRules already has the form.
### tests/epic_goal_test.sh (292 lines)
Covered:
- the condition and how Done when is read: TestCondition (internal/goal/goal_test.go:46), TestConditionDoneWhen (internal/goal/goal_test.go:60)
- /goal sent on one line, its size limit in characters: TestMessage (internal/goal/goal_test.go:94), TestSendTypesTheMessage (internal/goal/send_test.go:52), TestPreflightSendMax (internal/goal/goal_test.go:110), TestPreflightCountsCharacters (internal/goal/goal_test.go:132)
- a refused, pasted or missing goal: TestSend (internal/goal/send_test.go:63); the session log's goal entry: TestEntry (internal/goalentry/goalentry_test.go:111); send-goal over a real log: TestMovedWaitTellGoal (cmd/swarm/moved_wait_test.go:1449)
- goal off, goal on, and a refusal before any start: TestBuildGoal (internal/story/build_test.go:434), TestBuildRefusals (internal/story/build_test.go:302)
Left, cmd/swarm/moved_story_start_test.go (TestMovedStoryStart...), whole-program, on movedAgentsRig (cmd/swarm/moved_agents_test.go:106). No Go test runs a successful `swarm.sh story` today: cmd/swarm/story_test.go:14 holds refusals only, and TestBuildGoal runs over fakes.
7. With goal on, `swarm.sh story <slug>` for a fresh ready story with a `repo:` of its own: the worktree on story/<slug>, one agent start, an agents.tsv row with its role, model and effort, and the brief. Then .goal.md and one `/goal` prompt, whose condition names the board's story file, the one the brief's Implement line names, and holds brief.ReplySentence (storyDeps and storyWire.goal, cmd/swarm/story.go:159 and :321-330). movedAgentsQuick (cmd/swarm/moved_agents_test.go:645) writes the session log's goal entry.
### tests/restart_test.sh (290 lines)
Covered:
- refusals, manual mode, the lock: TestRestart (internal/restart/restart_test.go:60), TestRestartStopFreesTheLock (internal/restart/restart_test.go:83)
- a session reopened, refused, late: TestResumeReopens (internal/restart/start_test.go:165), TestResumeRefusedTwice (internal/restart/start_test.go:181), TestResumeReportRefused (internal/restart/start_test.go:191), TestResumeLate (internal/restart/start_test.go:208), TestRecordedCurrent (internal/restart/recorded_test.go:15)
- a fresh builder: TestFreshRuns (internal/restart/start_test.go:239), TestFreshManual (internal/restart/start_test.go:256), TestFreshNotTakenUp (internal/restart/start_test.go:278)
- review_round after a kept close: TestRoundsRecorded (internal/review/rounds_test.go:133)
Left:
8. cmd/swarm/moved_restart_test.go (TestMovedRestart...), whole-program, on movedAgentsRig (cmd/swarm/moved_agents_test.go:106): a recorded session reopens in the epic's tab, reports --agent-session-id and adds no agents.tsv row; a one-off with no session starts fresh in its own tab and adds one. Each logs one restart line, and the next `next` says nothing of the story. A restart while .swarm/locks/step-up-s/pid names a live process is refused, starts nothing and leaves that lock (l.236-241; TestRestart's lock is a bool).
9. internal/eventreads/restart_line_test.go: BuildStarted (internal/eventreads/eventreads.go:47) gives the same time before and after a restart line. internal/review/rounds_restart_test.go says the same of review.Rounds (internal/review/rounds.go:54): a file of its own, as another epic's story edits rounds_test.go.

Also in this PR:
- docs/reference-merging.md:1360 names tests/guard_forms_test.sh: name the Go test.
- Makefile:32-35: take epic_briefs_test out of SLOW and its comment. tests/test_shard_test.sh:6 and :38: the same.
- Comments in internal/goal/goal_test.go:13 and internal/restart/start_test.go:17: drop the bash names. Leave tests/no_agent_test.sh:306: bash-tests-lead deletes that file.

For every file above:
- Delete the bash file in this PR, with its Go tests in place. A helper under tests/ stays: others may source it.
- Leave its name in scripts/test-map.tsv and tests/select_tests_test.sh: the selector skips a test that is gone (#3173), and that test makes a stand-in for each name the map lists.
- Leave the names too in docs/port-leftovers/, board/, testdata/, tests/fixtures/ and tests/dropped_holds_cases*: they are records.
- Fold cases into tables. Write a stub program with writeExecutable, which holds ForkLock. A case that needs herdr sets HERDR_ENV=1 itself. Write no new SWARM_ name in a comment.
- macOS: a TestMoved test, in a moved_*_test.go file, runs on Linux on each PR and in the queue, and on macOS on main only. The other new tests run on macOS in the queue too, so keep them quick.

**Done when:**
- The bash files are gone: tests/epic_briefs_test.sh, tests/guard_forms_test.sh, tests/epic_goal_test.sh, tests/restart_test.sh. `git grep` finds their names only in the records and files the scope leaves.
- The PR has a table with a row for each numbered case: its Go test, a break in the product, and the FAIL line of both the bash test and the Go test under that break, taken in a copy of the worktree before the bash file went.
- The PR names, for each Covered line, the Go test on main that holds it; no break is asked. A line whose Go test is gone, or does not check it, becomes a case.
- With `cd <dir> || exit 1 &&` changed to `cd <dir>;` in the builder brief's guard rule, tests/guard_forms_test.sh and the new internal/brief test both fail; the PR shows both.
- With SendGoal in storyDeps (cmd/swarm/story.go:159) made to send nothing, tests/epic_goal_test.sh and TestMovedStoryStart both fail; the PR shows both.
- `make test TESTS="tests/test_shard_test.sh tests/doc_check_test.sh"` passes.
- `go vet ./...`, the packages this PR changes under `go test`, and `scripts/select-tests.sh --run` all pass.
- The PR gives the seconds its new tests take by themselves, and the four go-checks-shard times on its head beside main's last run. No shard passes 5 min (they took 155-193 s on 2026-12-30).
