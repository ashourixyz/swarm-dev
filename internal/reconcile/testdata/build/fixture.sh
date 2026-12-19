#!/usr/bin/env bash
# fixture.sh <root> <wt> <upstream> — the git repos of one case, for record.sh and build_test.go alike:
# <root>/origin.git, its clone <root>/project on main, and the story's worktree <root>/project-wt/s on
# story/s. It prints the head of the PR that merged.
#   wt         none: no worktree, at: its HEAD is the PR's head, dirty: at with an untracked file,
#              ahead: its HEAD is one commit past it, behind: the PR's head is one commit past HEAD and
#              only origin's refs/pull/7/head has it, missing: no repo has the PR's head
#   upstream   current, behind: origin's main is one commit past the checkout, none: main tracks
#              nothing, gone: origin cannot be fetched
set -euo pipefail
root="$1"; wt="$2"; upstream="$3"
export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1
export GIT_AUTHOR_NAME=t GIT_AUTHOR_EMAIL=t@example.com GIT_COMMITTER_NAME=t GIT_COMMITTER_EMAIL=t@example.com
project="${root}/project"; tree="${root}/project-wt/s"; head=""
commit() { git -C "$1" commit -q --allow-empty -m "$2"; }

git init -q --bare -b main "${root}/origin.git"
git clone -q "${root}/origin.git" "${project}" 2>/dev/null
commit "${project}" base
git -C "${project}" push -q -u origin main >/dev/null

if [[ "${wt}" != none ]]; then
  git -C "${project}" worktree add -q -b story/s "${tree}"
  commit "${tree}" work
  head="$(git -C "${tree}" rev-parse HEAD)"
fi
case "${wt}" in
  none) head="$(git -C "${project}" rev-parse HEAD)" ;;
  dirty) echo new > "${tree}/new" ;;
  ahead) commit "${tree}" more ;;
  missing) head=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa ;;
  behind)
    git -C "${tree}" push -q origin HEAD:refs/pull/7/head
    git clone -q "${root}/origin.git" "${root}/other"
    git -C "${root}/other" fetch -q origin refs/pull/7/head
    git -C "${root}/other" checkout -q FETCH_HEAD
    commit "${root}/other" updated-on-github
    git -C "${root}/other" push -q origin HEAD:refs/pull/7/head
    head="$(git -C "${root}/other" rev-parse HEAD)" ;;
esac
case "${upstream}" in
  behind)
    git clone -q "${root}/origin.git" "${root}/pusher"
    commit "${root}/pusher" later
    git -C "${root}/pusher" push -q origin main ;;
  none) git -C "${project}" branch -q --unset-upstream ;;
  gone) git -C "${project}" remote set-url origin "${root}/gone.git" ;;
esac
echo "${head}"
