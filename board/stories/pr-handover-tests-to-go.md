---
kind: code
status: ready
epic: bash-tests-builds
port: true
depends_on: []
touches: [tests/review_test.sh, tests/review_held_test.sh, tests/handover_note_test.sh, tests/review_fail_lines_test.sh, tests/agent_labels_test.sh, internal/statusagents/rows_test.go, internal/watch/unread_runs_test.go, internal/brief/review_scope_test.go, internal/start/start_session_test.go, cmd/swarm/review_handover_test.go, cmd/swarm/watch_test.go:alarm comment]
estimate_lines: 305
---

# The bash tests of swarm.sh review and of status's agent rows are Go tests

**Scope:**

### tests/review_test.sh (993 lines)
Covered:
- review's status, prs, refusals, thread gate and held line: TestMark (internal/review/mark_test.go:158), TestHeadsRecorded (internal/review/heads_test.go:219), TestThreadsHoldOnlyAnOpenBotThread (internal/review/threads_test.go:119), TestThreadsReadFailsClosed (internal/review/threads_test.go:158); the command's own use of the thread gate is case 5
- next names the PR that waits: TestNextBoardStep (cmd/swarm/next_board_test.go:26)
- reconcile, and its pull of the board: TestBoardRecorded (internal/reconcile/board_test.go:274), TestBuildRecorded (internal/reconcile/build_test.go:307), TestPull (internal/boardpull/pull_test.go:187)
- claude's denied commands and SWARM_AGENT: TestClaudeFlagsDenyList (internal/agentenv/args_test.go:13), TestArgsSettingsMatchesBash (internal/agentenv/args_test.go:55); codex's flags: TestArgs (internal/codexstart/args_test.go:10), TestCodexArgs (internal/agentenv/args_test.go:88)
- who merges, in the builder brief: TestRules (internal/brief/rules_test.go:67); the fallback's checklist: TestChecklist (internal/brief/scope_test.go:61), TestFallbackBriefRecorded (internal/codexreview/fallback_test.go:325); the review brief's order: TestReviewBriefOrder (internal/brief/review_test.go:70), TestReviewBriefGates (internal/brief/review_test.go:98), TestReviewTail (internal/brief/review_tail_test.go:42)
- agent names and -done: TestFreeNameRetiresFinished (internal/agentnames/free_test.go:102), TestFreeNameRefusals (internal/agentnames/free_test.go:127), TestRetireSuffix (internal/agentnames/free_test.go:170)
- a start that fails or is retried: TestStartNotFound (internal/start/start_test.go:368), TestStartNotReady (internal/start/start_test.go:355), TestStartBusyTwice (internal/start/start_test.go:381), TestStartClaude (internal/start/start_test.go:181)
- findings' notes: TestFindingsPrintsEveryPart (internal/findings/findings_test.go:153)
- watch's scope, pages and waiting agents: TestWatchRescopeScopeReadPerPoll (cmd/swarm/watch_test.go:336), TestReadsCheckRuns (internal/watch/reads_test.go:219), TestHeadSaysEachLineAsBashDoes (internal/watch/heads_test.go:64), TestLoopSaysAWaitingAgentOnceAndAgain (internal/watch/loop_test.go:374), TestWaitingLines (internal/panes/waiting_test.go:30)
- tidy's panes: TestPanesList (internal/tidy/tidy_test.go:492), TestPanesYes (internal/tidy/tidy_test.go:507), TestTidyCmdListsThenYes (cmd/swarm/tidy_test.go:125); the review pane closed: TestReviewHandOverWaitsOnThisProcess (cmd/swarm/review_test.go:88)
Left:
1. internal/statusagents/rows_test.go: the row text of each state (internal/statusagents/statusagents.go:52-64, 360-385): empty, auth, waiting, retired, unknown, no session, gone, idle, busy, and a codex agent that is blocked. Then the count line. No Go test names the auth, gone or no-session text.
2. internal/watch/unread_runs_test.go: a failed check-runs read warns once for that PR, and the poll goes on (internal/watch/loop.go:366-378). After a read that succeeds, a new failure warns again.
3. internal/brief/review_scope_test.go: the review brief carries the scope sentence (brief.Scope) and no `Hold the PR to these` heading.
4. internal/start/start_session_test.go: a session id that cannot be had stops the start with no pane opened (internal/start/start.go:208).
### tests/review_held_test.sh (73 lines)
Covered: when a held record is written and dropped, and its text: TestMark (internal/review/mark_test.go:158), TestHeldRoundTripsAFullRecord (internal/review/held_test.go:15)
Left, cmd/swarm/review_handover_test.go:
5. A table of `reviewCmd` runs, in process, on reviewTestCall (cmd/swarm/review_test.go:20), where s1 depends on p1, with a stub gh and herdr on PATH. No Go test runs `review --head` with a thread open or a parent open:
   - a bot's open thread (tests/review_test.sh:820-824; reviewThreadsTestPage, cmd/swarm/review_threads_test.go:18, is such a page): refused, the thread named, s1 still ready;
   - threads gh cannot read (:825-829): refused, the failed read named, s1 still ready;
   - p1 open: the `held:` line, s1 blocked, and .swarm/review-held/s1 names the PR, the full head and p1; without --head, the same line and no record;
   - p1 done, with that record there: s1 in review and the record gone (reviewHold and reviewUnhold, cmd/swarm/review.go:263-286).
