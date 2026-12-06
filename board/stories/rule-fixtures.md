---
kind: code
status: blocked
epic: port-story
port: true
depends_on: [start-fixtures, start-caller-fixtures, readers-exit, port-agent-starts]
needs: start-fixtures: the herdr and claude stubs and masks. start-caller-fixtures: its `swarm.sh conduct` fixture's setup.; the epics this one waits on (readers-exit, port-agent-starts): this epic is planned ahead of them, so every story waits until they land
touches: [tests/diff_fixtures_rules.sh, tests/diff_fixtures_codex.sh:project brief case]
estimate_lines: 220
easy: false
---

# Differential fixtures for the review and conduct briefs under each setting their rules read, on the bash

No deps in this epic. Uses start-fixtures' stubs and start-caller-fixtures' conduct setup. Tests only. The rules in bin/lib/build.sh:21-436 branch on settings (merge, sign_commits, codex, goal, merge_costs, demote_kinds and the like). New tests/diff_fixtures_rules.sh, one fixture per value that changes a line: `swarm.sh _review-brief` (round 1 and round 2, with and without demote_kinds), and `swarm.sh conduct <epic>` and `swarm.sh conduct --backlog` with the conductor's brief file compared byte for byte. The codex fallback prompts (project_rules at bin/swarm.sh:1374,1459) are tests/diff_fixtures_codex.sh's: add a case there only if none carries a project brief.

From the plan PR's codex pass: its mutation breaks conduct_merge_rule (which the conduct and review fixtures expand), not merge_rule, which only story_brief expands (bin/lib/build.sh:591).

**Done when:**
- (1) tests/diff_run.sh --base origin/main HEAD is clean on every new fixture. (2) On a worktree copy without .git, with merge_rule's merge = agent sentence dropped and with startable_rule's text changed, the trees differ on the matching fixtures; quoted. (3) scripts/select-tests.sh --run passes.
