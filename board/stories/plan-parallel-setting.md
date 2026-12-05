---
kind: code
status: ready
fix: true
touches: [commands/swarm.md:More rules for the lead, bin/swarm.sh:CONFIG_KEYS, bin/swarm.sh:CFG_plan_parallel, docs/method.md:plan_parallel, docs/reference-planning.md:plans at once, tests/config_test.sh]
estimate_lines: 90
easy: true
---

# A plan_parallel setting says how many epics the lead plans at once

The lead plans at most 3 epics at once. The number is written into commands/swarm.md as `PLAN_PARALLEL (3)`, and docs/reference-planning.md says "up to three plans run at once". The user wants to set it per project (asked 2026-12-05): about 30 port epics still need plans, and each has taken 1 to 4 hours.

Add a setting `plan_parallel`, a whole number from 1, default 3. `swarm.sh config plan_parallel` prints it, and a value that is not a whole number from 1 fails at load with the line, as `sonnet_share` does. commands/swarm.md reads it with `swarm.sh config plan_parallel` in place of the fixed 3. docs/method.md's settings table gets the row, and docs/reference-planning.md names the setting in place of "three".

Plan agents and briefs are already named per epic (`<name>-<epic>`), so no names clash at any number. Each plan runs up to about 9 agents, so the row says a higher number costs more load and tokens.

**Done when:**
- With no `plan_parallel` line, `swarm.sh config plan_parallel` prints 3. With `plan_parallel = 5` it prints 5. With 0 or `2.5` the config fails to load, naming the line. These are in tests/config_test.sh.
- commands/swarm.md names the setting and no fixed number of plans.
- Each case fails when its part is removed (proved on a worktree copy, as AGENTS.md says).
