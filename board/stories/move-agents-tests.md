---
kind: code
status: ready
port: true
epic: port-leftovers
depends_on: []
touches: [tests/start_deadlines_test.sh, tests/step_up_slow_start_test.sh, tests/escalate_ladder_test.sh, tests/escalate_triggers_test.sh, tests/agent_liveness_test.sh, tests/review_handoff_gaps_test.sh, tests/diff_fixtures_deliver.sh, tests/diff_fixtures_stall_scene.sh, cmd/swarm/moved_agents_test.go, scripts/test-map.tsv:agents tests, scripts/test.sh:agents tests]
estimate_lines: 751
easy: false
---

# Move the slow bash tests of agent starts and step-ups to Go

Needs nothing. Follow **Moving a bash test to Go** in the epic. These 5 tests are 2253 lines and take 269 machine seconds in a full CI run:

- `tests/start_deadlines_test.sh` (117 lines, 81 s)
- `tests/step_up_slow_start_test.sh` (167 lines, 29 s)
- `tests/escalate_ladder_test.sh` (647 lines, 25 s)
- `tests/escalate_triggers_test.sh` (497 lines, 43 s)
- `tests/agent_liveness_test.sh` (825 lines, 91 s)

**Done when:** the epic's list under **Moving a bash test to Go** holds for each test above.
