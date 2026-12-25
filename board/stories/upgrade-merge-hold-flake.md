---
kind: code
status: ready
depends_on: []
touches: ["tests/upgrade_merge_hold_test.sh:teardown"]
estimate_lines: 30
easy: true
fix: true
---

# upgrade_merge_hold_test.sh waits for its background merge before teardown, so cleanup never races it

In the merge queue's run for #2836 (run 51698853437, test-shard 13), every assertion of tests/upgrade_merge_hold_test.sh passed, but the file failed at cleanup: `rm: cannot remove .../proj/.swarm/merge-o-r-main.lock: Is a directory`. A background merge the test starts outlives its teardown and makes that lock while the temp root is being removed. The file likely came in with #2825, which moved upgrade into the binary.

Have the test wait for, or end, every background process it starts before it removes its temp root: record each pid, and on exit `kill` it and `wait` for it within a bound. Then remove the root. Change no assertion.

**Done when:**
- The file passes 20 runs in a row under load (`for i in $(seq 20); do bash tests/upgrade_merge_hold_test.sh || break; done`, beside a parallel `scripts/test.sh` run). The PR quotes the count.
- No process the test started is still running after it exits: the test checks this itself with `ps` over the pids it recorded.
