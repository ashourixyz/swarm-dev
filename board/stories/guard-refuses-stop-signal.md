---
kind: code
status: ready
risk: high
touches: [hooks/merge-guard.sh:kill rules, internal/guard/stop.go, internal/guard/stop_test.go, docs/reference-merging.md:guard refusals]
estimate_lines: 140
---

# The guard refuses a STOP signal to an agent's process, in every session

From the v0.45.0 retro (memory note swarm-scoping-and-manual-steps, 2026-12-04). The lead froze agents with `kill -STOP`, which broke every pane's terminal, and the swarm had to be restarted. hooks/merge-guard.sh kills_others never reads the signal, and its kill rules apply only in agent sessions.

Change: in any session, the lead's too, the guard refuses `kill -STOP`, `-TSTP`, `-s STOP`, `-s TSTP`, `-17`, `-18` and `pkill`/`killall` with them, with a message naming `swarm.sh hold --lead` and `swarm.sh close`. `kill -CONT` passes. Product code this touches under bin/ or hooks/ moves to Go in the same PR, as the user asked in the v0.45.0 retro. The rule goes in internal/guard (Go), and merge-guard.sh calls it, as the guard's ported rules do.

**Done when:**
- (1) Go tests: each STOP form is refused in a lead and an agent session; -CONT and a plain kill of a pid of your own pass as today.
- (2) Breaking each rule turns its test red; the PR quotes each --- FAIL: line.
- (3) The guard refusal list in docs/reference-merging.md and AGENTS.md names it. go test ./... and scripts/select-tests.sh --run pass.
