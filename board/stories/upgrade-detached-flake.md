---
kind: code
status: ready
depends_on: []
touches: ["tests/upgrade_detached_test.sh:the TERM while a restart is under way case"]
estimate_lines: 20
easy: true
fix: true
---

# upgrade_detached_test.sh sends its mid-restart TERM only once the restart has reached its hint

`the builder cut off mid-restart is left with its resume hint, the tally counts it` (tests/upgrade_detached_test.sh:154) failed on main at f8f7cf4 (#2860, run 51808696767). It wanted one `b1: left on 0.21.0: ... claude --resume s1 ...` line and got none. It also failed on pg-forms-file-go's PR (test-shard 13). Neither change touches upgrade.

The case TERMs the run (:150) as soon as herdr's call log shows `agent start b1` (:148). The `slowstart` stub only makes the start slow. Whether the run has recorded b1's resume hint by the time the TERM lands depends on timing, so the TERM can come before the point the case means to cut.

Wait before the TERM, up to the same 30 s, for the mark that the run is inside b1's restart with its hint recorded: the hint or state file the run writes for b1, or the line that names it. Then send the TERM. Change nothing in swarm.sh or the Go.

**Done when:**
- With `sleep 0.5` added before the hint is written in a local copy of the code, the case passes with the fix and fails without it. The PR quotes both runs and names the copy.
- tests/upgrade_detached_test.sh passes 15 runs in a row (it is SLOW, so use `make test TESTS=tests/upgrade_detached_test.sh JOBS=1`), and the PR quotes the count.
