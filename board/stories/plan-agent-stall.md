---
kind: code
status: ready
fix: true
touches: [bin/lib/lifecycle.sh:plan_lines, docs/reference-lead.md:planned, tests/wait_lead_test.sh:plan stall]
estimate_lines: 150
easy: false
---

# `wait --lead` reports a planning agent whose output has not changed for an hour

On 2026-12-05 the port-board-readers planner (`lead`, in scope-port-board-readers) stayed in one turn for over 4 hours. Its .swarm/port-board-readers/lead.json.partial did not change after 03:12 UTC, and `swarm.sh wait lead` returned only `busy` every 60 minutes. Builders have a stall check, but plan agents have none, so the lead found it only by reading the pane. A note sent with `tell` queued behind the endless turn and never arrived, and the lead had to close the pane and start the agent again.

`wait --lead` (plan_lines) prints `plan-stalled: <epic> <name> (output unchanged <N> min, working), exit: herdr pane close <pane>, then /swarm-dev:plan-epic <epic> (it starts that agent again from its .partial)` for a plan agent that herdr shows working while its output file and .partial are both missing or unchanged for PLAN_STALL_MINUTES (60). It prints it once per stall. An agent whose .partial changed in that time is not stalled.

**Done when:**
- A fixture plan swarm with a working agent whose .partial is 61 minutes old prints one `plan-stalled:` line naming the epic, the agent and its pane.
- The same fixture with a .partial 30 minutes old prints none.
- The next poll with no change prints no second line.
- Each case is in tests/wait_lead_test.sh and fails when its part of the fix is removed (proved on a worktree copy, as AGENTS.md says).
