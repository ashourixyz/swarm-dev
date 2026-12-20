# shellcheck shell=bash
# diff_fixtures_board_worktree.sh — tests/diff_run.sh's fixture for `swarm.sh story` with SWARM_PROJECT
# naming a board PR's worktree, <repo>-wt/_board-*: the story entry refuses it, naming the main checkout
# (internal/story's WorktreeGuard), where the tree before read the worktree's stale board. It runs in
# tests/diff_fixtures_start_callers.sh's callers_project with story s blocked, so the tree before stops
# at its status. diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its
# header says what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# story --strict s with SWARM_PROJECT naming ROOT/proj-wt/_board-x, a worktree of the project.
fx_story_board_worktree() {
  callers_project blocked code
  callers_git -C "${P}" worktree add -q -b board/x "${ROOT}/proj-wt/_board-x" 2>/dev/null
  FX_ENV+=("SWARM_PROJECT=${ROOT}/proj-wt/_board-x")
  FX_CMD=(bash "${TREE}/bin/swarm.sh" story --strict s)
}
