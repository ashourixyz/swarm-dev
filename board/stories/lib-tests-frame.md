---
kind: code
status: blocked
epic: helpers-panes
costs: none
port: true
depends_on: [resend-pass-binary, helpers-shared-base, helpers-shared-report]
needs: resend-pass-binary (https://github.com/redscaresu/swarm-dev/pull/1230, open, helpers-shared-events): the frame it adds to events_tail_lead_test.sh and lead_queue_wait_test.sh, the pattern copied here.; helpers-shared-base (the store file methods, go-store-files) and helpers-shared-report (report.session_log in Go, go-report-logs): this epic is planned ahead of them, so every story waits until both land
touches: [tests/agent_liveness_test.sh:dp harness, tests/bg_running_test.sh:alive harness, tests/incidents_test.sh:lib harnesses]
estimate_lines: 60
easy: true
---

# The tests that source bin/lib alone and reach a function this epic ports hand it binary_run's frame

Tests only, against the bash; no file under bin/ changes. A test that sources bin/lib/*.sh with no swarm.sh has no binary_run (bin/lib/binary.sh:371), which needs die, CONFIG_KEYS and the settings. So once a function it reaches runs the binary, that call exits 127. resend-pass-binary (https://github.com/redscaresu/swarm-dev/pull/1230) set the fix: the harness sources bin/lib/binary.sh and sets die, DIE_FILE, DIE_LEVEL and CONFIG_KEYS. Do the same in each harness that reaches a function this epic ports: recorded_session, session_state, login_expired, session_mark, session_took, bg_running, sign_blocked, sign_held, test_running, usage_state, stall_py, session_mtime, longest_child, herdr_events, pane_clear, agent_where_in, tidy_panes, restart_took, stuck_test_run, prompt_lines, resend_pass, usage_line, turn_over, watch_prs, status_report, goal_entry and stories_finished. Found so far: agent_liveness_test.sh's dp() (:411-418), whose deliver_prompt reads session_state and session_mark; bg_running_test.sh's alive() (:63-69), which calls bg_running; incidents_test.sh's harnesses (:45-47, :151, :189-191), whose wait_agent and agent_stalled read session_mtime for real and, where a case does not stub them, login_expired, usage_state, stall_py and longest_child. events_tail_lead_test.sh and lead_queue_wait_test.sh already get the frame from resend-pass-binary, hence the depends_on. Check every test that sources bin/lib/*.sh, or tests/merge_fixture.sh, for a call that reaches one of the functions above, and name each harness in the PR. Change only the harness lines: every check keeps its case and its expected value. agent_liveness_test.sh and incidents_test.sh are helpers-shared's rows in docs/port/tests.tsv, and bg_running_test.sh is port-wait-pr's.


From its codex review: the frame also sets BOARD, since binary_run expands ${BOARD} at bin/lib/binary.sh:384 under set -u.

**Done when:**
- (1) Each harness the PR names sources bin/lib/binary.sh and sets die, DIE_FILE, DIE_LEVEL and CONFIG_KEYS, and no check's case or expected value changes. (2) The PR lists every test that sources bin/lib/*.sh or tests/merge_fixture.sh and, for each, the ported function it reaches or that it reaches none. (3) The changed tests pass on the bash. On a worktree copy without.git, a check in each still goes red with the function it calls broken: deliver_prompt's session_state read, bg_running's cap, session_mtime's newest entry.
- bg_running_test.sh's alive() harness runs a Go entry under set -u with the frame, which goes red when BOARD is left out.
