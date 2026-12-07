---
kind: code
status: ready
fix: true
touches: [internal/merge/protected.go:grant, bin/lib/merge.sh:protected hold, docs/reference-merging.md:protected paths, tests/merge_rules_test.sh:grant]
estimate_lines: 140
easy: false
---

# An HLD merge grant also lifts the protected-path hold, when merge_protected says so

`merge_protected = on` lets swarm.sh merge land a story PR on a protected path (.github/, .claude/, hooks/, a root Makefile) only under `merge = agent`. Under `merge = human`, a PR the HLD's `merge` grant covers still waits for the user on those paths. A user of another swarm keeps a note for it. Filed for v0.39.0 on 2026-12-06, at the user's request.

With `merge_protected = on`, an HLD `merge` grant lifts the protected-path hold too, and merge says so. Other holds stay.

It lands in Go where the code it changes is ported or being ported (AGENTS.md's Go-first rule); a fix to bash not yet ported stays small and says which port story picks it up.

**Done when:**
- Under merge = human with a merge grant and merge_protected = on, a protected-path PR merges; with merge_protected = off it is held. This is in tests/merge_rules_test.sh.
- Each case fails when its part is removed (proved on a worktree copy, as AGENTS.md says).
