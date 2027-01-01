---
status: active
parent: nothing-waits-unnoticed
depends_on: []
---

# swarm.sh flow counts who noticed a problem first, the swarm or the user

One goal of `nothing-waits-unnoticed`, whose Problem section gives the evidence. The table of misses stays on the lead's machine, and each child holds the tests for its own kinds of miss.

**Done when:**

1. The swarm's own record of what it noticed is the `lead-woken` event, and `swarm.sh intervene user-caught` stays the record of what the user noticed first. `next`'s `no-wait:` line, which logs nothing today, logs one too.
2. `swarm.sh flow` prints both counts for its window, and prints `not measured` in place of 0 where nothing was recorded.
   It is a measure only, and this epic sets no target for it.

Out of scope: fixing any miss, a target for the counts, and publishing anything from the private log.

**Constraints:** the parent's Constraints and Non-goals hold here.

**Areas:** internal/sections/flow_incidents.go:who noticed first, cmd/swarm/next_nowait.go:nowait, docs/reference-logs.md:intervene and who noticed first

**Your part:** none.
