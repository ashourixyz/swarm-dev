# shellcheck shell=bash
# diff_fixtures_fix_main_slug.sh — tests/diff_run.sh's fixtures for fix_main_wrote and fix_main_slug_why
# (bin/lib/board.sh): whether swarm.sh wrote a fix-main- story, and why a planner's story may not take
# that slug. story --strict (build_story, bin/lib/build.sh) reads both, and board-pr open
# (cmd/swarm/board_pr.go) reads the why line. A base tree runs them in bash; a head tree with
# the binary's _fix-main-slug entry (its marker under bin/ported/) runs that. Each fixture runs on one
# of three slugs: fix-main-abc1234, which events.tsv's main-red line names, so fix_main wrote it;
# fix-main-go, a planner's; and plain-story. It makes no gh or herdr call, so FX_CALLS names none.
# diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says
# what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# FMS_SHA: the sha of main-red's line in events.tsv, which fix-main-abc1234 starts with.
FMS_SHA=abc1234ffffffffffffffffffffffffffffffffff

# fms_project — a project at ${ROOT}/proj, cloned from a bare origin with one commit on main, its board
# at docs/, and events.tsv with a main-red line for FMS_SHA. The command's cwd is the project.
fms_project() {
  P="${ROOT}/proj"
  git init -q --bare -b main "${ROOT}/origin.git"
  git init -q -b main "${P}"
  mkdir -p "${P}/.claude/swarm" "${P}/docs/stories" "${P}/.swarm"
  : > "${P}/.claude/swarm/config"
  printf '# the board\n' > "${P}/docs/stories/README.md"
  git -C "${P}" add -A
  git -C "${P}" -c user.name=fx -c user.email=fx@example.com -c commit.gpgsign=false commit -q -m board
  git -C "${P}" remote add origin "${ROOT}/origin.git"
  git -C "${P}" push -q origin main 2>/dev/null
  git -C "${P}" fetch -q origin
  printf '2026-12-01T09:01:00Z\tmain-red\t%s\tw:p1\tok\n' "${FMS_SHA}" > "${P}/.swarm/events.tsv"
  # The tree's binary is built here, where a git checkout builds it, so the command does not spend its
  # time on the build.
  # shellcheck disable=SC2016 # the inner bash expands $1
  bash -c 'source "$2" && binary_path "$1"' _ "${TREE}" "$(tree_binary_sh "${TREE}")" > /dev/null 2>&1 || true
  FX_CWD="${P}"
}

# fms_story <slug> — story --strict <slug>, the story on the board with status: blocked. fix_main_wrote
# and fix_main_slug_why run before the status check, so a slug they pass stops at "is not status:
# ready" and starts nothing, and one they refuse stops with the why line.
fms_story() {
  fms_project
  printf -- '---\nkind: code\nstatus: blocked\n---\n\n# %s\n' "$1" > "${P}/docs/stories/$1.md"
  FX_ENV=(HERDR_ENV=1 HERDR_PANE_ID=w:lead)
  FX_CMD=(bash "${TREE}/bin/swarm.sh" story --strict "$1")
}

# fms_board_pr <slug> — board-pr open fm, in its worktree on board/fm with the story <slug> and a file
# outside the board, both uncommitted. fix_main_slug_why's check of each untracked fix-main- story runs
# first, so a fix-main- slug stops with its line, fix_main's own too, and plain-story passes it and
# stops at the file outside the board, before anything is pushed.
fms_board_pr() {
  fms_project
  local wt="${ROOT}/proj-wt/_board-fm"
  git -C "${P}" worktree add -q -b board/fm "${wt}" origin/main
  printf -- '---\nkind: code\nstatus: ready\n---\n\n# %s\n' "$1" > "${wt}/docs/stories/$1.md"
  printf 'outside\n' > "${wt}/outside.txt"
  printf 'a body\n' > "${ROOT}/body.md"
  FX_CMD=(bash "${TREE}/bin/swarm.sh" board-pr open fm "A board PR" "${ROOT}/body.md")
}

# story --strict on a fix-main- slug fix_main wrote: it passes, and stops at its status.
fx_fix_main_slug_story_wrote() { fms_story fix-main-abc1234; }
# story --strict on a planner's fix-main- slug: refused with the why line.
fx_fix_main_slug_story_planner() { fms_story fix-main-go; }
# story --strict on a plain slug: it passes, and stops at its status.
fx_fix_main_slug_story_plain() { fms_story plain-story; }
# board-pr open with an untracked story fix_main wrote: refused with the why line all the same.
fx_fix_main_slug_board_pr_wrote() { fms_board_pr fix-main-abc1234; }
# board-pr open with a planner's fix-main- story: refused with the why line.
fx_fix_main_slug_board_pr_planner() { fms_board_pr fix-main-go; }
# board-pr open with a plain story: past the check, refused for the file outside the board.
fx_fix_main_slug_board_pr_plain() { fms_board_pr plain-story; }
