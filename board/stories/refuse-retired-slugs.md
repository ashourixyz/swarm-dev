---
kind: code
status: ready
fix: true
loop: true
depends_on: []
touches: [internal/boardpr/checks.go:slug names, internal/boardpr/checks_test.go, commands/plan-epic.md:slug names, docs/reference-lead.md:slug names]
estimate_lines: 50
easy: true
---

# A story or epic slug that ends like a retired agent's name is refused

Needs nothing. Fixes https://github.com/ashourixyz/swarm-dev/issues/3129. The PR body has `Fixes #3129`, so the merge closes it.

A retired agent is renamed `<name>-done`, or `-done<n>`, and a dozen places tell a retired agent by that ending alone (`git grep '"-done"' internal`). The story next-plan-lead-done has such a name, so at 23:20 on 2026-12-29 `swarm.sh tidy` closed its live builder and its review agent as retired, and the lead restarted them by hand.

`swarm.sh board-pr open` already refuses slugs with a prefix the swarm keeps for itself. Refuse a new story's or epic's slug that ends in `-done` with any digits after it too, and say why and to pick another. Do not teach each reader to tell the two apart. A slug on the base already is left alone, so an old board can still be edited. commands/plan-epic.md and the docs name the rule beside the prefixes.

**Done when:**
- `board-pr open` refuses a new `x-done` and `x-done2`, takes `x-done-y` and `done-x`, and takes an edit to a slug the base has. A test for each, and the refusal fails on main.
