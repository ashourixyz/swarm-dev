---
kind: code
status: ready
epic: bash-tests-reports
port: true
depends_on: []
touches: [tests/status_merge_rows_test.sh, tests/status_section_budget_test.sh, tests/status_section_times_test.sh, tests/status_states_test.sh, tests/report_deadline_test.sh, tests/swarms_test.sh, tests/herdr_big_lists_test.sh, tests/usage_estimate_test.sh, cmd/swarm/next_reads_rows_test.go, cmd/swarm/moved_reports_test.go:TestMovedReportsStatusTimeLimit, cmd/swarm/status_times_test.go, cmd/swarm/status_rows_test.go, cmd/swarm/moved_status_deadline_test.go, cmd/swarm/readonly_test.go:TestIsReadOnly, cmd/swarm/lead_wait_usage_test.go, internal/statusagents/statusagents_test.go:usage limit row, internal/usage/usage_test.go:usage_estimate_test comment, AGENTS.md:report_deadline_test line]
estimate_lines: 330
---

# Status, swarms and the usage line are tested in Go, and their eight bash tests are gone

**Scope:**

Eight files, 1,169 lines. Cases go to cmd/swarm, one row to internal/statusagents.

tests/status_merge_rows_test.sh (70). Covered, delete: the tags protected path, dropped base lines and costs money, the plain row and an epic's row (TestMergeRowsSelf, internal/next/mergerows_test.go:79; TestNextBoardRows, cmd/swarm/next_board_test.go:78; TestMovedMergeGatesHeldPRs, moved_merge_gates_test.go:1805). Left: nextReadsRowsSelf and nextReadsRowsWhys (cmd/swarm/next_reads_rows.go:138-190) have no test. New next_reads_rows_test.go, one table over nextReadsRowsSelf's answer and the row printed:
- merge = agent: a reviewed story with one PR has no row; with two PRs it keeps it. Break: len(prs) > 1 to > 2.
- merge = human under an agreed HLD that grants merge: no row; with costs: money, the tagged row stays. Break: ignore the grant.
- a merge line 'held: ...' since the review keeps the row. Break: skip MergeRefused.
- a story on the board that cannot be read: the costs walk fails closed, so the row says costs money. Break: read the failure as no cost.

tests/status_section_budget_test.sh (170). Covered, delete: quick stubs print every section; a cut pane list skips Stacked, Waiting on you and Next; a slow Stacked skips the two after it (TestMovedReportsStatusTimeLimit, cmd/swarm/moved_reports_test.go:181; TestStatusDepsDeadline, status_test.go:321; TestReportAsBashPrinted, internal/status/report_test.go:145). Left: Stacked still prints its heading and its child's row when its gh read is cut: one more assertion in the gh case of TestMovedReportsStatusTimeLimit. Break: drop the rows of a cut read.

tests/status_section_times_test.sh (92). Covered, delete: the time: lines, their order and total, and the same stdout without them (TestReportAsBashPrinted). Left: SWARM_REPORT_TIMES=1 turns them on, unset or 0 leaves them off (nextReportTimes, cmd/swarm/next.go:294, read at status.go:98): one test of the status entry in new status_times_test.go. Break: Times: false at status.go:98.

tests/status_states_test.sh (149). Covered as rules, delete: an agent list that is no JSON (TestReportOddLists, internal/statusagents/statusagents_test.go:137); a conductor between turns, or working under a live make test (TestReportBetweenTurns :224); next's why for it (TestStepReleaseBehindWait, internal/next/step_test.go:241). Left, one row in statusagents_test.go: an idle agent under the usage-limit waiting line is idle (statusagents.go:250). Break: drop the state check on that line.
And the wiring, in new cmd/swarm/status_rows_test.go: every status fixture lists no pane (cmd/swarm/status_test.go:32), so no test shows these rows reach status. One test on statusTestSetup and fx.run (status_test.go:76, :129), with a herdr stub that lists panes w:p1 and w:p2:
- a working agent whose pane shows the usage-limit dialog is usage-limit. Break: skip the branch at statusagents.go:250.
- a conductor herdr reads done, whose session claude lists busy with only its swarm.sh watch live, is 'idle: between turns, only its own swarm.sh wait or watch runs'; betweenLog in statusagents_test.go shows the session log. Break: Sessions: "" at cmd/swarm/status.go:220.
- an agent list that is no JSON prints 'herdr gave no agent list'. Break: read a garbled list as an empty one.
Gone: the graph-forms half, about :95-149, checks that status survives a failing `_reader` form, and no Go code starts `_reader` now (its only use is its registration, cmd/swarm/reader.go:30).

