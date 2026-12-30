---
kind: code
status: ready
port: true
epic: port-leftovers
depends_on: []
touches: [tests/merge_base_update_wait_test.sh, tests/merge_base_moved_test.sh, tests/dropped_holds_test.sh, tests/dropped_lines_test.sh, tests/diff_fixtures_dropped.sh, tests/dropped_holds_cases/README.md, tests/merge_base_update_test.sh, tests/merge_fixture.sh, tests/select_tests_test.sh, tests/stacked_restack_test.sh, cmd/swarm/moved_merge_base_test.go, scripts/test-map.tsv:merge-base tests, scripts/test.sh:merge-base tests]
estimate_lines: 732
easy: false
---

# Move the slow bash tests of merge's base update and dropped lines to Go

Needs nothing. Follow **Moving a bash test to Go** in the epic. These 4 tests are 2198 lines and take 213 machine seconds in a full CI run:

- `tests/merge_base_update_wait_test.sh` (329 lines, 59 s)
- `tests/merge_base_moved_test.sh` (279 lines, 54 s)
- `tests/dropped_holds_test.sh` (190 lines, 50 s)
- `tests/dropped_lines_test.sh` (1400 lines, 50 s)

**Done when:** the epic's list under **Moving a bash test to Go** holds for each test above.
