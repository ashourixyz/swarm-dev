---
kind: code
status: ready
fix: true
depends_on: []
touches: [Makefile:SLOW, .github/workflows/ci.yml:test-shard matrix]
estimate_lines: 20
easy: true
---

# diff_run_test.sh and flow_test_runs_test.sh join SLOW, so the merge queue stops timing them out

On 2026-12-11 the merge queue dropped https://github.com/ashourixyz/swarm-dev/pull/1848, https://github.com/ashourixyz/swarm-dev/pull/1849 and https://github.com/ashourixyz/swarm-dev/pull/1846 in a row on `TIMEOUT tests/diff_run_test.sh after 601s`, and another run on `TIMEOUT tests/flow_test_runs_test.sh after 600s`; each was requeued once, costing a full queue run. These are not flakes: on main's last 8 push runs test-shard 5, which holds diff_run_test.sh, took 490 to 644 seconds, the slowest of the 14 shards, against the 600 s limit for one file (scripts/test.sh:75). The Makefile's own rule (Makefile:23-28) says a file joins SLOW when the shard it shares runs longer than the SLOW shards do; SLOW gives it a CI shard of its own and three times TEST_FILE_TIMEOUT.

Add tests/diff_run_test.sh and tests/flow_test_runs_test.sh to SLOW, and keep ci.yml's shard count at least SLOW plus SERIAL's length, as tests/test_shard_test.sh checks.

**Done when:**
- Both files are in SLOW, and tests/test_shard_test.sh passes with the shard count it needs.
- On the PR's CI run, each of the two files runs on a shard of its own and passes under its tripled limit; the PR quotes each shard's duration.
- Removing either file from SLOW makes tests/test_shard_test.sh or the shard split report it, proved on a worktree copy without .git, or the PR says why no test can pin the timing.
