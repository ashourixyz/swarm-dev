---
kind: code
status: ready
fix: true
touches: [tests/diff_run_order_test.sh]
estimate_lines: 80
easy: false
---

# tests/diff_run_order_test.sh's "ten runs in ten" check fails now and then on CI

The check `a step that ends before the command exits gives the same streams as one that ends after, ten runs in ten` (tests/diff_run_order_test.sh:242) failed on CI twice on 2026-12-05 with `exit 1: a: <tmp>/a`, on code that did not change it. It failed on main at 422f3cf3, in test-shard 14, and on the v0.35.0 release PR's merge-queue run (run 47578826508), where it dropped https://github.com/ashourixyz/swarm-dev/pull/1321 from the queue. A rerun passed both times. The v0.35.0 retro said to file a story if it failed again.

Find why one of the ten runs can differ, and fix the test or the code under it, whichever is wrong. If the cause is a timing assumption in the fixture, such as a background step's output racing the command's exit, make the fixture wait for what it needs rather than for time to pass. Do not lower the ten runs or allow a failure.

**Done when:**
- The cause is named in the PR body, with the evidence (the run's log, or a local loop that reproduces it).
- The check passes 50 runs in 50 under CI's settings, run in the PR's own CI or locally at JOBS=4, and the PR body says which.
- If the fix is in the code, a case in tests/diff_run_order_test.sh fails when the fix is removed (proved on a worktree copy, as AGENTS.md says).
