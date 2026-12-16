# shellcheck shell=bash
# diff_fixtures_split_critic.sh — tests/diff_run.sh's fixture for board-pr open's split critic check
# (board_pr, bin/lib/lifecycle.sh): the critic's answer counts as newer than the board PR's worktree
# only in a later whole second of mtime. It reuses eg_git and EG_GIT_ENV from
# diff_fixtures_epic_guard.sh. diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh,
# by a glob; its header says what a fixture sets.
# shellcheck disable=SC2034,SC2154 # diff_run.sh reads the FX_ settings; diff_fixtures_epic_guard.sh sets EG_GIT_ENV

# board-pr open scope-big, which sets epic big (active on origin/main) to split, with the split critic's
# answer later than the worktree's .git within the same second: refused, naming it. A tree that passes
# it (bash 5.1 or later, whose -nt reads nanoseconds) goes on to gh pr list, which no stub answers, and
# stops there with nothing committed or pushed.
fx_board_pr_split_same_second() {
  local p="${ROOT}/proj" wt="${ROOT}/proj-wt/_board-scope-big"
  mkdir -p "${p}/.claude/swarm" "${p}/docs/stories" "${p}/docs/epics" "${p}/.swarm/big"
  : > "${p}/.claude/swarm/config"; echo .swarm/ > "${p}/.gitignore"; echo '# Stories' > "${p}/docs/stories/README.md"
  printf -- '---\nstatus: active\n---\n\n# big\n' > "${p}/docs/epics/big.md"
  git init -q --bare "${ROOT}/origin.git"; git -C "${ROOT}/origin.git" symbolic-ref HEAD refs/heads/main
  eg_git -C "${p}" init -q; eg_git -C "${p}" remote add origin "${ROOT}/origin.git"
  eg_git -C "${p}" add -A; eg_git -C "${p}" commit -q -m init; eg_git -C "${p}" push -q origin HEAD:refs/heads/main
  eg_git -C "${p}" fetch -q origin
  eg_git -C "${p}" worktree add -q -b board/scope-big "${wt}" origin/main
  printf -- '---\nstatus: split\n---\n\n# big\n' > "${wt}/docs/epics/big.md"
  echo '{"findings": []}' > "${p}/.swarm/big/split-critic.json"
  perl -MTime::HiRes=utime -e 'utime(1609459200.25, 1609459200.25, $ARGV[0]) && utime(1609459200.75, 1609459200.75, $ARGV[1]) or exit 1' \
    "${wt}/.git" "${p}/.swarm/big/split-critic.json"
  echo "Split big." > "${ROOT}/body.md"
  FX_CWD="${p}"; FX_ENV=("${EG_GIT_ENV[@]}")
  FX_CMD=(bash "${TREE}/bin/swarm.sh" board-pr open scope-big "Split big" "${ROOT}/body.md")
}
