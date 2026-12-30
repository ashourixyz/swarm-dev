---
kind: code
status: ready
epic: bash-tests-reports
port: true
depends_on: []
touches: [tests/finished_test.sh, tests/events_tail_stall_test.sh, tests/events_test.sh, tests/optimise_test.sh, tests/live_logs_test.sh:the events_test run, internal/finished/finished_test.go, cmd/swarm/next_finished_test.go, cmd/swarm/events_command_test.go, cmd/swarm/optimise_ci_test.go, bin/readonly/README.md, docs/port/README.md:tests/readonly line, AGENTS.md:events_test lines]
estimate_lines: 305
---

# The event log, finished stories and optimise are tested in Go, and their four bash tests are gone

**Scope:**

Four files, 987 lines. Cases go to internal/finished and cmd/swarm.

tests/finished_test.sh (143). Covered, delete: a slug finished twice counts once, in its newest deletion's epic (TestSlugCountsOnce, internal/finished/finished_test.go:88); a commit that names story/<slug> (TestSubjectRules :191); an after: story never counts in its epic (TestGraphNamedCases, internal/graph/graph_test.go:241, row 'a deleted after: story is not' :267). Left, one table in finished_test.go over newRepo, write, drop and rows (:20-81), with the cases of tests/finished_test.sh:75-140; give rows an events path, as it passes a missing file today (:70):
- own work: a code file, board/operations.md and board/README.md.bak count; hld/, .obsidian/ and a root note alone do not. Break: count hld/.
- a bookkeeping subject (board/, close/, epic/) with code is not own work; then events decide: finish ok and reconcile 'ok (finished' count, finish failed does not. Break: read any finish line as ok.
- a deleted file whose status was done or review, or that listed prs, counts; a re-scope does not; a slug added again is open. Break: skip the status read.

tests/events_tail_stall_test.sh (84). Covered, delete: a ` ~~ k=v` tail changes nothing in the stall rule, a tell or the finished reader (TestTailedEventsSameStallAges, internal/stall/events_tail_test.go:86; TestTailedOkTellIsSignOfLife :114; TestFinishedHereNewlines, internal/finished/finished_test.go:234; TestOutcomeScanModule, internal/eventsoutcome/scan_test.go:272). Left: Rows itself counts a story off the board whose finish line is ok with a tail, and not one whose finish failed: two rows of the table above. Break: compare the outcome to "ok" whole.
And next hands events.tsv to Rows (Events, internal/graph/graph.go:383), which no test shows: new cmd/swarm/next_finished_test.go, in process on nextArmsSetup (next_arms_test.go:55). Two active epics each have one story, deleted in a commit 'board: tidy'; events.tsv has a reconcile 'ok (finished ...)' with a ` ~~ k=v` tail for the first and a failed finish for the second. next's first line is 'conduct <first>' and, once the first has a conductor report, 'plan-epic <second>'. It also stands for finished_test.sh's 'a built epic goes to conduct, an unbuilt one to planning'. Break: drop Events at graph.go:383.
tests/events_tail_helpers.sh stays: other tests source it.

tests/events_test.sh (462). Covered, delete: each command's line (TestLogged, internal/cmdevent/cmdevent_test.go:78; TestStart :109), the die line as outcome (TestEnd :220), interrupted (TestInterrupted :263), the 5 fields and version= (TestLines, internal/events/events_test.go:63; TestVersionText :169; TestNewVersioned :206), read-only commands and what main writes (TestMainLogsTheDispatchedCommand, cmd/swarm/main_test.go:198; TestIsReadOnly, readonly_test.go:65; TestReadOnlyNamesAreEntries :32), TERM (TestMainLogsASignal, main_test.go:317), pane-closed (TestCloseEntriesCloseAPane, close_entries_test.go:34), unblock (TestUnblock, internal/unblock/unblock_test.go:237), when story writes escalate (TestBuildEscalate, internal/story/build_test.go:449), escalated (TestCloseEscalatesAnEscalateBuild, cmd/swarm/close_test.go:294), drop's refusals (TestDropRefusals, drop_test.go:47), decline-only d1 to d8 (TestRoundsRecorded, internal/review/rounds_test.go:133; TestDeclineOnlyRoundRecorded :151). A TERM to wait stays held by tests/wait_signals_test.sh, or by the Go test that replaced it. Gone: planted DIE_FILE and SWARMDEV_FIELDS_FILE names nothing in bin/, cmd/ or internal/ reads. Dropped on purpose: RO_EXPECTED and the match of bin/readonly to tests/readonly, a second copy of a list; TestReadOnlyNamesAreEntries and TestIsReadOnly hold the reader. Left, new cmd/swarm/events_command_test.go:
- a .swarm that cannot be written never fails a logged command and logs nothing (mainLogged, main.go:181-183). Break: return Append's error.
- the Event story is given (storyDeps, story.go:192) writes 'escalate <slug> <pane> ok (attempt 3)' to events.tsv, as TestBuildEscalate runs over a fake. Break: an Event that writes nothing.
tests/live_logs_test.sh:77-78 runs events_test.sh. If that file is still on main, take out those two lines, the block at :116 that prints their output and the header's mention (:9-12); its other checks stay as they are. bin/readonly/README.md:7 and docs/port/README.md:122 tell a builder to add an empty file in tests/readonly/: drop that. Leave tests/readonly/ itself to bash-tools-out.

