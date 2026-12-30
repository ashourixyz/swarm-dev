---
kind: code
status: ready
port: true
epic: port-leftovers
depends_on: []
touches: [tests/status_time_limit_test.sh, tests/flow_test.sh, tests/ci_health_test.sh, tests/grants_test.sh, tests/upgrade_reads_test.sh, tests/diff_fixtures_flow_ci_health.sh, tests/status_section_budget_test.sh, tests/status_section_times_test.sh, tests/test_helpers.sh, tests/upgrade_fixture.sh, cmd/swarm/moved_reports_test.go, scripts/test-map.tsv:reports tests, scripts/test.sh:reports tests]
estimate_lines: 633
easy: false
---

# Move the slow bash tests of status, flow, grants and upgrade's reads to Go

Needs nothing. Follow **Moving a bash test to Go** in the epic. These 5 tests are 1899 lines and take 290 machine seconds in a full CI run:

- `tests/status_time_limit_test.sh` (157 lines, 93 s)
- `tests/flow_test.sh` (703 lines, 89 s)
- `tests/ci_health_test.sh` (197 lines, 48 s)
- `tests/grants_test.sh` (640 lines, 30 s)
- `tests/upgrade_reads_test.sh` (202 lines, 30 s)

**Done when:** the epic's list under **Moving a bash test to Go** holds for each test above.
