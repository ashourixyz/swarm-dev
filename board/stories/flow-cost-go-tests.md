---
kind: code
status: ready
epic: bash-tests-reports
port: true
depends_on: []
touches: [tests/cost_test.sh, tests/flow_totals_test.sh, tests/model_fit_test.sh, tests/rework_test.sh, tests/outcomes_test.sh, internal/sections/flow_cost_test.go, internal/sections/flow_epic_totals_test.go, internal/sections/flow_model_fit_test.go, internal/sections/flow_rework_notice_test.go, internal/outcomes/report_test.go:ReworkSince, cmd/swarm/moved_outcomes_roles_test.go, internal/report/logs_compare_test.go:cost_test comment, internal/report/moved_checks_test.go:model_fit_test comments, internal/report/rework_compare_test.go:rework_test comments, internal/report/fixes_compare_test.go:rework_test comment]
estimate_lines: 335
---

# Flow cost, model fit and rework, and the outcomes report, are tested in Go, and their five bash tests are gone

**Scope:**

Five files, 1,189 lines. Nearly all cases go to internal/sections, one to internal/outcomes and one to cmd/swarm. Each section is a function flow<Name>(in Input) int, tested in process with no program: copy TestFlowRunTimesSkipsAndFails (internal/sections/flow_run_times_test.go:13). args has len(FlowKeys) entries: [0] since, [1] until, [2] epic, [4] events path, [5] findings path. The store is eventsStore over fstest.MapFS (retro_events_test.go:44), whose write methods are nil, so a section that writes panics. outcomes' rows go in as TSV through env[envRows] (flow_reviewers_test.go:34-80). One table per section: input rows, args, the whole expected text.

tests/cost_test.sh (247). Covered, delete: a bad flag, date or extra argument is refused (TestFlowEntryStops, cmd/swarm/flow_test.go:11); step-up pairing, ended outcome and the reach table's rule (TestRungs, internal/flowcost/rungs_test.go:64). New flow_cost_test.go; the store also needs Glob and the session logs (flow_cost.go:225):
- a row's price per model; a message logged twice counts once; cache reads are priced; codex is listed, not priced; an agent older than --since is left out; the total row. Break: drop the dedupe.
- the --until window and the --epic note. Break: ignore until.
- .swarm/sessions *.jsonl.gz copies: one copy per session, the live log wins. Break: read both.
- a session no agent row lists is the lead's from its first timestamp's local day (UTC against Paris); one with no timestamp counts only without --since. Break: use the UTC day.
- the calling pane's own session, args[10] (lead; flow_cost.go:213-222): a session agents.tsv names is not a lead too; the lead's session is left out of a window it did not start in; in the window it counts once, though its log is in the project's folder as well. Break: drop !named[lead].
- a split-critic row apart from critic and from a builder named split-critic.
- the per-rung block: tokens and $ cells, '-' for a rung with no log, outcomes, the share table, the --until trim.

tests/flow_totals_test.sh (98), nothing covered. New flow_epic_totals_test.go: per-epic cost with its 'not in the logs' note, start_to_pr and pr_to_merge medians that skip empty cells, the merged PR share, the window's all row; --epic prints that epic's row alone and the 55% baseline line. Break: count an empty cell as 0.

tests/model_fit_test.sh (326). Covered, delete: which PR texts fix a PR (TestFixesPRMatchesPython, internal/report/fixes_compare_test.go:115); a release PR fixes nothing (TestReworkMatchesPython, rework_compare_test.go:336); an unparsed mergedAt is skipped and counted (TestMovedChecksBadMergedAt, moved_checks_test.go:36). New flow_model_fit_test.go:
- a cell's cost per merged, first-attempt rate (3 of 4, the open story left out), mean attempts, findings per PR, rework, escaped, start_to_merge; a build escalated to fable stays under opus. Break: count the open story.
- a cell under 5 stories prints its count alone; the by_risk block does the same; effort, risk, kind and model each split a row. Break: 5 to 4.
- a story closed unmerged counts against the first-attempt rate; with gh down a cell prints no rate.
- a subagent row only for a model with subagent cost (0.50 of 2.50 is 20%); a merged story with no merged_at adds no wait; a build with no cost prints '(1 not in the logs)'.
- a story deleted in a git commit keeps its class (a small real repo); touches notes, functions after a file, a bare Makefile or LICENSE as root.

