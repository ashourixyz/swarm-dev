---
kind: code
status: ready
touches: [bin/lib/lifecycle.sh:lead_queue prompt lines, docs/reference-lead.md:prompt line, tests/lead_queue_wait_test.sh]
estimate_lines: 160
easy: false
---

# wait --lead says again when an agent's question has waited an hour

A user of another swarm saw a conductor's or builder's question wait 3, 5.5, 6 and 14 hours on different days. `wait --lead` prints a `prompt: <agent> (<kind>), exit: <exit>` line once per stop. If the lead misses it, nothing says so again while the agent sits there. That happens when the lead's watcher was not running, or the line came while the lead worked on something else.

Have `wait --lead` print the line again for an agent still stopped on the same prompt each `question_minutes` (a new setting, default 60), with how long it has waited: `prompt: <agent> (<kind>) waiting <N> min, exit: <exit>`. The line stays once per stop until then. `swarm.sh status` lists each such agent under Waiting on you, with its wait.

**Done when:**
- An agent stopped on a prompt for longer than question_minutes gets a second `prompt:` line naming its wait, and one stopped for less gets none. This is in tests/lead_queue_wait_test.sh.
- `swarm.sh status` lists the agent and its wait under Waiting on you.
- The setting is in docs/method.md's settings table and CONFIG_KEYS, and docs/reference-lead.md gives the line.
- Each case fails when its part is removed (proved on a worktree copy, as AGENTS.md says).
