# shellcheck shell=bash
# diff_fixtures_finished.sh — tests/diff_run.sh's fixtures for the finished-story count (board.sh's
# stories_finished, which next's epic_built reads). Each builds a project whose board is docs/ in its
# own git repo, with one active epic e and one story s that a commit deletes, and runs swarm.sh next:
# next sends e to conduct when s counts as finished, and to planning when it does not. The binary's
# _finished entry reads the history in a tree with its marker under bin/ported/, and finished.py in an
# older one. Each makes no gh or herdr call it needs answered, so FX_CALLS names none. diff_run.sh
# sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says what a
# fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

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
# A squash-merged story PR: no branch named, but the commit changes code beside the story's deletion.
fx_finished_squash() { fin_project; fin_drop "Ship s (#2)" src/a 2; }
# A bookkeeping deletion (a board/ PR that also changes code), which events.tsv's finish line finished.
fx_finished_bookkeeping() {
  fin_project; fin_merge "Merge pull request #3 from o/board/tidy" src/a 3
  printf '2026-12-01T00:00:00Z\tfinish\ts\twa:pa\tok\n' > "${P}/.swarm/events.tsv"
}
# A re-scope: a board/ PR that changes only the board, which counts as nothing.
fx_finished_rescope() { fin_project; fin_merge "Merge pull request #4 from o/board/rescope"; }
# A slug added again: s's PR merged, then s is back on the board in no epic, so it is open.
fx_finished_again() {
  fin_project; fin_merge "Merge pull request #5 from o/story/s"
  mkdir -p "${P}/docs/stories"
  printf -- '---\nstatus: done\nkind: code\n---\n\n# s\n' > "${P}/docs/stories/s.md"
  fin_git add -A && fin_git commit -qm "Add s again"
}
# A story file with CRLF front matter, deleted by a commit that names no branch and changes only the
# board: it counts by its status, done, read through the \r. Its epic's other story t, LF, leaves in a
# re-scope first and counts as nothing; next's own read of a deleted story's epic (epic_story_gone)
# finds e on t alone, as it reads e\r on s. So next sends e to conduct only when s counts.
fx_finished_crlf() {
  fin_project
  printf -- '---\r\nepic: e\r\nstatus: done\r\nkind: code\r\n---\r\n\r\n# s\r\n' > "${P}/docs/stories/s.md"
  printf -- '---\nepic: e\nstatus: ready\nkind: code\n---\n\n# t\n' > "${P}/docs/stories/t.md"
  fin_git add -A && fin_git commit -qm "Mark s done, and plan t"
  fin_git rm -q docs/stories/t.md && fin_git commit -qm "Merge pull request #6 from o/board/rescope"
  fin_drop "Drop the done story"
}
# The _finished entry itself over a story PR's merge, for tests/nopy_list.txt: its stdout, stderr and
# exit status are dropped, and a tree with no bin/ported/_finished runs nothing, so both trees match
# and the run shows only whether the entry starts a program it must not.
fx_finished_body() {
  fin_project; fin_merge "Merge pull request #1 from o/story/s"
  if [[ -f "${TREE}/bin/ported/_finished" ]]; then
    # shellcheck disable=SC2016 # the inner bash expands $1 to $3
    FX_CMD=(bash -c 'bash "$1" _finished "$2" docs/ HEAD "$3" > /dev/null 2>&1; exit 0' _ \
      "${TREE}/bin/swarm.sh" "${P}/docs" "${P}/.swarm/events.tsv")
  else
    FX_CMD=(true)
  fi
}
