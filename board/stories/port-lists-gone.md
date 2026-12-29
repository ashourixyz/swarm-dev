---
kind: code
status: ready
port: true
epic: port-leftovers
depends_on: []
touches: [docs/port/exit-codes.tsv, docs/port/sites.tsv, docs/port/tests.tsv, docs/port/README.md, tests/port_sites_test.sh, tests/port_tests_list_test.sh, tests/select_tests_test.sh, tests/swarm_commands.sh, tests/diff_fixtures_watch.sh, tests/concurrency_check_test.sh, scripts/test-map.tsv:port lists]
estimate_lines: 900
easy: false
---

# Delete the port's tracking lists

Needs nothing. Delete docs/port/exit-codes.tsv, sites.tsv and tests.tsv, with tests/port_sites_test.sh and tests/port_tests_list_test.sh, which check only them, and the README's lines for them.

swarm.sh merge matches a changed tests/ path against `touches` exactly, with no wildcard. If the work needs a tests/ file that is not listed, tell the conductor, who adds it in a board PR.

**Done when:**
- `git grep` finds no reader of a deleted file outside board/ and docs/port-leftovers/; the PR shows the command.
- The two deleted tests check nothing but the deleted lists; the PR quotes what each asserted.
