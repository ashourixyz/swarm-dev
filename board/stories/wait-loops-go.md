---
kind: code
status: ready
fix: true
depends_on: [stall-wait-ends]
touches: [internal/herdrwait/poll_loop.go, internal/herdrwait/poll_loop_test.go, bin/lib/agents.sh:wait poll loop]
estimate_lines: 220
easy: false
---

# The wait loops poll from one Go process, with no fork per pass

Measured on 2026-12-09 23:38 on this machine (14 cores): 46% of CPU in system time, 38% user; 219 swarm.sh processes for 2 working agents of 51 (49 done); by command, wait --stall 113, _step 47, merge 39, watch --epic 7. A second board on a 32-core machine measured 50% system time, about 4,000 new processes a second and 572 swarm.sh processes for 42 working agents. Each loop polls about every second by forking head, sleep, tr, ps and gh.

Move the polling loop of `wait --stall` and `wait --idle` into the binary: one long-lived Go process that sleeps between reads and reads the agent's state, the session file and the process list itself, instead of a bash loop that forks head, tr, sleep and ps on every pass. Keep the poll interval and every exit line as they are.

**In Go:** new logic lands in Go, as a binary entry under `cmd/swarm/` with its marker in `bin/ported/` and its rules in a package under `internal/`; the bash it replaces keeps only the call, as AGENTS.md asks while the port runs.

**Done when:**
- A test counts process starts for a wait over 30 polls (the speed harness's strace count, or a stub PATH that logs each start) and shows a fixed number, not one or more per poll.
- Every exit line of wait --stall and wait --idle is unchanged (the existing tests pass).
- Each case goes red when its part is removed, proved on a worktree copy without .git; the PR quotes the FAIL lines.
