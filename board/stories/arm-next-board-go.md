---
kind: code
status: blocked
epic: port-frame
port: true
depends_on: [arm-next-agents-go]
needs: arm-next-agents-go: next_bridge_reads with its agent kinds gone, so this deletes the function and its arm.
touches: [cmd/swarm/next.go:next-reads board kinds, cmd/swarm/next_reads_rows.go, bin/swarm.sh:dispatch _next-reads, bin/lib/merge.sh:next_bridge_reads, bin/lib/merge.sh:next_bridge_queued, "tests/agent_state_test.sh:arm-next-board-go cases", "tests/diff_fixtures_lead_heads.sh:arm-next-board-go cases", "tests/diff_fixtures_lead_wait_body.sh:arm-next-board-go cases", "tests/diff_fixtures_next.sh:arm-next-board-go cases", "tests/diff_fixtures_notes.sh:arm-next-board-go cases", "tests/diff_fixtures_ready_tell.sh:arm-next-board-go cases", "tests/diff_fixtures_review_brief.sh:arm-next-board-go cases", "tests/diff_fixtures_stacked.sh:arm-next-board-go cases", "tests/diff_fixtures_status_body.sh:arm-next-board-go cases", "tests/diff_fixtures_status.sh:arm-next-board-go cases", "tests/diff_fixtures_where_body.sh:arm-next-board-go cases", "tests/next_reads_parallel_test.sh:arm-next-board-go cases", "tests/nopy_list.txt:arm-next-board-go cases", "tests/report_deadline_test.sh:arm-next-board-go cases", "tests/status_section_budget_test.sh:arm-next-board-go cases", "tests/swarm_commands.sh:arm-next-board-go cases", "tests/diff_fixtures_fix_reads.sh:arm-next-board-go cases", "tests/diff_fixtures_next_report.sh:arm-next-board-go cases", "tests/finish_test.sh:arm-next-board-go cases", "tests/next_test.sh:arm-next-board-go cases", "tests/next_watch_cache_test.sh:arm-next-board-go cases", "tests/readonly/_next-reads:arm-next-board-go cases", "tests/repo_name_cache_test.sh:arm-next-board-go cases", "tests/review_test.sh:arm-next-board-go cases", "tests/speed_run.sh:arm-next-board-go cases", "tests/status_merge_rows_test.sh:arm-next-board-go cases", "tests/status_states_test.sh:arm-next-board-go cases", "tests/watch_cache_test.sh:arm-next-board-go cases", tests/next_agents_test.sh:arm-next-board-go cases]
estimate_lines: 260
easy: false
---

# Next reads the red base, holds and queued PRs in process, and the bridge arm goes

Needs arm-next-agents-go (next_bridge_reads with only the board kinds left). Takes the rest of `_next-reads`: step, red, queued, records, costs, holds and rows (bin/lib/merge.sh:513-575), then deletes next_bridge_reads, next_bridge_queued and the arm. Keep the report deadline and the skipped line as that story does.

Constraints: every line, exit code, file, log line and call order stays as the bash gives it, on success and on each failure: the Go does what the arm does, in process, with no bash start. A read the bash bounds keeps its bound. The arm, and each bash function only it used, are deleted in the same PR, so each rule keeps one implementation. A bash function another bash caller still uses stays, and the PR names that caller. Line numbers are from the v0.49.1 tree. When the build needs a file outside `touches`, the PR says so and the lead adds it.

Filed on 2026-12-27 from stage3-exit's step 4 record: no story named this arm, and frame-go-wire stops on any bash arm still live.

**Done when:**
- (1) `_next-reads` is gone from dispatch, and no Go file names it. (2) The differential fixtures that reach the arm are clean against the base, with one added for each path none reached. (3) On a worktree copy without .git, each rule named above, broken in the Go, turns a test red; the PR quotes the FAIL lines. (4) gofmt -l . prints nothing; go vet ./..., errcheck, go test ./... and scripts/select-tests.sh --run pass.
