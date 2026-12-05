---
kind: code
status: blocked
epic: port-reports
port: true
depends_on: [retro-diff-fixtures, port-board-readers, board-store, helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines, helpers-panes]
needs: retro-diff-fixtures: retro_scene, the git project with origin/HEAD and a tag; the epics this one waits on (port-board-readers, board-store, helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines, helpers-panes): this epic is planned ahead of them, so every story waits until they land
touches: [tests/diff_fixtures_retro_cmd.sh, tests/speed_list.txt:retro_default_tag line]
estimate_lines: 170
easy: false
---

# Tests-only: differential fixtures for retro's own rules: the default tag, its stops, the writer line and the default memory folder

Needs retro_scene from retro-diff-fixtures. Tests only. Planned ahead of its dependency epics (2026-12-04): it waits until foundation-exit, board-store, helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines, helpers-panes and port-board-readers land.
The retro fixtures planned so far (fx_retro_sections, fx_retro_lists*) pass --since and --memory. So retro_report's own rules (bin/lib/reports.sh:546-586) have no oracle. New tests/diff_fixtures_retro_cmd.sh over retro_scene:
- fx_retro_default_tag: no --since, with v0.9.0, v0.10.0 and v1.0.0-rc1 on origin/HEAD's branch and a v0.11.0 only on another branch, so the newest is v0.10.0 by number;
- fx_retro_dies: origin/HEAD unset, a branch with no v tag, --since naming a missing tag, --since with a bad name, --memory with no value, and an unknown flag: each exit 1 and its die;
- fx_retro_writer: the two trees run as plugin copies, so the second line reads `version <v>, not a git checkout`, and a second case with plugin.json unreadable;
- fx_retro_memory_worktree: SWARM_PROJECT names a worktree of the project and no --memory is given. The memory folder is named from the main checkout's path, and its notes are listed. Its path holds a space and a non-ASCII letter.
tests/speed_list.txt gains retro_default_tag.

**Done when:**
- (1) tests/diff_run.sh <main> <this branch> fx_retro_default_tag fx_retro_dies fx_retro_writer fx_retro_memory_worktree is clean, and no fixture makes a gh call.
- (2) fx_retro_default_tag's first line names v0.10.0, and fx_retro_memory_worktree lists a note from the main checkout's memory folder. The PR quotes them.
- (3) On a worktree copy without .git, fx_retro_default_tag goes red against main when newest_tag compares versions as text, and fx_retro_memory_worktree goes red when retro_report names the folder from PROJECT_DIR. The PR quotes the diffs.
- (4) scripts/select-tests.sh --run passes.
