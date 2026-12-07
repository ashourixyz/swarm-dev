---
kind: code
status: ready
fix: true
touches: [bin/lib/build.sh:story start, tests/backlog_test.sh:reused slug]
estimate_lines: 140
easy: false
---

# A story whose slug was used before starts once the old build is finished or abandoned

`swarm.sh story` refuses a slug whose old worktree or story/<slug> branch is still there, even when that build is long finished. `tidy` (https://github.com/ashourixyz/swarm-dev/pull/1307) clears some, but the refusal stays. A user of another swarm keeps a note for it. Filed for v0.39.0 on 2026-12-06, at the user's request.

When the old worktree holds nothing uncommitted or unpushed and its branch has no open PR (the checks tidy uses), clear them and start. Otherwise refuse as today, naming what holds it.

It lands in Go where the code it changes is ported or being ported (AGENTS.md's Go-first rule); a fix to bash not yet ported stays small and says which port story picks it up.

**Done when:**
- A reused slug with a clean, pushed old worktree and no open PR starts; one with uncommitted work is refused. This is in tests/backlog_test.sh.
- Each case fails when its part is removed (proved on a worktree copy, as AGENTS.md says).
