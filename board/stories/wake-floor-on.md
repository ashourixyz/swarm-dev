---
kind: chore
status: ready
epic: wake-floor
depends_on: []
touches: [".claude/swarm/config:wake_action_floor"]
estimate_lines: 2
easy: true
fix: true
---

# Set wake_action_floor to 20 in this board's config

The user chose it on 2026-12-26, which is wake-floor-go's **You:** step. With it set, a conductor's wake is held when, over the last 7 days, under 20% of that wake reason's wakes led to action. That covers `watch:no-checks` and, since wake-floor-reland (#2905), `wait:busy`. A wake that needs action is never held.

Set the line `wake_action_floor = 20` in .claude/swarm/config, in the file's own form for a setting. Change nothing else.

**Done when:** `swarm.sh config wake_action_floor` prints 20 on the PR's branch, and the PR quotes that line. `make check` and scripts/select-tests.sh --run pass.
