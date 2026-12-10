---
kind: code
status: ready
fix: true
depends_on: []
touches: [internal/stall/wait_ends.go, internal/stall/wait_ends_test.go, bin/lib/agents.sh:wait --stall exit]
estimate_lines: 160
easy: false
---

# wait --stall ends once its agent is done or gone, and only one runs per agent

Measured on 2026-12-09 23:38 on this machine (14 cores): 46% of CPU in system time, 38% user; 219 swarm.sh processes for 2 working agents of 51 (49 done); by command, wait --stall 113, _step 47, merge 39, watch --epic 7. A second board on a 32-core machine measured 50% system time, about 4,000 new processes a second and 572 swarm.sh processes for 42 working agents. Each loop polls about every second by forking head, sleep, tr, ps and gh. Most of the wait --stall loops were watching agents that had already finished.

Make `swarm.sh wait --stall <agent>` exit (with a line saying why) once its agent is done, closed or retired, or its story has left the board; and make a second wait --stall on the same agent exit at once, naming the one already running.

**In Go:** new logic lands in Go, as a binary entry under `cmd/swarm/` with its marker in `bin/ported/` and its rules in a package under `internal/`; the bash it replaces keeps only the call, as AGENTS.md asks while the port runs.

**Done when:**
- A test where the watched agent is done ends the wait within one poll, with its line; one where it is working keeps waiting.
- A test starting a second wait --stall on the same agent ends it at once, naming the first.
- Each case goes red when its part is removed, proved on a worktree copy without .git; the PR quotes the FAIL lines.
