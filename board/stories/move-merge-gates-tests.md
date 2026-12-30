---
kind: code
status: ready
port: true
epic: port-leftovers
depends_on: []
touches: [tests/merge_rules_gates_test.sh, tests/merge_protected_hold_test.sh, tests/merge_release_queue_test.sh, tests/merge_graphql_reads_test.sh, tests/protected_hold_queue_test.sh, tests/merge_protected_setting_test.sh, tests/merge_rules_test.sh, tests/merge_test.sh, tests/select_tests_test.sh, cmd/swarm/moved_merge_gates_test.go, scripts/test-map.tsv:merge-gates tests, scripts/test.sh:merge-gates tests]
estimate_lines: 435
easy: false
---

# Move the slow bash tests of merge's gates and holds to Go

Needs nothing. Follow **Moving a bash test to Go** in the epic. These 5 tests are 1306 lines and take 306 machine seconds in a full CI run:

- `tests/merge_rules_gates_test.sh` (490 lines, 107 s)
- `tests/merge_protected_hold_test.sh` (235 lines, 88 s)
- `tests/merge_release_queue_test.sh` (190 lines, 34 s)
- `tests/merge_graphql_reads_test.sh` (138 lines, 32 s)
- `tests/protected_hold_queue_test.sh` (253 lines, 45 s)

**Done when:** the epic's list under **Moving a bash test to Go** holds for each test above.
