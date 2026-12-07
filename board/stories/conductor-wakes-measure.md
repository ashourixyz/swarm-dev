---
kind: code
status: ready
touches: [internal/sections/conductor_wakes.go, internal/sections/conductor_wakes_test.go, cmd/swarm/section.go:conductor_wakes, docs/reference-logs.md:conductor wakes, tests/conductor_wakes_test.sh]
estimate_lines: 220
easy: false
---

# flow reports what each conductor wake costs, why it woke and whether it acted

The measuring half of conductor-context-cost (https://github.com/ashourixyz/swarm-dev/pull/1404), split off after codex ran 17 rounds on the whole story. Reuse that PR's Go section code. Filed for v0.39.0 on 2026-12-06, at the user's request.

Add the flow section `conductor_wakes`: per wake, why it woke, the tokens it re-read, the turn's seconds and whether it acted; per reason, the share of wakes that acted and the event-to-action time; and the repo's pace (median and p90 CI time, review time per round, PR open rate, queue time). Read-only, no setting, no change to when conductors wake.

It lands in Go where the code it changes is ported or being ported (AGENTS.md's Go-first rule); a fix to bash not yet ported stays small and says which port story picks it up.

**Done when:**
- With stand-in session logs and events, the section's numbers match a hand count. This is in tests/conductor_wakes_test.sh.
- The PR body gives the numbers from this repo's last 7 days.
- Each case fails when its part is removed (proved on a worktree copy, as AGENTS.md says).
