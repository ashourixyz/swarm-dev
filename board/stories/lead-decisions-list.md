---
kind: code
status: ready
touches: [bin/lib/board.sh:tidy board, docs/reference-lead.md:decisions, tests/board_pr_test.sh:decisions]
estimate_lines: 90
easy: true
---

# swarm.sh tidy --board lists every "Decided by the lead" call for the user to read

On 2026-12-06 the lead took about 40 open plan calls as their plans proposed and wrote each into its epic under "Decided by the lead". The user has no one place to read them. Filed for v0.39.0 on 2026-12-06, at the user's request.

`swarm.sh tidy --board` adds a section listing each such line with its epic, newest first, so the user can read and overrule them in one place.

It lands in Go where the code it changes is ported or being ported (AGENTS.md's Go-first rule); a fix to bash not yet ported stays small and says which port story picks it up.

**Done when:**
- On a stand-in board with two epics holding such lines, tidy --board lists both with their epics. This is in tests/board_pr_test.sh.
- Each case fails when its part is removed (proved on a worktree copy, as AGENTS.md says).