### tests/handover_note_test.sh (114 lines)
Covered:
- who gets the note and what it says: TestStoryRecorded (internal/conductornote/story_test.go:62), TestStoryWarns (internal/conductornote/story_test.go:96), TestNoteSent (internal/conductornote/note_test.go:77)
- no conductor, a herdr that cannot list, a tell that fails: TestNoteNoConductor (internal/conductornote/note_test.go:124), TestNoteHerdrCannotList (internal/conductornote/note_test.go:101), TestNoteTellFails (internal/conductornote/note_test.go:195)
- no note for a held story, an epic or merge = agent: TestMark (internal/review/mark_test.go:158)
Left, in the same cmd/swarm file:
6. reviewNote (cmd/swarm/review.go:291-311): SWARM_AGENT decides that the conductor's own review sends none, a story with no epic notes the backlog conductor by its full name, a warning goes to stdout, and a failed tell leaves review at exit 0.
### tests/review_fail_lines_test.sh (122 lines)
Covered: the missing FAIL lines, and where the brief puts them: TestFailLines (internal/reviewagent/faillines_test.go:48), TestFailLinesInto (internal/reviewagent/faillines_test.go:97), TestFailLinesGreenStep (internal/reviewagent/faillines_test.go:112)
Left, in the same cmd/swarm file:
7. reviewAgentWire.brief (cmd/swarm/review_agent.go:421-428) puts FailLines for the PR into the brief. Swap the package variable reviewAgentHost for a host whose diff adds a test the body has no FAIL line for, and call .brief.
### tests/agent_labels_test.sh (97 lines)
Covered: where's labels and its failed lists: TestPaneWhere (internal/panes/records_test.go:114), TestPaneWhereLists (internal/panes/records_test.go:341), TestWhereFailedLists (cmd/swarm/where_test.go:100); one read of each list: TestStatusDepsInsideHerdr (cmd/swarm/status_test.go:230); another project's pane: TestReportNoneOpen (internal/statusagents/statusagents_test.go:194)
Left, in the internal/statusagents file of case 1:
8. Rows with real workspace and tab lists: two projects that each have an agent s1 get their own pane, workspace and tab. With no list of its own a row takes both from the pane list; with every list failed it reads `workspace -, tab t1 (w1:t1)`. Every statusagents test passes empty lists today.

Also in this PR:
- cmd/swarm/watch_test.go:311: the comment names review_test.sh; reword it. Leave tests/epic_briefs_test.sh:187, which builder-brief-tests-to-go deletes.

For every file above:
- Delete the bash file in this PR, with its Go tests in place. A helper under tests/ stays: others may source it.
- Leave its name in scripts/test-map.tsv and tests/select_tests_test.sh: the selector skips a test that is gone (#3173), and that test makes a stand-in for each name the map lists.
- Leave the names too in docs/port-leftovers/, board/, testdata/, tests/fixtures/ and tests/dropped_holds_cases*: they are records.
- Fold cases into tables. Write a stub program with writeExecutable, which holds ForkLock. A case that needs herdr sets HERDR_ENV=1 itself. Write no new SWARM_ name in a comment.
- macOS: the new tests run there in the merge queue and on main, as every package's do, so keep them quick.

**Done when:**
- The bash files are gone: tests/review_test.sh, tests/review_held_test.sh, tests/handover_note_test.sh, tests/review_fail_lines_test.sh, tests/agent_labels_test.sh. `git grep` finds their names only in the records and files the scope leaves.
- The PR has a table with a row for each numbered case: its Go test, a break in the product, and the FAIL line of both the bash test and the Go test under that break, taken in a copy of the worktree before the bash file went.
- The PR names, for each Covered line, the Go test on main that holds it; no break is asked. A line whose Go test is gone, or does not check it, becomes a case.
- With the FailLinesInto call taken out of cmd/swarm/review_agent.go:427, tests/review_fail_lines_test.sh and the new cmd/swarm test both fail; the PR shows both.
- With `s.unread[key] = true` taken out of internal/watch/loop.go, tests/review_test.sh and the new internal/watch test both fail; the PR shows both.
- With the Threads reader in the review entry (cmd/swarm/review.go:116) made to find none open, tests/review_test.sh and cmd/swarm/review_handover_test.go both fail; the PR shows both.
- `go vet ./...`, the packages this PR changes under `go test`, and `scripts/select-tests.sh --run` all pass.
- The PR gives the seconds its new tests take by themselves, and the four go-checks-shard times on its head beside main's last run. No shard passes 5 min (they took 155-193 s on 2026-12-30).