tests/optimise_test.sh (298). Covered, delete: each finding's rule and text (internal/optimise/optimise_test.go: TestClashFindings :26, TestHoldFindings :68, TestLocalFindings :118, TestSettingFindings :162, TestParseWorkflow :192, TestCIFindings :258, TestFindingsRankWorstFirst :322, TestStory :338, TestFileTimes :351), --file's forms (TestOptimiseArguments, cmd/swarm/optimise_test.go:15; TestOptimiseFileNoFix, optimise_work_test.go:83). Left: optReader (cmd/swarm/optimise.go:168-620) has no test. optimiseCmd(c, host, repo) (:56) takes its gh, so a fake iface.CodeHost that answers by argument serves, with no program. New optimise_ci_test.go:
- required checks from rules and from classic protection together; a 403 on protection gives a skipped: line and the ruleset's checks still print. Break: stop at the 403.
- a second page of jobs is read; attempts 1 and 2 of a rerun give the flaky check; a gh that lacks --allow-escape-sequences reads the logs without it. Break: read page 1 alone.
- a queue seen only in GraphQL's mergeQueue still gives the never-runs-on-merge_group line; an unreadable workflow file gives a skipped: line and no such line.
- a repo moved from old/r to o/r joins its PRs; two real repos give no false hold. Break: treat both as one.
- no records print the no-finding line alone, and a run without --file writes nothing.
- --file 3,4 writes two later stories in one board PR (board-pr start and open are c.swarm calls: a stub bin/swarm.sh); --file 99 is refused with 'there is no finding 99: it printed N'. Break: write status: ready.

How. Bash files are deleted only in this PR, with their Go tests in place. Standard library only: go.mod has no testify. Prefer the in-process test named here to one that starts the program. Start each helper's name in a new test file with the file's subject, as other PRs add files to the same package. A stub program is written with writeExecutable (cmd/swarm/main_test.go:59), under ForkLock. A cmd/swarm test that starts the whole program or waits over 1 s goes in a new moved_<subject>_test.go and is named TestMoved<Subject>..., so the merge queue's macOS run skips it; no other test has that prefix (AGENTS.md:553). Breaks are made on a worktree copy with no .git. A bug a move turns up is filed on its own, not fixed here. Leave scripts/test-map.tsv and tests/select_tests_test.sh alone: the selector skips a listed test that is gone (#3173). Line numbers are those of main with #3162 and #3172 in.

Text that names a deleted file: change it outside tests/ to name the Go test, in the lines given. Leave comments in tests/ helpers and fixtures: bash-tools-out and speed-run-out delete those files. The lines: AGENTS.md:427 and :506-508, bin/readonly/README.md:7, docs/port/README.md:122.

**Done when:**
- git ls-files tests/finished_test.sh tests/events_tail_stall_test.sh tests/events_test.sh tests/optimise_test.sh prints nothing.
- git grep -nE '(^|[^a-z_])(finished|events_tail_stall|events|optimise)_test\.sh' -- ':!board' ':!docs/port-leftovers' ':!scripts/test-map.tsv' ':!tests' ':!*testdata*' prints only internal/optimise/clash_test.go:36, whose text is a recorded event.
- go test -count=1 -v -run 'Finished|Rows|NextFinished|EventsCommand|OptimiseCI' ./internal/finished ./cmd/swarm passes and lists each new test.
- The PR body has one row for each moved case and each wiring test (the breaks above, one for each bullet at least): the break in the product code, and the FAIL lines of the bash test and of the Go test under that same break.
- The PR body lists each covered case of each bash file, one row a case, with the Go test that holds it (name and file:line), and each case with nothing left to check, with the grep that shows it.
- The PR body gives each new test's own seconds (go test -v), and the times of the go-checks-shard and go-checks-main jobs on this PR's head beside main's last run. No package's tests pass 5 min in one of them.
- If tests/live_logs_test.sh is on main: make test TESTS=tests/live_logs_test.sh JOBS=1 passes.
