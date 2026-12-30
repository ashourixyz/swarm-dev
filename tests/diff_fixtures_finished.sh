# shellcheck shell=bash
# diff_fixtures_finished.sh — tests/speed_run.sh's fixtures for the finished-story count (board.sh's
# stories_finished, which next's epic_built reads). Each builds a project whose board is docs/ in its
# own git repo, with one active epic e and one story s that a commit deletes, and runs swarm.sh next:
# next sends e to conduct when s counts as finished, and to planning when it does not. The binary's
# _finished entry reads the history in a tree with its marker under bin/ported/, and finished.py in an
# older one. Each makes no gh or herdr call it needs answered, so FX_CALLS names none. speed_run.sh
# sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says what a
# fixture sets.
# shellcheck disable=SC2034 # speed_run.sh reads the FX_ settings

# FIN_DATE: every commit's author and committer date, so both trees' runs read the same history.
FIN_DATE="2026-12-01T00:00:00Z"

# fin_git <args>... — git in the fixture's project, with a fixed author, date and no signing.
fin_git() {
  GIT_AUTHOR_DATE="${FIN_DATE}" GIT_COMMITTER_DATE="${FIN_DATE}" \
    git -C "${P}" -c user.name=t -c user.email=t@example.com -c commit.gpgsign=false "$@"
}

# fin_project — diff_empty_project's project as P, with active epic e and story s (epic e, status
# ready, kind code) committed, and the command the tree's swarm.sh next.
fin_project() {
  diff_empty_project
  P="${ROOT}/proj"
  mkdir -p "${P}/docs/epics" "${P}/docs/stories" "${P}/src"
  printf -- '---\nstatus: active\n---\n\n# e\n' > "${P}/docs/epics/e.md"
  printf -- '---\nepic: e\nstatus: ready\nkind: code\n---\n\n# s\n' > "${P}/docs/stories/s.md"
  echo 1 > "${P}/src/a"
  fin_git add -A && fin_git commit -qm "seed"
  FX_CMD=(bash "${TREE}/bin/swarm.sh" next)
}

# fin_drop <subject> [<path> <line>]... — one commit that deletes s and adds each <line> to its <path>.
fin_drop() {
  local subject="$1"; shift
  fin_git rm -q docs/stories/s.md
  while [[ $# -ge 2 ]]; do mkdir -p "$(dirname "${P}/$1")"; echo "$2" >> "${P}/$1"; shift 2; done
  fin_git add -A && fin_git commit -qm "${subject}"
}

# fin_merge <subject> [<path> <line>]... — fin_drop's change on a branch of its own, as a PR's commit,
# merged with --no-ff as <subject>: a merge of two parents, whose first-parent diff deletes s.
fin_merge() {
  local subject="$1"; shift
  fin_git checkout -q -b fin-pr
  fin_drop "Work on the PR" "$@"
  fin_git checkout -q -
  fin_git merge -q --no-ff -m "${subject}" fin-pr
  fin_git branch -q -D fin-pr
}

# A story PR's merge, its subject naming story/s: s counts, so next sends e to conduct.
fx_finished_story_merge() { fin_project; fin_merge "Merge pull request #1 from o/story/s"; }
