---
kind: code
status: ready
fix: true
depends_on: []
touches: [tests/select_tests_test.sh]
estimate_lines: 40
easy: true
---

# select_tests_test.sh does not go red when a PR adds a test-map row

Twice in this release a PR that added a row to scripts/test-map.tsv went red on select_tests_test.sh, because the test's fixture lacked the test file the new row names: https://github.com/ashourixyz/swarm-dev/pull/1730 (test-shard 2) and https://github.com/ashourixyz/swarm-dev/pull/1717 (test-shard 1, tests/review_idle_test.sh). The fixture copies the real map (tests/select_tests_test.sh:65) but only a fixed set of test files, so each new row costs a red run and a fix push.

Have the fixture carry a stand-in for every test file the real map names, so a new row is covered at once, and keep the cases that check one row's selection.

**Done when:**
- Adding a row to scripts/test-map.tsv that names a new test file leaves select_tests_test.sh green, with no edit to the test.
- Each case goes red when its part is removed, proved on a worktree copy without .git; the PR quotes the FAIL lines.
