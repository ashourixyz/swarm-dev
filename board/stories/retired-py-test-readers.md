---
kind: code
status: blocked
epic: bash-retired
port: true
depends_on: [next-switch, loop-exit, port-frame]
needs: next-switch: next's idle lines in Go.; the epics this one waits on (loop-exit, port-frame): this epic is planned ahead of them, so every story waits until they land
touches: [tests/codex_rate_limit_test.sh:incidents, tests/codex_retry_test.sh:lines, tests/escalate_triggers_test.sh:inputs, tests/reconcile_pull_test.sh:incidents, tests/test_file_timeout_test.sh:events reader, tests/test_file_timeout_test.sh:reap_line, tests/wait_pr_deadline_test.sh:events reader, tests/concurrency_check_test.sh:idle, tests/idle_ready_test.sh:idle, docs/port/copies.tsv:rows of the eight tests, docs/port/tests.tsv:rows of the eight tests]
estimate_lines: 240
easy: false
---

# Tests-only: eight tests stop importing or running a bin/lib Python file, and test_file_timeout stops sourcing agents.sh

Needs next-switch (port-next: next's idle lines come from the Go, which the two touches_rows tests drive). Tests only. readers-exit kept the five shared modules for their test importers (board/epics/readers-exit.md, the decision on 'No .py file is left'), and no story removes these. On the base, list every file under tests/ that imports, runs or puts on sys.path a bin/lib/*.py (git grep). At the survey's base these eight are this story's: codex_rate_limit, codex_retry, escalate_triggers, reconcile_pull, test_file_timeout and wait_pr_deadline (events_outcome), concurrency_check and idle_ready (touches_rows.py --idle). model_fit, log_finding and flow are retired-report-test-readers'. More than ten files stops the story for the lead, who splits it. Each events reader reads the line itself, as tests/merge_guard_test.sh does after guard-test-outcome-text: column 5 up to the first ` ~~ ` is the outcome, and the text after it split on spaces and sorted is the fields. tests/test_file_timeout_test.sh also sources bin/lib/agents.sh for EVENT_OUTCOME_AWK, which reap_line uses (:51-53): reap_line reads the line the same way, keeping its five-column, UTC-time, pane and TIMEOUT checks. The two touches_rows tests drive `swarm.sh next` (or the entry next runs for its idle lines) in place of touches_rows.py. Every want string stays. Each file's docs/port/copies.tsv row goes, and its docs/port/tests.tsv row drops py. outcome_scan_test.sh is a scanner and retired-lib-readers' to change.

**Done when:**
- (1) git grep over tests/ finds no import, run or sys.path entry of a bin/lib/*.py in the eight files, and test_file_timeout_test.sh sources no bin/lib file. (2) Each changed test passes through make test TESTS=. (3) On a worktree copy without .git with bin/lib/*.py and bin/lib/agents.sh deleted, each changed test still passes. On that copy, an events reader keeping the tail in the outcome, or leaving the fields unsorted, turns one of its checks red; reap_line reading the wrong column turns test_file_timeout red; the idle tests go red with next's idle line dropped. The PR quotes the FAIL lines. (4) tests/port_tests_list_test.sh, tests/port_copies_test.sh (if on the base) and scripts/select-tests.sh --run pass.
