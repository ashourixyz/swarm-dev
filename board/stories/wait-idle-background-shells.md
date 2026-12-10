---
kind: code
status: ready
fix: true
depends_on: []
touches: [internal/herdrwait/, cmd/swarm/poll_loop.go, bin/lib/agents.sh:wait idle]
estimate_lines: 180
easy: false
---

# wait --idle returns for an agent whose turn is over while its background shells run

On 2026-12-10 review agents waited 20 to 30 minutes to hand their builder a nudge: review-epic-ticket-go from 13:48 and review-frame-board-fields from 14:07 each printed "waiting for the builder's turn to end before sending the nudge", while the builder's pane showed its turn done at an empty prompt with "1 shell still running" (a test run in the background). The review agent waits on `swarm.sh wait --stall --idle <builder>`, which reads such an agent as busy. `tell` already reads that state as idle (tell_state, bin/lib/agents.sh:2544: turn_over and between_turns), so the two disagree and the review round stalls.

In Go (internal/herdrwait): have `wait --idle` call an agent idle on the same evidence tell_state uses: its session log ends on a reply that ended the turn, or herdr reads it done or idle with only background shells or swarm.sh waits live. An agent mid tool call stays busy, so no nudge lands during one.

**Done when:**
- With a stubbed session log whose last entry ended the turn and a background shell still running, `wait --idle` returns idle at once.
- An agent whose last entry is a tool call still running stays busy.
- The bash `wait --idle` path and `tell` give the same answer on both fixtures.
- Each case goes red when its part is removed, proved on a worktree copy without .git; the PR quotes the FAIL lines.
