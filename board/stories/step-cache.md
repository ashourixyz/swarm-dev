---
kind: code
status: ready
fix: true
depends_on: []
touches: [internal/next/step_cache.go, internal/next/step_cache_test.go, bin/lib/lifecycle.sh:_step call]
estimate_lines: 160
easy: false
---

# _step shares one answer between callers for a few seconds

Measured on 2026-12-09 23:38 on this machine (14 cores): 46% of CPU in system time, 38% user; 219 swarm.sh processes for 2 working agents of 51 (49 done); by command, wait --stall 113, _step 47, merge 39, watch --epic 7. A second board on a 32-core machine measured 50% system time, about 4,000 new processes a second and 572 swarm.sh processes for 42 working agents. Each loop polls about every second by forking head, sleep, tr, ps and gh. 47 `_step` runs (next's step, used by the lead-stop hook, the drive and conductors) were working out the same answer at once.

Cache `_step`'s output under .swarm/ for a few seconds (a module constant), keyed on the board's latest change, so callers in that window read the cached answer, and a caller that finds a run already working waits for it rather than starting its own. Any board or events change makes the next call work it out afresh.

**In Go:** new logic lands in Go, as a binary entry under `cmd/swarm/` with its marker in `bin/ported/` and its rules in a package under `internal/`; the bash it replaces keeps only the call, as AGENTS.md asks while the port runs.

**Done when:**
- A test with ten callers at once runs the step's work once and gives all ten the same answer.
- A test that changes a story between two calls gets a fresh answer.
- Each case goes red when its part is removed, proved on a worktree copy without .git; the PR quotes the FAIL lines.
