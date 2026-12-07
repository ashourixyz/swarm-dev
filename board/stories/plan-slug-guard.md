---
kind: code
status: ready
fix: true
touches: [commands/plan-epic.md:writing stories, bin/lib/board.sh:story write guard, tests/board_pr_test.sh:slug guard]
estimate_lines: 140
easy: false
---

# A plan never overwrites another epic's story of the same slug

On 2026-12-06 the port-close plan wrote a story idle-switch over helpers-flow-queues' story of that slug, and made a dependency cycle; codex caught it. A plan that folds in an existing story on purpose (same topic) should say so. Filed for v0.39.0 on 2026-12-06, at the user's request.

board-pr open refuses a plan PR that changes a story file whose `epic:` on the base is another epic (or none), unless the plan's contradictions name the story as folded in. The refusal names the slug and its current epic.

It lands in Go where the code it changes is ported or being ported (AGENTS.md's Go-first rule); a fix to bash not yet ported stays small and says which port story picks it up.

**Done when:**
- A plan PR that overwrites another epic's story is refused; one that names the fold is allowed. This is in tests/board_pr_test.sh.
- Each case fails when its part is removed (proved on a worktree copy, as AGENTS.md says).
