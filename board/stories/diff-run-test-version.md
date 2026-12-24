---
kind: code
status: ready
depends_on: []
touches: ["tests/diff_run_test.sh:the events-at offset case"]
estimate_lines: 15
easy: true
fix: true
---

# diff_run_test.sh's events-at case reads the tree's own version, not a hardcoded 0.48.9

v0.48.10's release PR (#2821) fails test-shard (2) (job 159681944093) with `FAIL mutate: no '"version": "0.48.9"' in .claude-plugin/plugin.json`. diff-run-events-at (#2824) added the events-at offset case. At tests/diff_run_test.sh:264 it runs `mutate "${B}" .claude-plugin/plugin.json '"version": "0.48.9"' '"version": "0.48.10"'`. That text holds only while main is on 0.48.9, so the case fails on the release branch and on every later version.

Read the tree's own version from `${B}/.claude-plugin/plugin.json`, as diff_run.sh's version_of does (tests/diff_run.sh:378), and mutate it to the same version with one more character, such as `<v>0`. Fail with a clear line when the version cannot be read. The case tests the same thing as now: two versions of different length compare the same.

**Done when:**
- tests/diff_run_test.sh passes on main.
- It also passes with `.claude-plugin/plugin.json`'s version set to `0.48.10` and to `1.2.3` in a scratch copy. The PR quotes both runs.
- With the offset mask removed (tests/diff_run.sh, the events-at line in normalize), the case still goes red. The PR quotes the FAIL line.
- scripts/select-tests.sh --run passes.
