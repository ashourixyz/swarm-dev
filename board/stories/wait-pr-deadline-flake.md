---
kind: code
status: ready
fix: true
touches: [tests/wait_pr_test.sh]
estimate_lines: 80
easy: false
---

# tests/wait_pr_test.sh's deadline check fails now and then in the merge queue

The check `queued to the deadline: reads within a poll of it (last read 8s before the end)` in tests/wait_pr_test.sh failed in the merge queue twice, on code that did not change it. It failed on https://github.com/ashourixyz/swarm-dev/pull/1310 on 2026-12-05, in test-shard 7, and on https://github.com/ashourixyz/swarm-dev/pull/1332 on 2026-12-06, where it dropped the PR from the queue. It dropped https://github.com/ashourixyz/swarm-dev/pull/1199 the same way later that day. A rerun passed both times.

Find why the last read can land further from the deadline than the check allows on a loaded runner, and fix the test or the code under it, whichever is wrong. A fixture that waits on wall time should wait for the event it needs instead. Do not widen the bound without a reason the PR body gives.

**Done when:**
- The cause is named in the PR body, with the evidence (the failed run's log, or a local loop that reproduces it).
- The check passes 50 runs in 50 under CI's settings, run in the PR's own CI or locally at JOBS=4, and the PR body says which.
- If the fix is in the code, a case in tests/wait_pr_test.sh fails when the fix is removed (proved on a worktree copy, as AGENTS.md says).
