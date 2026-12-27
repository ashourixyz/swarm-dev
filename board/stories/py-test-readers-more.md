---
kind: code
status: ready
epic: bash-retired
port: true
depends_on: []
touches: [tests/agent_liveness_test.sh:outcomes, tests/codex_test.sh:reaps and ended, tests/codex_unavailable_fixture.sh:events and ended, tests/events_tail_flow_test.sh:SEP and ok_events, tests/fallback_reviewer_test.sh:incidents and ended, tests/incidents_test.sh:incident_fields, tests/intervene_test.sh:last_line, tests/merge_rules_gates_test.sh:hold_fields, tests/watch_opened_test.sh:ev_rows, docs/port/copies.tsv:rows of the nine tests, docs/port/tests.tsv:rows of the nine tests]
estimate_lines: 150
easy: false
---

# Tests-only: nine more tests stop importing a bin/lib Python file

Needs no story. Split from retired-py-test-readers on 2026-12-27, which changes the six other files. Tests only. These nine import events_outcome, each listed in docs/port/copies.tsv: agent_liveness_test.sh (outcomes, :303-308), codex_test.sh (reaps and ended, :106-121), codex_unavailable_fixture.sh (events and ended, :90-105, a helper the codex tests source), events_tail_flow_test.sh (SEP :28, and touches_rows.ok_events :95-96), fallback_reviewer_test.sh (incidents and ended, :121-136), incidents_test.sh (incident_fields, :51-61), intervene_test.sh (last_line, :35), merge_rules_gates_test.sh (hold_fields, :287-291) and watch_opened_test.sh (ev_rows, :85-92). The line numbers are from main 07122aafa.

Each reads the line itself, as tests/merge_guard_test.sh does after guard-test-outcome-text: column 5 up to the first ` ~~ ` is the outcome, and the text after it split on spaces and sorted is the fields. events_tail_flow's ok_events check moves to the command that prints it, or to a Go test of the Go copy with the same want strings. Every want string stays. Each file's docs/port/copies.tsv row goes, and its docs/port/tests.tsv row drops py. Another importer under tests/ that is neither one of these nine nor another story's goes to the lead in the PR.

**Done when:**
- (1) git grep over the nine files finds no import, run or sys.path entry of a bin/lib/*.py. (2) Each changed test passes through make test TESTS=. (3) On a worktree copy without .git with bin/lib/*.py deleted, each changed test still passes. On that copy, one reader keeping the tail in the outcome, and one leaving the fields unsorted, each turn a check red; the PR quotes the FAIL lines. (4) tests/port_tests_list_test.sh, tests/port_copies_test.sh and scripts/select-tests.sh --run pass.
