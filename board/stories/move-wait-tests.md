---
kind: code
status: ready
port: true
epic: port-leftovers
depends_on: []
touches: [tests/wait_pr_deadline_test.sh, tests/wait_poll_loop_test.sh, tests/wait_past_test.sh, tests/epic_wait_session_test.sh, tests/next_agents_test.sh, tests/next_fixture.sh, tests/next_test.sh, tests/wait_pr_fixture.sh, tests/wait_pr_test.sh, cmd/swarm/moved_wait_test.go, scripts/test-map.tsv:wait tests, scripts/test.sh:wait tests]
estimate_lines: 591
easy: false
---

# Move the slow bash tests of wait and wait-pr's loops to Go

Needs nothing. Follow **Moving a bash test to Go** in the epic. These 5 tests are 1774 lines and take 332 machine seconds in a full CI run:

- `tests/wait_pr_deadline_test.sh` (227 lines, 82 s)
- `tests/wait_poll_loop_test.sh` (231 lines, 73 s)
- `tests/wait_past_test.sh` (217 lines, 35 s)
- `tests/epic_wait_session_test.sh` (412 lines, 89 s)
- `tests/next_agents_test.sh` (687 lines, 53 s)

**Done when:** the epic's list under **Moving a bash test to Go** holds for each test above.
