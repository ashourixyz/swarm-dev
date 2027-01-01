---
status: active
parent: nothing-waits-unnoticed
depends_on: []
---

# The misses are on the board, and the swarm records who noticed each new one

One goal of `nothing-waits-unnoticed`, whose Problem section gives the evidence.

**Done when:**

1. The lead writes a table of the private log's misses onto the board, one row for each kind: its count, who noticed first, and the child, story or issue that fixes it or the reason none does.
   The user has checked that it holds no private detail.
2. Each row that names a child states the test that child must have, or why it cannot have one. The child's own Done when holds it to that test.
3. Starting from the `lead-woken` events `wait --lead` logs today, the code that detects a waiting item or a stop records that the swarm noticed it, and `swarm.sh intervene user-caught` stays the record of what the user noticed first.
4. `swarm.sh flow` prints both counts for its window, and prints `not measured` in place of 0 where nothing was recorded.
   It is a measure only, and this epic sets no target for it.

Out of scope: fixing any miss, a target for the counts, and the private log itself, which stays off the board.

**Constraints:** the parent's Constraints and Non-goals hold here.

**Areas:** internal/sections/flow_incidents.go:who noticed first, internal/leadlines/lines.go:Fold, cmd/swarm/next_nowait.go:nowait, docs/reference-logs.md:intervene and noticed, board/epics/nothing-waits-unnoticed.md:the miss table

**Your part:** check that the miss table holds no private detail, before its PR opens: the repo is public, so a PR publishes it.
