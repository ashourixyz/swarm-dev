---
kind: code
status: later
depends_on: []
touches: [bin/lib/board.sh:next conductor line, docs/reference-lead.md:next]
---

# next names an unblocked epic with no conductor, and every held story, before its slow reads

From the v0.40.0 retro (2026-12-07). helpers-ci-gate-modes, the front of the Go port, had every dependency done and no conductor, and four of its stories sat `kind: lead`, `held_for: paused` in local board-state from 2026-11-24 to 2026-12-07. `swarm.sh next` printed `wait conduct-helpers-ci-gate-main` instead, and its `escalated` lines were cut by its 30-second limit, so nobody saw either until the user caught the lead idle.

next prints, first and from local reads only, `conduct <epic>` for each active epic whose own depends_on epics are all closed (by open_item's rules) and which has no `conduct-<epic>` agent, and `held <slug> (<held_for>), exit: swarm.sh reset <slug> <reason>` for each story whose board-state has `held_for:`. It lands in Go where next is ported (port-next).
