---
kind: code
status: ready
port: true
epic: port-leftovers
depends_on: []
touches: [tests/codex_unavailable_timeout_test.sh, tests/codex_unavailable_test.sh, tests/fallback_reviewer_test.sh, tests/codex_retry_test.sh, tests/codex_rate_limit_test.sh, tests/codex_unavailable_fixture.sh, cmd/swarm/moved_codex_test.go, scripts/test-map.tsv:codex tests, scripts/test.sh:codex tests]
estimate_lines: 216
easy: false
---

# Move the slow bash tests of codex-review's failures and fallback to Go

Needs nothing. Follow **Moving a bash test to Go** in the epic. These 4 tests are 648 lines and take 250 machine seconds in a full CI run:

- `tests/codex_unavailable_timeout_test.sh` (80 lines, 107 s)
- `tests/codex_unavailable_test.sh` (87 lines, 79 s)
- `tests/fallback_reviewer_test.sh` (331 lines, 38 s)
- `tests/codex_retry_test.sh` (150 lines, 26 s)

**Done when:** the epic's list under **Moving a bash test to Go** holds for each test above.
