---
kind: code
status: ready
epic: bash-tests-reports
port: true
easy: true
depends_on: []
touches: [tests/flow_holds_test.sh, tests/flow_merges_test.sh, tests/flow_panes_test.sh, tests/flow_start_failures_test.sh, tests/flow_tell_refusals_test.sh, tests/flow_run_times_test.sh, tests/prediction_scores_test.sh, internal/sections/flow_holds_test.go, internal/sections/flow_merges_test.go, internal/sections/flow_panes_test.go, internal/sections/flow_start_failures_test.go, internal/sections/flow_tell_refusals_test.go, internal/sections/flow_run_times_test.go, internal/sections/flow_predictions_test.go]
estimate_lines: 340
---

# Flow sections that read the event log, and the predictions, are tested in Go, and their seven bash tests are gone

**Scope:**

Seven files, 651 lines. All cases go to internal/sections. Each section is a function flow<Name>(in Input) int, tested in process with no program: copy TestFlowRunTimesSkipsAndFails (internal/sections/flow_run_times_test.go:13). args has len(FlowKeys) entries: [0] since, [1] until, [2] epic, [4] events path, [5] findings path. The store is eventsStore over fstest.MapFS (retro_events_test.go:44), whose write methods are nil, so a section that writes panics. outcomes' rows go in as TSV through env[envRows] (flow_reviewers_test.go:34-80). One table per section: input rows, args, the whole expected text.

tests/flow_holds_test.sh (94), nothing covered. New flow_holds_test.go:
- a hold to the next ok build start in minutes; the reason is the first hold's; a repeat hold counts once; open and dropped holds. Break: count each repeat.
- removed: the story file was deleted by a board commit, also on a merged side branch, also by a git rename; its epic comes from history. flowHolds reads git through in.Repo (flow_holds.go:467-498), so make a small real repo as internal/finished/finished_test.go:20-60 does. Break: skip the deleted-file read.
- a reset ends no hold; the class column says clash or other. Break: end a hold at reset.
- --epic keeps that epic's holds; an empty window prints its line. Break: ignore args[2].

tests/flow_merges_test.sh (52), nothing covered. New flow_merges_test.go (flowMerges, flow_merges.go:76):
- each slug once, on the day of its newest finish (finish ok, or reconcile 'ok (finished'); a held line changes nothing. Break: use the first finish.
- held lines per day under their hold= kind (protected, money, dropped-lines, review); an old line with no field only under unmarked; a refusal and an ok merge are not held. Break: count a refusal.
- --since keeps only the window's days.

tests/flow_panes_test.sh (137), nothing covered. New flow_panes_test.go:
- one row per review pane in start order: merge or handover, minutes, closed, open or unlogged. Break: sort by close.
- over_30 counts rows past 30 min, open ones too, never unlogged ones. Break: count unlogged.
- a window with no rows prints the header and over_30 0; an open pane counts in a log with no close line at all.

tests/flow_start_failures_test.sh (75), nothing covered. New flow_start_failures_test.go:
- a failed start restarted within 10 min, against 11 min, never, another slug, an ok before the failure, and unclear. Break: 10 to 12 min.
- refusal and expired-login rows; per-day rows; the window's clip; start-retry's saved counts (a word that only starts with ok is no ok); the empty-window lines; a ` ~~ k=v` tail changes nothing.

tests/flow_tell_refusals_test.sh (105). Covered, delete: tell logs a could-not-reach line with state= before a state was read (TestTellByState, internal/tell/tell_test.go:101; TestMovedTellByStateAndPane, cmd/swarm/moved_tell_test.go:312, whose row 'a status with a space' at :353 has the bash's state=herdr:half_asleep). New flow_tell_refusals_test.go:
- the table by pane (the agent through agents.tsv, a slug past herdr's 32-character cut too, else other) and state; ok, queued and replaced are no refusal; no state= prints '-'. Break: count queued.
- could_not_reach per target, most first; windows with no tell, and of one day; a review-agent line is no tell; a tell sent but not seen taken up is delivered; the 'no could not reach refusal in the window' line.

tests/flow_run_times_test.sh (127). Covered, delete: status and next append one row, and a failed or nested run, no .swarm or an unwritable one append none (TestRun, internal/runtimes/runtimes_test.go:37; TestRunLogsRunTimes, cmd/swarm/main_test.go:413); _step and wait --lead append none (TestTimedEntries, main_test.go:455); a torn or unparsable row is skipped and an out-of-range one fails (TestFlowRunTimesSkipsAndFails). Add to flow_run_times_test.go:
- runs, median, p90 by nearest rank and the share over 60 s; rows before the window, dash rows and seconds that are no number are left out; the 'no log' and 'no row in window' lines. Break: p90 by interpolation.
- load bands <10, 10-20, 20+ and '-' at 9.99, 10.00, 10.01, 19.99, 20.00 and 20.01. Break: < to <= at 10.

tests/prediction_scores_test.sh (61). Covered, delete: dataset writes stories and keeps the sonnet line (TestWriteKeepsPythonMode, internal/dataset/dataset_test.go:122). Add to flow_predictions_test.go: per planner model, then all: easy's precision and recall against was_easy, and the size estimate's median and mean error; --since and --epic; the empty-window line, the left-out count, the no-dataset hint. Break: swap precision and recall.

How. Bash files are deleted only in this PR, with their Go tests in place. Standard library only: go.mod has no testify. Prefer the in-process test named here to one that starts the program. Start each helper's name in a new test file with the file's subject, as other PRs add files to the same package. A stub program is written with writeExecutable (cmd/swarm/main_test.go:59), under ForkLock. A cmd/swarm test that starts the whole program or waits over 1 s goes in a new moved_<subject>_test.go and is named TestMoved<Subject>..., so the merge queue's macOS run skips it; no other test has that prefix (AGENTS.md:553). Breaks are made on a worktree copy with no .git. A bug a move turns up is filed on its own, not fixed here. Leave scripts/test-map.tsv and tests/select_tests_test.sh alone: the selector skips a listed test that is gone (#3173). Line numbers are those of main with #3162 and #3172 in.

Text that names a deleted file: change it outside tests/ to name the Go test, in the lines given. Leave comments in tests/ helpers and fixtures: bash-tools-out and speed-run-out delete those files. None is known today for these files.

**Done when:**
- git ls-files tests/flow_holds_test.sh tests/flow_merges_test.sh tests/flow_panes_test.sh tests/flow_start_failures_test.sh tests/flow_tell_refusals_test.sh tests/flow_run_times_test.sh tests/prediction_scores_test.sh prints nothing.
- git grep -nE '(^|[^a-z_])(flow_holds|flow_merges|flow_panes|flow_start_failures|flow_tell_refusals|flow_run_times|prediction_scores)_test\.sh' -- ':!board' ':!docs/port-leftovers' ':!scripts/test-map.tsv' ':!tests' ':!*testdata*' prints nothing.
- go test -count=1 -v -run 'FlowHolds|FlowMerges|FlowPanes|FlowStartFailures|FlowTellRefusals|FlowRunTimes|FlowPredictions' ./internal/sections passes and lists each new test.
- The PR body has one row for each moved case and each wiring test (the breaks above, one for each bullet at least): the break in the product code, and the FAIL lines of the bash test and of the Go test under that same break.
- The PR body lists each covered case of each bash file, one row a case, with the Go test that holds it (name and file:line), and each case with nothing left to check, with the grep that shows it.
- The PR body gives each new test's own seconds (go test -v), and the times of the go-checks-shard and go-checks-main jobs on this PR's head beside main's last run. No package's tests pass 5 min in one of them.
