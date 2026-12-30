---
kind: code
status: ready
epic: bash-tests-reports
port: true
depends_on: []
touches: [tests/flow_review_loops_test.sh, tests/review_yield_test.sh, tests/time_in_state_test.sh, internal/sections/flow_review_loops_test.go, internal/sections/flow_reviewers_blocks_test.go, internal/sections/flow_time_in_state_test.go, internal/sections/flow_reviewers_test.go:review_yield_test comments, internal/reviewloops/loops_test.go:flow_review_loops_test comments, cmd/swarm/flow_test.go]
estimate_lines: 330
---

# Flow review loops, reviewers and time in state are tested in Go, and their three bash tests are gone

**Scope:**

Three files, 1,080 lines. Cases go to internal/sections, two checks to cmd/swarm/flow_test.go. Each section is a function flow<Name>(in Input) int, tested in process with no program: copy TestFlowRunTimesSkipsAndFails (internal/sections/flow_run_times_test.go:13). args has len(FlowKeys) entries: [0] since, [1] until, [2] epic, [4] events path, [5] findings path. The store is eventsStore over fstest.MapFS (retro_events_test.go:44), whose write methods are nil, so a section that writes panics. outcomes' rows go in as TSV through env[envRows] (flow_reviewers_test.go:34-80). One table per section: input rows, args, the whole expected text.

