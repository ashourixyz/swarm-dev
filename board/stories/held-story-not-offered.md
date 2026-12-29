---
kind: code
status: ready
fix: true
depends_on: []
touches: [internal/next/step.go:readBuildable, internal/next/step_test.go, cmd/swarm/next.go:StepDeps, internal/stalls/stalls.go:startable, internal/stalls/stalls_test.go, cmd/swarm/stalls.go:Board]
estimate_lines: 70
easy: true
---

# A story the lead holds is never offered as ready work

Needs nothing. Fixes https://github.com/ashourixyz/swarm-dev/issues/2583. The PR body has `Fixes #2583`, so the merge closes it.

#2129 left held stories out of `next`'s front and idle lines. Two places still offer them: `next`'s step (`readBuildable`, for `conduct <epic>` and the one-off `story <slug>`), and `swarm.sh stalls`'s `idle: ... is ready with no build`. Read the lead's holds in both and skip a held story. A held one-off whose build has started is still named by `resume`.

**Done when:**
- With every buildable story held, `next` names no conduct or story step and does not say that nothing is open; `stalls` prints no idle line for them.
- Releasing the hold brings each line back. Tests cover held, released and started.
