---
kind: code
status: ready
fix: true
touches: [scripts/board-only.sh, .github/workflows/diff-run.yml:gate, tests/board_only_test.sh]
estimate_lines: 120
easy: false
---

# The board-only gate compares a PR's head with its merge base, not with the base commit the event names

On 2026-12-05, board PR https://github.com/ashourixyz/swarm-dev/pull/1314 (only board/ files) ran diff-run, which failed: `DIFF usage stdout` with the new `tidy --board` line. The gate in .github/workflows/diff-run.yml runs scripts/board-only.sh against BASE_SHA, the PR's base commit as the event recorded it. The PR's branch had main merged in, which brought tidy-board's code. Compared with that older base, the PR looked like it changed bin/, so the gate let the run go ahead, and the run compared an old base with a newer tree. A rerun replays the same event and the same base, so it failed the same way. The PR needed `gh pr update-branch` to land.

scripts/board-only.sh compares the head with the merge base of BASE_SHA and the head (`git merge-base`), so only the PR's own changes count. A board PR whose branch has main merged in is then board-only, and the gated jobs skip as they should. Every job that runs the gate gets this, not only diff-run.

**Done when:**
- A fixture PR that changes only board/ files, on a branch that has a later main merged in (which changes bin/), is board-only, and the gate skips.
- A fixture PR that changes bin/ itself is not board-only, whatever main has done since.
- Each case is in tests/board_only_test.sh and fails when its part of the fix is removed (proved on a worktree copy, as AGENTS.md says).
