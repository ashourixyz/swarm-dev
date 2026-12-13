---
kind: lead
status: blocked
epic: stage3-order
depends_on: [readers-exit]
needs: readers-exit off the board: stage2-exit finished, which order-exit-hold holds behind order-board
---

# Lead: run the order walk again once readers-exit has left the board

Written `blocked` on readers-exit, so unblock readies it as stage 3 opens. Run order-board's order walk on main as it then stands, with live status read from .swarm/board-state, and check that each depends_on line order-board added is still there. It reads files only; it runs no `swarm.sh next`. If a code, docs or chore story under the Go rewrite HLD is `ready` outside port-merge's closure, groups 1 to 4 and port-board-pr, hold it with `swarm.sh hold --lead <slug> <why>`. Then fix its depends_on in a board PR. Quote the walk in the PR that finishes this story.

**Done when:**
- The finish PR quotes the walk on main after readers-exit left. It finds no such story `ready`, or names each one it found with its hold --lead line and the board PR that fixed its depends_on. It also quotes that each depends_on line order-board added is on main.