tests/rework_test.sh (113). Covered, delete: outcomes' rework column with its 7-day window, escaped finding, two builds on one PR and never fixing itself (TestReworkMatchesPython; TestReworkColumnMatchesPython, internal/outcomesjoin/rework_test.go:219, which also has gh's failure, its limit and the search window); per-reviewer rework (TestFlowReviewersStaleCounts, internal/sections/flow_reviewers_test.go:134). Left:
- ReworkSince moves the start of gh's search (internal/outcomes/report.go:208-212), in report_test.go. Break: drop the if.
- reviewers and model_fit print the 'rework: outcomes could not list every merged PR' notice (flow_reviewers.go:604, flow_model_fit.go:180), and a PR whose newest build is after --until still counts its rework: new flow_rework_notice_test.go. Break: print no notice.

tests/outcomes_test.sh (405). Covered, delete: the 39 columns in place (TestJoinMatchesPython, internal/outcomesjoin/join_test.go:161); --since, and attempts that still count earlier rows (TestRowsSinceAndRoles, internal/outcomesrows/rows_test.go:45; TestReportStops, internal/outcomes/report_test.go:185); tells, closes and escalation steps per build (TestPair, internal/outcomesrows/steps_test.go:31); logs, tokens, gz copies, damaged gz (TestLogReaders, logs_test.go:28; TestLogsMatchPython, internal/report/logs_compare_test.go:330); PR per build and its times (TestPROf, internal/outcomesjoin/phases_test.go:275; TestPieces :359); the finished-story cache (TestMetaKeeps, internal/outcomes/meta_test.go:693; TestMetaKeepsNewBuild :716; TestMetaKeepsFresh :726; TestMetaWriteFails :510; TestMetaGHEnds :529; TestMetaMerged :842); kind and risk from git (TestMetaFixtures :289; TestReportReadsTheFrameNotTheEnvironment, report_test.go:122). Gone: the 40,000-URL session, as no environment string carries the URLs now. Left: a verify build made before that role went is still a build (tests/outcomes_test.sh:358-364). TestFields (internal/framefields/fields_test.go:61) checks the role list's text alone, and nothing shows outcomes (cmd/swarm/outcomes.go:61) and flow (flow.go:52) use it. One wiring test in new cmd/swarm/moved_outcomes_roles_test.go, with movedReportsRoot, movedReportsEnv and movedReportsRun (moved_reports_test.go:22-57) and movedReportsFlowSection (moved_reports_flow_test.go:30): an agents.tsv with a verify row, old-check, and a conduct row. outcomes prints old-check's row alone, and flow with SWARM_FLOW_SECTIONS=throughput counts 1 in its all row. Break: drop verify from internal/framefields/fields.go:53.

How. Bash files are deleted only in this PR, with their Go tests in place. Standard library only: go.mod has no testify. Prefer the in-process test named here to one that starts the program. Start each helper's name in a new test file with the file's subject, as other PRs add files to the same package. A stub program is written with writeExecutable (cmd/swarm/main_test.go:59), under ForkLock. A cmd/swarm test that starts the whole program or waits over 1 s goes in a new moved_<subject>_test.go and is named TestMoved<Subject>..., so the merge queue's macOS run skips it; no other test has that prefix (AGENTS.md:553). Breaks are made on a worktree copy with no .git. A bug a move turns up is filed on its own, not fixed here. Leave scripts/test-map.tsv and tests/select_tests_test.sh alone: the selector skips a listed test that is gone (#3173). Line numbers are those of main with #3162 and #3172 in.

Text that names a deleted file: change it outside tests/ to name the Go test, in the lines given. Leave comments in tests/ helpers and fixtures: bash-tools-out and speed-run-out delete those files. The lines: internal/report/logs_compare_test.go:163, moved_checks_test.go:14 and :33, rework_compare_test.go:93, :110 and :120, fixes_compare_test.go:105.

**Done when:**
- git ls-files tests/cost_test.sh tests/flow_totals_test.sh tests/model_fit_test.sh tests/rework_test.sh tests/outcomes_test.sh prints nothing.
- git grep -nE '(^|[^a-z_])(cost|flow_totals|model_fit|rework|outcomes)_test\.sh' -- ':!board' ':!docs/port-leftovers' ':!scripts/test-map.tsv' ':!tests' ':!*testdata*' prints nothing.
- go test -count=1 -v -run 'FlowCost|FlowEpicTotals|FlowModelFit|FlowRework|ReportRework|MovedOutcomesRoles' ./internal/sections ./internal/outcomes ./cmd/swarm passes and lists each new test.
- The PR body has one row for each moved case and each wiring test (the breaks above, one for each bullet at least): the break in the product code, and the FAIL lines of the bash test and of the Go test under that same break.
- The PR body lists each covered case of each bash file, one row a case, with the Go test that holds it (name and file:line), and each case with nothing left to check, with the grep that shows it.
- The PR body gives each new test's own seconds (go test -v), and the times of the go-checks-shard and go-checks-main jobs on this PR's head beside main's last run. No package's tests pass 5 min in one of them.
