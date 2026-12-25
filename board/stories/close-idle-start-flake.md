---
kind: code
status: ready
depends_on: []
touches: ["tests/reconcile_arms_test.sh:waits_on"]
estimate_lines: 15
easy: true
fix: true
---

# reconcile_arms_test.sh waits for the closing waiter's exec before it reads the waiter's command line

`_close-idle-start with a pid starts the waiter on it` (tests/reconcile_arms_test.sh:124) failed in the merge queue run for #2834 (run 51702070844, test-shard 14). It wanted `review-a w:r <pid>` and got `[bash]`. #2834 changes only board files, and main's CI was green before and after.

`waits_on` (:122) reads the waiter's args with `ps` as soon as `.swarm/closing/review-a.pid` exists. The pid is written once the background child forks, before it execs `_close-when-idle`. A `ps` in that gap shows the forked shell, so the test depends on timing.

Make `waits_on` poll, at most 5 s at 0.1 s steps, until the args contain `_close-when-idle`, and then print as now. Change nothing in swarm.sh.

**Done when:**
- With `sleep 0.3` added before the exec in a local copy of `_close-idle-start`, the test still passes with the fix and fails without it. The PR quotes both runs.
- tests/reconcile_arms_test.sh passes 20 runs in a row, and the PR quotes the count.
