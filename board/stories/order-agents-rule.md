---
kind: docs
status: ready
epic: stage3-order
touches: [AGENTS.md:Working on this repository - the While the port to Go runs bullet]
estimate_lines: 8
easy: true
---

# AGENTS.md states the fix-inside-the-port rule and its two exceptions

A story PR, not a board PR: scripts/board-only.sh:8-10 passes only board/ paths, so this gets full CI. Cut it from a fetched origin/main, since three recent PRs changed AGENTS.md. In AGENTS.md's 'While the port to Go runs' bullet (§ Working on this repository), replace line 355 ('A fix to bash or Python not yet ported stays small and in place...') with the rule of HLD § 2. The rule: such a fix goes into the PR that ports that code, with its own test and a stage allow entry naming each line it changes. Exceptions: a bug that breaks the swarm's own loop gets a small fix in place, and its PR names the port story that picks it up. A one-sentence change to an agent's brief may land in place. Link board/hld/2026-12-13-swarm-dev-v0-48-port-by-velocity-operator-merges.md as a markdown link. One sentence per line, each its own line, no line lengthened past others (AGENTS.md:75-77). Lines :352-354 and :106-110 stay as they are. Run the humanizer pass and say so in the PR. stages-and-releases' docs-pass story waits on this one by depends_on (board/epics/stages-and-releases.md:49), so it merges before the v0.48.0 bump. So it carries no fix: true (see contradictions). No test is new, so no FAIL line is owed.

**Done when:**
- AGENTS.md's bullet states the rule and both exceptions, one per line, and links the v0.48 HLD by path. The PR quotes the new lines.
- `scripts/select-tests.sh --run` passes on the branch, and its run includes tests/doc_check_test.sh; quoted.
