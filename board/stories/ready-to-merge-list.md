---
kind: code
status: ready
touches: [cmd/swarm/stalls.go:ready, internal/stalls/ready.go, docs/reference-lead.md:stalls, tests/stalls_test.sh:ready]
estimate_lines: 120
easy: false
---

# swarm.sh stalls --ready lists PRs that passed review and wait only on a merge

There is no plain list of PRs whose review passed on their current head and that wait only on a merge (a user of another swarm wrote swarm-ready-list.sh). Filed for v0.39.0 on 2026-12-06, at the user's request.

Add `swarm.sh stalls --ready`: one line per such PR, with its head and who merges it (the swarm, or the user and why).

It lands in Go where the code it changes is ported or being ported (AGENTS.md's Go-first rule); a fix to bash not yet ported stays small and says which port story picks it up.

**Done when:**
- On a stand-in board with a passed PR, a held PR and an unreviewed one, --ready prints only the first two with who merges each. This is in tests/stalls_test.sh.
- Each case fails when its part is removed (proved on a worktree copy, as AGENTS.md says).
