---
kind: code
status: ready
fix: true
depends_on: []
touches: [bin/lib/agents.sh:close]
---

# swarm.sh close finds an agent whose herdr name was cut at 32 characters

From the v0.39.0 retro (2026-12-07). Plan skeptics are named `skeptic-<slug>-<epic>`, which herdr cuts at 32 characters. `swarm.sh close` then refuses them ("nothing in .swarm/state is recorded as ..."), so 43 finished skeptics kept their panes until the lead closed each with `herdr pane close`, and the machine ran out of processes.

Close by the cut name when exactly one recorded agent's name cuts to it. It lands in Go where close is ported (port-close).
