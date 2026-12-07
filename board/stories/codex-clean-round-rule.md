---
kind: code
status: ready
fix: true
touches: [bin/lib/build.sh:codex loop brief, docs/reference-building.md:codex loop, tests/review_agent_test.sh:clean round]
estimate_lines: 160
easy: false
---

# A codex round counts as clean when every finding left is a nit, a declined repeat or low value

The builder's codex loop and the review agent's gate need a round with no findings. On https://github.com/ashourixyz/swarm-dev/pull/1404 codex ran 17 rounds and never came back empty: rounds 4, 10 and 14 only repeated findings the builder had declined with a reason, and later rounds raised P3 edge cases. The review stopped, and the story missed v0.38.0. The user asked on 2026-12-06 that the swarm push back on nits and low-value findings. Filed for v0.39.0 on 2026-12-06, at the user's request.

A round counts as clean when every finding it raises is a nit, a repeat of a finding already declined on this PR with a reason (the PR body names it), or low value (P3, or a case the builder shows cannot happen). The builder records each such finding and why in the PR body's codex section, as today. The review agent reads that section and passes the gate on it. A P1 or P2 finding that is new is never cleared this way.

It lands in Go where the code it changes is ported or being ported (AGENTS.md's Go-first rule); a fix to bash not yet ported stays small and says which port story picks it up.

**Done when:**
- A PR body whose last round raised only declined repeats and a P3 passes the codex gate; one with a new P2 does not. This is in tests/review_agent_test.sh.
- docs/reference-building.md gives the rule.
- Each case fails when its part is removed (proved on a worktree copy, as AGENTS.md says).
