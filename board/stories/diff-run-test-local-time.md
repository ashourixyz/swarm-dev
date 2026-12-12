---
kind: code
status: ready
touches: [tests/diff_run_test.sh:case 1 clean run]
estimate_lines: 60
easy: true
---

# diff_run_test.sh's clean case runs a fixed set of fixtures, not all of them

Found in the v0.45.0 retro. Case (1) of tests/diff_run_test.sh runs every fixture on disk on two trees (661 on main on 2026-12-12). In v0.45.0's window, builders' local runs of the file were killed 32 times, 5 of them at 1800 s on 2026-12-12 (prq-fixtures, next-body-nopy, next-starts-gaps, prq-pr-switch, prq-heads-switch). Each new fixture makes it slower. CI's side was handled by https://github.com/ashourixyz/swarm-dev/pull/1891, which gave it its own shard. The diff-run job (.github/workflows/diff-run.yml) already runs every fixture, base against head, on each PR. So the test does not need to run them all again.

Change case (1) to run a fixed set: the fixtures it names for masked rows (next's and status's run-times.tsv rows, resend_backlog while a backlog conductor runs) and one fixture from each tests/diff_fixtures_<area>.sh file, picked by a rule the test states (its first fx_ function, say). Keep the comment at the top of the file in line with what case (1) now covers, and say there that the diff-run job covers every fixture. Tests stay bash, as every tests/*_test.sh is.

**Done when:**
- (1) tests/diff_run_test.sh passes on CI, and the PR body quotes its time on CI's shard before and after the change.
- (2) On a worktree copy without .git, a fixture in the set changed in copy b turns case (1) red; the PR quotes the FAIL line.
- (3) scripts/select-tests.sh --run passes.
