---
kind: code
status: ready
fix: true
touches: [internal/merge/lead_pr.go, bin/lib/merge.sh:lead pr, docs/reference-merging.md:lead PRs, tests/merge_test.sh:lead pr]
estimate_lines: 180
easy: false
---

# A PR outside any story has a supported merge route for the lead

A config-only PR or the lead's own doc fix has no story or epic listing it, so swarm.sh merge refuses it and the user merges by hand (issue https://github.com/ashourixyz/swarm-dev/issues/692; on 2026-12-05 the sonnet_share config PR). Filed for v0.39.0 on 2026-12-06, at the user's request.

Add `swarm.sh merge --lead <PR URL>`: for a green PR the lead opened, with no story, it records the PR as the lead's own and merges under the same holds (protected paths, costs, dropped lines) and CI wait as a story PR.

It lands in Go where the code it changes is ported or being ported (AGENTS.md's Go-first rule); a fix to bash not yet ported stays small and says which port story picks it up.

**Done when:**
- merge --lead lands a green lead PR outside a story and still holds one on a protected path under merge_protected = off. This is in tests/merge_test.sh.
- Each case fails when its part is removed (proved on a worktree copy, as AGENTS.md says).
