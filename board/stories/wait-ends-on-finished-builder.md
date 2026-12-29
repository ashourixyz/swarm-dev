---
kind: code
status: ready
fix: true
loop: true
depends_on: []
touches: [internal/waitagent/command.go:Stopped, internal/waitagent/command_test.go, tests/wait_stall_test.sh:plain wait, docs/reference-building.md:wait]
estimate_lines: 40
easy: true
---

# A plain swarm.sh wait returns when the builder's turn is already over

Needs nothing. Fixes https://github.com/ashourixyz/swarm-dev/issues/2581. The PR body has `Fixes #2581`, so the merge closes it.

`settleDeps` gives a turn-over check only to `--idle` and `--stall`. When Claude's session still reads busy after the turn ended, a plain `swarm.sh wait <slug>` runs its whole hour. Give it the check `--stall` has (`Stopped`, which is `turnStopped`), not `turnIdle`: a builder with its own background test still running holds the wait.

Look at one risk: just after wait's own nudge or resume, before the new turn is logged, it must not return `done` for the old turn. Guard that if a test shows it.

**Done when:**
- A finished builder whose session reads busy ends a plain wait at the first poll with `idle` or `done`; the test fails on main.
- `TestWaitStallEndsOnAQuestion` passes unchanged, and a test covers the nudge case.
