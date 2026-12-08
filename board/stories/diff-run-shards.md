---
kind: chore
status: blocked
epic: v041-fixes-speed
fix: true
depends_on: []
needs: the epics this one waits on (): this epic is planned ahead of them, so every story waits until they land
touches: [tests/diff_run.sh:SHARD option, tests/diff_run_test.sh:shard cases, .github/workflows/diff-run.yml:diff-run job, .github/workflows/diff-run.yml:the ten-run step, AGENTS.md:diff-run shards sentence]
estimate_lines: 150
easy: false
---

# diff-run's fixtures run split across parallel jobs, with one diff-run result

diff-run (.github/workflows/diff-run.yml) is one job: tests/diff_run.sh --base, then the merge fixtures ten times, 4.6 to 5.3 minutes on 2026-12-07. tests/diff_run.sh gains SHARD=i/N as scripts/test.sh has it: the fixtures, in their load order, go round-robin to N shards, and a shard runs only its own. The workflow runs a matrix of shards for the --base run and puts the ten-run step in its own job; a final job named diff-run needs them all and fails when any did, as ci.yml's test job does for test-shard. tests/diff_run.sh is the test harness, not swarm code: AGENTS.md's Go-first rule does not reach it. The PR quotes the job's wall time over the last 10 runs (before) and this PR's run, first shard start to the diff-run job's end (after).

**Done when:**
- (1) tests/diff_run_test.sh has a case where SHARD=1/3, 2/3 and 3/3 over a fixture set together run each fixture exactly once, and SHARD unset runs all. (2) The PR's own diff-run finishes in under 3 minutes, first shard start to the diff-run job's end. (3) The final diff-run job's check is a script step that reads the shards' results from the needs context. Run locally with one result set to failure, it exits non-zero; with all success, it exits 0. The PR quotes both runs. (4) zizmor passes. (5) AGENTS.md's diff-run paragraph says it runs in shards, its own sentence. Each case fails when its part is removed, proved on a worktree copy without .git (AGENTS.md).
