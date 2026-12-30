---
kind: code
status: blocked
port: true
epic: port-leftovers
depends_on: [close-says-no-such-agent]
needs: close-says-no-such-agent (its new case in tests/close_test.sh)
touches: [tests/close_test.sh, tests/epic_finish_test.sh, cmd/swarm/moved_close_test.go, scripts/test-map.tsv:close tests, scripts/test.sh:close tests]
estimate_lines: 458
easy: false
---

# Move the slow bash tests of close and an epic's finish to Go

Needs close-says-no-such-agent, which changes tests/close_test.sh and adds a case there: move that case too. Follow **Moving a bash test to Go** in the epic. These 2 tests are 1374 lines and take 84 machine seconds in a full CI run:

- `tests/close_test.sh` (1021 lines, 41 s)
- `tests/epic_finish_test.sh` (353 lines, 43 s)

**Done when:** the epic's list under **Moving a bash test to Go** holds for each test above.
