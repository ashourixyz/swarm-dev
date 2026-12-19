---
kind: chore
status: ready
depends_on: []
touches: [.claude/swarm/config:max_load]
estimate_lines: 1
easy: true
---

# Raise max_load from 3 to 4

The user approved it on 2026-12-19, as recorded in the v0.48 HLD § User decisions. The idle agent sessions alone kept the machine's load near 3 a core (`max_load = 3`, .claude/swarm/config:27). So `story --strict` held every conductor's ready stories for hours, even with no builds running.

Change `max_load = 3` to `max_load = 4` in .claude/swarm/config. Nothing else changes.

**Done when:**
- .claude/swarm/config:27 reads `max_load = 4`, and `swarm.sh config max_load` prints `4`.
- shellcheck, make check and scripts/select-tests.sh --run pass.
