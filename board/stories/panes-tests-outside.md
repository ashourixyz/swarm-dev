---
kind: code
status: blocked
epic: helpers-panes
costs: none
port: true
depends_on: [helpers-shared-base, helpers-shared-report]
needs: Nothing from helpers-shared: tests only.; helpers-shared-base (the store file methods, go-store-files) and helpers-shared-report (report.session_log in Go, go-report-logs): this epic is planned ahead of them, so every story waits until both land
touches: [tests/events_tail_stall_test.sh:last_seen checks, tests/events_tail_stall_test.sh:header, tests/unsent_brief_test.sh:sign_time check, tests/wait_pr_test.sh:sign_time checks, tests/watch_opened_test.sh:sign_time check]
estimate_lines: 140
easy: false
---

# The tests that import stall.py drive swarm.sh from outside

Tests only, against the bash; no file under bin/ changes. Rewrite the checks that import stall.py so they drive swarm.sh from outside over fixture events.tsv lines, through a command whose output shows the stall age (wait --stall's line, or status): events_tail_stall_test.sh's last_seen half (:61-65) and the header clause that names stall.py (:5), unsent_brief_test.sh's sign_time check (:309-311), wait_pr_test.sh's two (:449-455) and watch_opened_test.sh's one (:126-128). events_tail_stall_test.sh's finished half is finished-tests-outside's; on a git conflict in its header, keep both sides. agent_liveness_test.sh's SIGN_SECONDS line is sign-tests-outside's now. wait_pr_test and watch_opened_test are helpers-shared's rows in docs/port/tests.tsv (:157-158): change only these lines.

**Done when:**
- (1) None of the four files imports stall or names stall.py. (2) Each rewritten check passes on the bash. On a worktree copy without.git, each goes red when stall.py's sign_time stops skipping the kind it names (first-green, pane-closed, pr-opened, resend), and the last_seen check when last_seen drops a tailed row. (3) The four tests pass.
