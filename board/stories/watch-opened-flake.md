---
kind: code
status: ready
fix: true
touches: [tests/watch_opened_test.sh:cleanup]
estimate_lines: 60
easy: true
---

# tests/watch_opened_test.sh no longer fails on its temp-dir cleanup

watch_opened_test.sh fails now and then on its temp-dir cleanup (issue https://github.com/ashourixyz/swarm-dev/issues/698). Filed for v0.39.0 on 2026-12-06, at the user's request.

Find the race (a background watch still writing into the root when the trap removes it) and make the trap stop it first, with stop_test_group.

It lands in Go where the code it changes is ported or being ported (AGENTS.md's Go-first rule); a fix to bash not yet ported stays small and says which port story picks it up.

**Done when:**
- The PR names the cause, and the file passes 50 runs in 50 at JOBS=4, in CI or locally, the PR says which.
- Each case fails when its part is removed (proved on a worktree copy, as AGENTS.md says).
