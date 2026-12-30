---
kind: code
status: ready
port: true
epic: port-leftovers
depends_on: []
touches: [tests/tell_note_test.sh, tests/tell_queue_reach_test.sh, tests/tell_blocked_test.sh, tests/nudge_idle_test.sh, tests/conductor_wakes_test.sh, tests/flow_tell_refusals_test.sh, tests/tell_queue_fixture.sh, tests/tell_queue_test.sh, cmd/swarm/moved_tell_test.go, scripts/test-map.tsv:tell tests, scripts/test.sh:tell tests]
estimate_lines: 458
easy: false
---

# Move the slow bash tests of tell's queue, notes and wakes to Go

Needs nothing. Follow **Moving a bash test to Go** in the epic. These 5 tests are 1376 lines and take 380 machine seconds in a full CI run:

- `tests/tell_note_test.sh` (318 lines, 214 s)
- `tests/tell_queue_reach_test.sh` (308 lines, 75 s)
- `tests/tell_blocked_test.sh` (243 lines, 26 s)
- `tests/nudge_idle_test.sh` (238 lines, 35 s)
- `tests/conductor_wakes_test.sh` (269 lines, 30 s)

**Done when:** the epic's list under **Moving a bash test to Go** holds for each test above.
