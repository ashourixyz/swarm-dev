---
kind: code
status: ready
port: true
epic: port-leftovers
depends_on: []
touches: [tests/lead_ps_bounds_test.sh, tests/pid_lock_mixed_test.sh, tests/unsent_brief_test.sh, tests/wait_lead_heads_test.sh, tests/unmerged_conflict_test.sh, tests/stuck_work_watch_test.sh, tests/upgrade_mixed_test.sh, tests/wait_lead_fixture.sh, tests/wait_lead_test.sh, cmd/swarm/moved_lead_queue_test.go, scripts/test-map.tsv:lead-queue tests, scripts/test.sh:lead-queue tests]
estimate_lines: 607
easy: false
---

# Move the slow bash tests of wait --lead's lines and bounds to Go

Needs nothing. Follow **Moving a bash test to Go** in the epic. These 6 tests are 1823 lines and take 268 machine seconds in a full CI run:

- `tests/lead_ps_bounds_test.sh` (119 lines, 58 s)
- `tests/pid_lock_mixed_test.sh` (165 lines, 54 s)
- `tests/unsent_brief_test.sh` (433 lines, 47 s)
- `tests/wait_lead_heads_test.sh` (492 lines, 36 s)
- `tests/unmerged_conflict_test.sh` (285 lines, 26 s)
- `tests/stuck_work_watch_test.sh` (329 lines, 47 s)

**Done when:** the epic's list under **Moving a bash test to Go** holds for each test above.
