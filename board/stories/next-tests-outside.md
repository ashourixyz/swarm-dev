---
kind: code
status: blocked
epic: port-next
port: true
depends_on: [foundation-exit, port-release-gates]
needs: the epics this one waits on (foundation-exit, port-release-gates): this epic is planned ahead of them, so every story waits until they land
touches: [tests/merge_board_root_test.sh:conduct_ready cases, tests/report_deadline_test.sh:next caller checks, tests/escalated_block_test.sh:get_fm source, tests/epic_finish_test.sh:merge_fixture source, tests/diff_allow_test.sh:next arm patch, tests/diff_run_test.sh:next arm mutation, docs/port/tests.tsv:merge_board_root_test row, docs/port/tests.tsv:report_deadline_test row, docs/port/tests.tsv:escalated_block_test row, docs/port/tests.tsv:epic_finish_test row, docs/port/tests.tsv:diff_allow_test row, docs/port/tests.tsv:tell_queue_reach_test row, docs/port/tests.tsv:tell_queue_test row]
estimate_lines: 260
easy: false
---

# Tests-only: next's inside-reaching tests drive swarm.sh from outside

Needs nothing from a story. Tests only (P2's first step): each rewritten check passes on the bash and reaches no bin/lib code. The contracts each file checks today, one by one:
- tests/merge_board_root_test.sh:317-344, conduct_ready's cases (it sources merge.sh and agents.sh's EVENT_AWK, :217): run `swarm.sh next` under HERDR_ENV=1 with herdr and conduct stubs; read the started: and no conductor started: lines and events.tsv's `conduct` lines.
- tests/report_deadline_test.sh: only the next-facing checks reach next's code: the `as next` case (:139-149, next_reads on) and `next installs report_wrappers' gh and claude` (:155). Rewrite those two through `swarm.sh next` with SWARM_REPORT_SECONDS=1 and slow gh, herdr and claude stubs, reading the skipped line. Keep every other check as it is: a read in time keeps its output and status (:44), one shared deadline (:52), a read after the deadline skipped at once (:65), report_skipped in a $( ) (:72-85), no report_start ends the shell (:89), a signal kills the read (:97), and status's wrappers (:154). They test status's bash, which stays until port-status, so that row moves to port-status, still marked lib.
- tests/escalated_block_test.sh:57 (sources board.sh for get_fm): read the field from outside.
- tests/epic_finish_test.sh:22-23 (sources merge_fixture.sh, which sources bin/lib): drive the commands it checks.
- tests/diff_allow_test.sh:175-177 and tests/diff_run_test.sh:96-114 patch the text of the `next)   timed next next_report ;;` arm, which next-switch deletes: patch an arm both trees keep, and keep each check able to fail.
Set each rewritten row's reach as tests/port_tests_list_test.sh reads it. tell_queue_reach_test.sh and tell_queue_test.sh (tests.tsv:163-164) reach tell's code: move both rows to port-tell, whose tell-tests-outside rewrites them (board/epics/port-tell.md:35).

**Done when:**
- (1) Each rewritten test passes on the bash. None of merge_board_root_test.sh's conduct cases, escalated_block_test.sh, epic_finish_test.sh or report_deadline_test.sh's two next checks sources bin/lib, and neither diff test patches the next arm.
- (2) On a worktree copy without .git, each rewritten check goes red when what it guards breaks: conduct_ready's started: line dropped; its conduct event dropped; next's skipped line dropping a cut read; next's skipped line naming a read that finished in time; the escalated field ignored; the patched arm's diff no longer caught. The PR quotes the FAIL lines.
- (3) report_deadline_test.sh's other checks are unchanged and pass, and its docs/port/tests.tsv row names port-status.
- (4) tests/port_tests_list_test.sh and scripts/select-tests.sh --run pass.
