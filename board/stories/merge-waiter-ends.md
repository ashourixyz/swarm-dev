---
kind: code
status: ready
fix: true
depends_on: []
touches: [internal/merge/waiter_ends.go, internal/merge/waiter_ends_test.go, bin/lib/merge.sh:merge wait]
estimate_lines: 160
easy: false
---

# A merge waiting on a PR ends once that PR has merged or closed, or another merge already waits on it

Measured on 2026-12-09 23:38 on this machine (14 cores): 46% of CPU in system time, 38% user; 219 swarm.sh processes for 2 working agents of 51 (49 done); by command, wait --stall 113, _step 47, merge 39, watch --epic 7. A second board on a 32-core machine measured 50% system time, about 4,000 new processes a second and 572 swarm.sh processes for 42 working agents. Each loop polls about every second by forking head, sleep, tr, ps and gh. On the second board, 57 merge --board runs were waiting, the oldest for 3 hours 10 minutes, most for plans that had already merged.

Make `swarm.sh merge` (every form) exit with a line once the PR it waits on has merged or closed, and exit at once when another merge of the same PR is already waiting, naming it. Add a time limit on the whole wait (a module constant, longer than the merge queue's usual run) as a backstop, with a line saying to run the merge again.

**In Go:** new logic lands in Go, as a binary entry under `cmd/swarm/` with its marker in `bin/ported/` and its rules in a package under `internal/`; the bash it replaces keeps only the call, as AGENTS.md asks while the port runs.

**Done when:**
- A test where the PR merges elsewhere while a merge waits ends it with its line; one where it closes does the same.
- A test starting a second merge of the same PR ends it at once, naming the first.
- A test past the time limit ends the wait with its line.
- Each case goes red when its part is removed, proved on a worktree copy without .git; the PR quotes the FAIL lines.
