---
kind: code
status: blocked
epic: port-story
port: true
depends_on: [start-fixtures, readers-exit, port-agent-starts]
needs: start-fixtures: FX_HERDR, the claude stub and tests/diff_run.sh's uuid and marker masks.; the epics this one waits on (readers-exit, port-agent-starts): this epic is planned ahead of them, so every story waits until they land
touches: [tests/diff_fixtures_brief.sh]
estimate_lines: 230
easy: false
---

# Differential fixtures for the builder's brief, on the bash

No deps in this epic. Uses start-fixtures' herdr and claude stubs and masks. Tests only. New tests/diff_fixtures_brief.sh, the same command on both trees, the brief compared byte for byte, with SWARM_HOME and rules.md pinned. `swarm.sh _brief <slug>` for: plain; an epic with check:; commit_trailers; sign_commits = true; codex on and off; merge human and agent; a project brief without a final newline and lesson-tagged AGENTS.md and CLAUDE.md lines, one in both; a board outside the repo; an untracked story; the epic's last story; no rules.md (its stderr line). Body fixture fx_brief_body runs the tree's binary directly with the SWARMDEV_ frame the fixture sets, never through swarm.sh (its frame starts awk, port-frame's), as board/stories/config-port.md:15 does: it runs nothing on a tree with no bin/ported/_brief, and on a tree with it fails when the entry exits non-zero or prints nothing.

**Done when:**
- (1) tests/diff_run.sh --base origin/main HEAD is clean on every new fixture, and each ends with its expected exit on the bash. (2) On a worktree copy without .git, with the epic's last-story cleanup line dropped, the two trees differ on that fixture; the PR quotes the diff. (3) scripts/select-tests.sh --run passes.
