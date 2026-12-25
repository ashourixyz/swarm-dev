---
kind: code
status: ready
depends_on: []
touches: ["tests/usage_estimate_test.sh:the malformed-reading cases"]
estimate_lines: 10
easy: true
fix: true
---

# usage_estimate_test.sh's "a poll past it warns again" forces the read, so it no longer flakes

`a malformed reading: a poll past it warns again` (tests/usage_estimate_test.sh:139) failed on main twice on board-only commits: d20bd34 (run 51664777740) and c3c81d6 (run 51697589640). Each passed on rerun. Its poll (:138) runs with the default `SWARM_USAGE_EVERY`, so whether it counts as "past" the window the previous `SWARM_USAGE_EVERY=600` polls opened depends on how fast the test runs.

Give that poll `SWARM_USAGE_EVERY=0`, so it always reads the logs and warns. Change nothing else.

**Done when:**
- The case passes 20 runs in a row: `for i in $(seq 20); do bash tests/usage_estimate_test.sh || break; done`. The PR quotes the count.
- With the poll's old default restored, the case still means what it says: the PR shows the line it changed and why the forced read is the same check.
