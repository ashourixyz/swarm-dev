---
kind: code
status: ready
fix: true
depends_on: []
touches: [cmd/swarm/lead_stop.go, cmd/swarm/bridge.go]
estimate_lines: 120
easy: false
---

# The stop hook kills its _step at the deadline, so none is left under pid 1

A user on 0.42.0 reported detached `swarm.sh _step` processes left under pid 1, 157 at one point. On main the lead's Stop hook runs `_step` and gives up on it after 45 s (internal/leadstop/verdict.go:14, cmd/swarm/lead_stop.go:158), but at that deadline swarmOut returns without stopping the child (cmd/swarm/lead_stop.go:217, and its comment at :103-106). bridge.go:46 starts bash with a plain exec.Command, with no context and no process group, and `_step` can wait up to 120 s for the step lock (internal/next/step_cache.go:27). So each turn end that runs past 45 s leaves a bash behind.

Stop the child and its children at the deadline: exec.CommandContext with Cancel and WaitDelay, or run it under bash's `within`. A process group needs syscall, which the layer rules allow only in cmd/swarm/signals.go, so either put the group start there or use a form the rules allow.

**Done when:**
- A stubbed `_step` that sleeps past the deadline is gone, with its children, within 5 s of the deadline, and the hook still returns its verdict.
- A `_step` that answers in time is unchanged.
- `go test ./internal/layers/` passes.
- Each case goes red when its part is removed, proved on a worktree copy without .git; the PR quotes the FAIL lines.
