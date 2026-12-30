---
kind: lead
status: ready
epic: bash-tools-out
port: true
depends_on: []
touches: [scripts/select_tests.py:load_map, tests/select_tests_test.sh]
estimate_lines: 10
---

# The test map skips a test that has been deleted

About 40 stories of no-more-bash delete bash tests at once. `scripts/select_tests.py` refuses a map that names a missing test, so each of them would edit the same rows of `scripts/test-map.tsv` and conflict.

**Scope:** `load_map` skips a listed test that is gone. A row left with no test selects none.

**Done when:** a map that names a deleted test loads and still selects the row's other tests, and `tests/select_tests_test.sh` shows it.
