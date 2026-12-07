---
kind: code
status: ready
depends_on: [conductor-wakes-measure]
touches: [bin/settings/wake_action_floor, internal/sections/wake_delay.go, bin/lib/lifecycle.sh:conductor wakes, docs/method.md:wake_action_floor, tests/conductor_wakes_test.sh:tuning]
estimate_lines: 220
easy: false
---

# A wake_action_floor setting spaces out conductor wakes that rarely act, and never delays one that needs action

The tuning half of conductor-context-cost, on conductor-wakes-measure's numbers. Filed for v0.39.0 on 2026-12-06, at the user's request.

Add `wake_action_floor` (off by default). With it set, a wake reason that acted in under that share of its wakes over the window is spaced to the repo's own pace (no CI check before the repo's median CI time since the last push). A reason that needs action is never delayed: a red check, a finished review, a held or escalated story, a stop note, a lead note, a login or API error.

It lands in Go where the code it changes is ported or being ported (AGENTS.md's Go-first rule); a fix to bash not yet ported stays small and says which port story picks it up.

**Done when:**
- With the floor off, wakes are as today; with it on, a low-action reason is spaced and an action reason is not, in a stand-in test.
- The PR body shows event-to-action time is no worse for any acting reason.
- Each case fails when its part is removed (proved on a worktree copy, as AGENTS.md says).
