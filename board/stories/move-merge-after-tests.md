---
kind: code
status: ready
port: true
epic: port-leftovers
depends_on: []
touches: [tests/merge_main_ci_test.sh, tests/merge_queue_test.sh, tests/merge_note_test.sh, tests/merge_board_note_test.sh, tests/retire_fixes_ancestry_test.sh, tests/merge_fixture.sh, tests/merge_requeue_test.sh, tests/merge_test.sh, cmd/swarm/moved_merge_after_test.go, scripts/test-map.tsv:merge-after tests, scripts/test.sh:merge-after tests]
estimate_lines: 429
easy: false
---

# Move the slow bash tests of what merge does after a merge to Go

Needs nothing. Follow **Moving a bash test to Go** in the epic. These 5 tests are 1288 lines and take 329 machine seconds in a full CI run:

- `tests/merge_main_ci_test.sh` (292 lines, 107 s)
- `tests/merge_queue_test.sh` (310 lines, 75 s)
- `tests/merge_note_test.sh` (214 lines, 51 s)
- `tests/merge_board_note_test.sh` (225 lines, 40 s)
- `tests/retire_fixes_ancestry_test.sh` (247 lines, 56 s)

**Done when:** the epic's list under **Moving a bash test to Go** holds for each test above.