tests/report_deadline_test.sh (275). Covered, delete: a read in time; a cut read, named, and what is due after it skipped; the deadline is the report's (TestMovedReportsStatusTimeLimit; TestStatusDepsDeadline; TestStatusDepsWindowBeforeSnapshot, status_test.go:390); a slow claude (TestStatusDepsClaudeDeadline :343); TERM during herdr's or claude's list (TestStatusCmdSignalEndsRead, status_cmd_test.go:113; TestStatusCmdBridgeCancel :153); next names its cut reads (TestMovedWatchNextCutReads, moved_watch_next_test.go:1240). Left, new moved_status_deadline_test.go, on the built program with a 3 s deadline:
- status piped to a reader that has gone leaves no skip file (status_cmd.go:17 ignores SIGPIPE). Break: do not ignore it.
- a TERM after a read was cut, during the upgrade line's ps, exits 143, leaves no skip file and no ps. Break: skip the report's cleanup in the catch.
- herdr's pane list that exits 3 at once is a failed read, 'Agents: herdr gave no pane list, so their states are not available', and nothing is named as cut: in process. Break: name it as skipped.

tests/swarms_test.sh (155). Covered, delete: which workspaces and agents each lead lists (TestSwarmsMatchesTheBash, internal/swarms/swarms_test.go:109; TestSwarmsHashesTheDirsPath, cmd/swarm/swarms_test.go:171; TestSwarmsBoardFromHome :183); each list read once, no arguments, failed and cut lists, the 30 s bound (TestSwarmsReadsEachListOnceInOrder :90; TestSwarmsTakesNoArguments :120; TestSwarmsCutAndFailedLists :130; TestSwarmsBoundDefaultsTo30 :105). Left: swarms logs no event line: a "swarms": true row in TestIsReadOnly (readonly_test.go:65). Break: take swarms out of readOnly.

tests/herdr_big_lists_test.sh (98), gone, no new Go: it checks that no reader passes herdr's pane list to a program as an argument or variable. tidy, status, swarms and the lead's label now read it in process (internal/adapter/herdr/lists.go:14), and cmd/swarm/tidy*.go, swarms.go, lead_rename.go and status*.go start no program with it. Show that grep in the PR; if one does, keep the case as a TestMoved test and say so.

tests/usage_estimate_test.sh (160). Covered, delete: the estimate (TestEstimateCalibrated, internal/usage/usage_test.go:122; TestEstimateUncalibrated :135; TestEstimateReadingEdges :146; TestEstimateSkips :160; TestReadReading :172), the usage: line (TestWarnAtTheReset :208; TestWarnLine :229; TestWarnHolds :251; TestWarnAtFloored :283), a hung estimate (TestLeadWaitUsageCutAtItsBound, cmd/swarm/lead_wait_test.go:404). Left: leadWaitWire.usage (lead_wait.go:550-562) hands the projects folder, usage_warn_percent, SWARM_USAGE_EVERY and the reading file to the estimate and prints its line: new lead_wait_usage_test.go over a small log. Break: hand on an empty reading path.

How. Bash files are deleted only in this PR, with their Go tests in place. Standard library only: go.mod has no testify. Prefer the in-process test named here to one that starts the program. Start each helper's name in a new test file with the file's subject, as other PRs add files to the same package. A stub program is written with writeExecutable (cmd/swarm/main_test.go:59), under ForkLock. A cmd/swarm test that starts the whole program or waits over 1 s goes in a new moved_<subject>_test.go and is named TestMoved<Subject>..., so the merge queue's macOS run skips it; no other test has that prefix (AGENTS.md:553). Breaks are made on a worktree copy with no .git. A bug a move turns up is filed on its own, not fixed here. Leave scripts/test-map.tsv and tests/select_tests_test.sh alone: the selector skips a listed test that is gone (#3173). Line numbers are those of main with #3162 and #3172 in.

Text that names a deleted file: change it outside tests/ to name the Go test, in the lines given. Leave comments in tests/ helpers and fixtures: bash-tools-out and speed-run-out delete those files. The lines: AGENTS.md:416, internal/usage/usage_test.go:92.

**Done when:**
- git ls-files tests/status_merge_rows_test.sh tests/status_section_budget_test.sh tests/status_section_times_test.sh tests/status_states_test.sh tests/report_deadline_test.sh tests/swarms_test.sh tests/herdr_big_lists_test.sh tests/usage_estimate_test.sh prints nothing.
- git grep -nE '(^|[^a-z_])(status_merge_rows|status_section_budget|status_section_times|status_states|report_deadline|swarms|herdr_big_lists|usage_estimate)_test\.sh' -- ':!board' ':!docs/port-leftovers' ':!scripts/test-map.tsv' ':!tests' ':!*testdata*' prints nothing.
- go test -count=1 -v -run 'NextReadsRows|StatusTimes|StatusRows|MovedReportsStatusTimeLimit|MovedStatusDeadline|IsReadOnly|LeadWaitUsage|ReportUsageLimit' ./cmd/swarm ./internal/statusagents passes and lists each new test.
- The PR body has one row for each moved case and each wiring test (the breaks above, one for each bullet at least): the break in the product code, and the FAIL lines of the bash test and of the Go test under that same break.
- The PR body lists each covered case of each bash file, one row a case, with the Go test that holds it (name and file:line), and each case with nothing left to check, with the grep that shows it.
- The PR body gives each new test's own seconds (go test -v), and the times of the go-checks-shard and go-checks-main jobs on this PR's head beside main's last run. No package's tests pass 5 min in one of them.
