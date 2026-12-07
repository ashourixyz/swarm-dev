---
kind: code
status: blocked
epic: bash-retired
port: true
depends_on: [retired-py-test-readers, retired-report-test-readers, loop-exit, port-frame]
needs: retired-py-test-readers: no test reads a bin/lib .py or sources agents.sh among its eight. retired-report-test-readers: model_fit, log_finding and flow import no bin/lib .py.; the epics this one waits on (loop-exit, port-frame): this epic is planned ahead of them, so every story waits until they land
touches: [tests/port_tests_list_test.sh:lib_names, tests/port_tests_list_test.sh:lib and py kinds, tests/port_tests_list_test.sh:samples, tests/port_tests_list_test.sh:header, docs/port/tests.tsv:tests/port_tests_list_test.sh row, tests/loose_match_test.sh:bin/lib scan, tests/timeouts_test.sh:bin/lib scan, tests/removed_test.sh:bin/lib scan, tests/command_names_test.sh:bin/lib scan, tests/outcome_scan_test.sh:bin/lib scan, tests/roles_test.sh:bin/lib scan, tests/events_fixture_test.sh:bin/lib scan, tests/agent_state_test.sh:bin/lib scan, tests/port_swarm_names_test.sh:bin/lib scan, tests/port_locks_test.sh:bin/lib scan, tests/port_fields_test.sh:bin/lib scan]
estimate_lines: 260
easy: false
---

# Tests-only: every test passes with bin/lib gone, and port_tests_list drops its lib and py rules

Needs retired-py-test-readers and retired-report-test-readers (no test under tests/ reads a bin/lib .py or sources agents.sh, so the rehearsal below can delete all of bin/lib). Tests only. The scanners' Go checks are the ones docs/port/tests.tsv's go_check column names, added by first-port, binary-wrapper, board-store, helpers-shared, helpers-panes, port-board-readers and port-inventory. Make a worktree copy without .git, delete every bin/lib file but binary.sh there, and run make test TESTS=<each tests/*_test.sh that names bin/lib, listed in the PR> JOBS=4 in it. Fix each test that fails or goes vacuous: (a) a scanner that reads bin/lib by a glob or a fixed path keeps its check on the Go and the wrappers and drops its bin/lib half, only where its tests.tsv row's go_check names the Go check that took the rule over (the epic's constraint); a row that names none stops the story for the lead. (b) tests/port_tests_list_test.sh: lib_names (:45-51) no longer lists bin/lib; the lib and py reach kinds and their samples retire (go_check: retired-with: bash-retired), text and python3-stub stay with their samples, and its header and its docs/port/tests.tsv row say so. (c) A test that sources a bin/lib .sh other than binary.sh, or reads a deleted file as its subject, is an earlier epic's leftover and stops the story for the lead. No bash is deleted here: retired-bin-lib-gone does that, and these tests pass on both trees. The residue is unknown before the epics this waits on land, so the estimate is a placeholder.

**Done when:**
- (1) On a worktree copy without .git with every bin/lib file but binary.sh deleted, every tests/*_test.sh that names bin/lib passes, the list in the PR. (2) The same tests pass on the PR's tree. (3) tests/port_tests_list_test.sh has no lib or py kind. On a worktree copy, its text sample and its python3-stub sample each made to match nothing turn it red, and each scanner whose bin/lib half went still goes red with one of its Go findings planted (a loose regexp, a gh start with no deadline, a removed name). The PR quotes the FAIL lines. (4) scripts/select-tests.sh --run passes.
