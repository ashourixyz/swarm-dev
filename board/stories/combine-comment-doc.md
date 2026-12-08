---
kind: docs
status: ready
epic: v041-fixes-speed
fix: true
depends_on: []
touches: [docs/lead-by-hand.md:combining story PRs, skills/swarm-dev/SKILL.md:combining story PRs]
estimate_lines: 30
easy: true
---

# Tell a lead to comment `combined into #<n>` when they combine story PRs

https://github.com/ashourixyz/swarm-dev/issues/1615. Since https://github.com/ashourixyz/swarm-dev/pull/1599, reconcile keeps a story in review when the login that closed its PR comments `combined into #<n>`. Without that comment the story reopens and is rebuilt, as in the issue. The rule is written only in docs/reference-lead.md's reconcile section, where a lead about to combine PRs will not look.

Add a short step where a lead looks when they combine PRs: a "Combining story PRs into one" entry in docs/lead-by-hand.md, and one line in skills/swarm-dev/SKILL.md. Each says: close each folded PR with a comment `combined into #<n>` (exact text, case-sensitive) from the same login that closes it, and link to docs/reference-lead.md's reconcile entry for what follows. Every new line is its own list item or block, one sentence per line, as AGENTS.md says.

**Done when:**
- Both files carry the step with the exact comment text, and the link resolves.
- `tests/doc_check_test.sh` passes.
