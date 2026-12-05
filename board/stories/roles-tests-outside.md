---
kind: code
status: blocked
epic: port-board-readers
port: true
depends_on: [board-store, helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines]
needs: board-store and the helper epics (helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines): this epic is planned ahead of them, so every story waits until they land
touches: [tests/roles_test.sh:ROLE_GROUPS read, tests/roles_test.sh:policy body read]
estimate_lines: 70
easy: true
---

# tests/roles_test.sh checks the role list through swarm.sh policy, not by reading bin/swarm.sh's text

Tests-only, on the bash. tests/roles_test.sh reads ROLE_GROUPS and the policy() case body with sed. Rewrite those two reads only: take the roles from `swarm.sh policy` with an unknown role, whose die text lists roles() (bin/swarm.sh:618), and run `swarm.sh policy <role>` for each, checking it prints `<cli> <model> <effort>`. The perl/sed sweep of commands/*.md and the bin/lib/*.sh start_agent callers stays: it reads callers, not the code being ported. Show each rewritten check fails on the bash.

**Done when:**
- tests/roles_test.sh no longer reads bin/swarm.sh with sed or grep; only the commands/*.md and start_agent-caller sweep reads source. It passes on the bash. The PR body has two FAIL lines from a worktree copy: one with the `docs)` arm of policy() removed, one with an extra role in ROLE_GROUPS that has no arm.