tests/flow_review_loops_test.sh (402). Covered, delete: what a loop is, its rounds, models, step-ups, restarts, decline-only and verdict endings, deferred and four-plus rounds (TestLoopsRecorded, internal/reviewloops/loops_test.go:174, its cases 'the test's main fixtures', 'the decline-only fixtures', 'the verdict fixtures' and 'the deferred and four-plus fixtures'; TestLoopsFixtureStories :224). New flow_review_loops_test.go (flowReviewLoops, flow_review_loops.go:97), on a few fixture stories:
- a round's row: story, pr, round, model, minutes, fixed, declined, step-up text; the end states pass, merged-after-fixes, held-for-lead, decline-only and open; no end line for a loop with no round. Break: map held to pass.
- the totals row: prs, rounds_median, p90, min_round3_on, fixes by round %, top_rung share, stepped_up, fixes_per_round before and after, failed_step_ups, deferred, deferred_proved_real (an escaped row of the same text on the same PR), prs_4plus_rounds. Break: match deferred_proved_real on the PR alone.
- --epic keeps that epic's stories; the window keeps a loop by its lines and an escalate build by its start line; the 'no review loop in the window' line. Break: ignore args[2].
- the ladder: with none, top_rung is '-'; with one, the top rung is its last model (flow_review_loops.go:146-149). Break: take the first.
In cmd/swarm/flow_test.go: flow hands escalate_ladder to its sections (flow.go:23). Break: hand on an empty one.

tests/review_yield_test.sh (360). Covered, delete: the split block's rule (TestSplitBlock, internal/reviewers/splits_test.go:219); merged_without_codex, with no gh call (TestFlowReviewersCodexBlockCallsNoGH, internal/sections/flow_reviewers_test.go:34); --stale counts only in the stale cell (TestFlowReviewersStaleCounts :134); a bad --since or flag prints flow's usage line and exits 1 (TestFlowEntryStops, cmd/swarm/flow_test.go:11). New flow_reviewers_blocks_test.go:
- block 1: counts per reviewer and kind over rows of 4, 5, 6 and 7 fields, and all all; an escaped row counts nowhere; --since 2026-10-01 drops the row of 2026-09-30. Break: count an escaped row.
- block 2: prs, rounds, rounds_per_pr, max_rounds; attempts that share a PR add up, attempts with their own PRs keep their own tells; no agents.tsv gives zeros. Break: do not add up.
- --epic and --since pick which PRs blocks 1 to 3 count; block 3 lists each PR either block counted.
- --round's blocks: by round, and stopped_round with its why (pass, unmerged, merged-after-fixes); MERGED with no mergedAt; the window picks the PRs but the stop round reads every row; no round row prints neither block. Break: read only the window's rows.
- deferred counts only a decline whose reason is deferred, split by --epic; a kind named all counts once, apart from the totals.
- the section prints what SplitBlock returns (flow_reviewers.go:326): one split-critic finding on a split's board PR gives the block. Break: skip that call.
In cmd/swarm/flow_test.go: isReadOnly(store.Files{}, "../..", "flow") is true, so flow logs no event line; the sections' store has no write method, so findings.tsv cannot change. Break: take flow out of readOnly (cmd/swarm/readonly.go).

tests/time_in_state_test.sh (318). Covered, delete, about lines 1-228: the phase split and its precedence (TestTimeInState, internal/outcomesjoin/phases_test.go:295; TestReviewWaitSpans :316; TestPieces :359; TestPrecedenceAndGreen :423); held and ready_wait (TestHeldAndReadyWait, waits_test.go:166; TestRunEnds :202); an epic review names its PRs (TestNamedReviews :223); green_to_review_min (TestGreenToReview :237; TestGreenAt, phases_test.go:412); ready_wait per epic (TestMovedReportsFlowReadyWait, cmd/swarm/moved_reports_flow_test.go:163). Left, about lines 230-318, in new flow_time_in_state_test.go; flowTimeInState (flow_time_in_state.go:72) reads outcomes' rows only:
- an epic's row: hours and largest_first shares, a tie in column order, the all row; --epic prints that epic alone. Break: sort a tie by name.
- a PR counts once, by its first build; --since goes by that build; an empty all row prints zero shares. Break: count each build.
- held counts only stories whose PRs the phases count; a stepped-up story goes by its earliest build.
- review_wait's median and p90 over merged PRs (nearest rank), a retry not counted again, empty with no review_wait_min; green_to_review's per epic.

How. Bash files are deleted only in this PR, with their Go tests in place. Standard library only: go.mod has no testify. Prefer the in-process test named here to one that starts the program. Start each helper's name in a new test file with the file's subject, as other PRs add files to the same package. A stub program is written with writeExecutable (cmd/swarm/main_test.go:59), under ForkLock. A cmd/swarm test that starts the whole program or waits over 1 s goes in a new moved_<subject>_test.go and is named TestMoved<Subject>..., so the merge queue's macOS run skips it; no other test has that prefix (AGENTS.md:553). Breaks are made on a worktree copy with no .git. A bug a move turns up is filed on its own, not fixed here. Leave scripts/test-map.tsv and tests/select_tests_test.sh alone: the selector skips a listed test that is gone (#3173). Line numbers are those of main with #3162 and #3172 in.

Text that names a deleted file: change it outside tests/ to name the Go test, in the lines given. Leave comments in tests/ helpers and fixtures: bash-tools-out and speed-run-out delete those files. The lines: internal/reviewloops/loops_test.go:77 and :223, internal/sections/flow_reviewers_test.go:27 and :31.

**Done when:**
- git ls-files tests/flow_review_loops_test.sh tests/review_yield_test.sh tests/time_in_state_test.sh prints nothing.
- git grep -nE '(^|[^a-z_])(flow_review_loops|review_yield|time_in_state)_test\.sh' -- ':!board' ':!docs/port-leftovers' ':!scripts/test-map.tsv' ':!tests' ':!*testdata*' prints nothing.
- go test -count=1 -v -run 'FlowReviewLoops|FlowReviewers|FlowTimeInState|FlowEntry|FlowHands|FlowReadOnly' ./internal/sections ./cmd/swarm passes and lists each new test.
- The PR body has one row for each moved case and each wiring test (the breaks above, one for each bullet at least): the break in the product code, and the FAIL lines of the bash test and of the Go test under that same break.
- The PR body lists each covered case of each bash file, one row a case, with the Go test that holds it (name and file:line), and each case with nothing left to check, with the grep that shows it.
- The PR body gives each new test's own seconds (go test -v), and the times of the go-checks-shard and go-checks-main jobs on this PR's head beside main's last run. No package's tests pass 5 min in one of them.
