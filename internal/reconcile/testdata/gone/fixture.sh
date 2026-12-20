#!/usr/bin/env bash
# fixture.sh <root> <board> <steps> — the project of one case, for record.sh and gone_test.go alike: the git
# repo <root>/project, with one commit, then <steps>, which is shell over the functions below. <board> is
# the board's folder in the project, . for the project itself, or .. for one outside it, <root>/out, which
# git does not track. It prints the board's path.
set -euo pipefail
root="$1"; place="$2"; steps="$3"
export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1
export GIT_AUTHOR_NAME=t GIT_AUTHOR_EMAIL=t@example.com GIT_COMMITTER_NAME=t GIT_COMMITTER_EMAIL=t@example.com
project="${root}/project"
case "${place}" in .) board="${project}" ;; ..) board="${root}/out" ;; *) board="${project}/${place}" ;; esac
# shellcheck disable=SC2034 # a case's steps name it
P=https://github.com/o/r/pull

# new <folder>/<slug> <line>... — the item's file with those front-matter lines, and a status: line in its
# body, which only fm reads; not committed.
new() {
  local f="${board}/$1.md"; shift
  mkdir -p "${f%/*}"
  { echo ---; printf '%s\n' "$@"; printf '%s\n' --- "status: body" "body: text"; } > "${f}"
}
# put — new, committed. cut <folder>/<slug> — a commit deletes the item. gone — put, then cut.
put() { new "$@"; git -C "${project}" add -f -- "${board}/$1.md"; git -C "${project}" commit -q -m "put $1"; }
cut() { git -C "${project}" rm -q -- "${board}/$1.md"; git -C "${project}" commit -q -m "cut $1"; }
gone() { put "$@"; cut "$1"; }
# lost <folder>/<slug> — the file goes from the checkout alone.
lost() { rm "${board}/$1.md"; }
# state <folder>/<slug> <line>... — its board state. block <slug> — its escalated block.
state() {
  local f="${project}/.swarm/board-state/$1"; shift
  mkdir -p "${f%/*}"; printf '%s\n' "$@" > "${f}"
}
block() { mkdir -p "${project}/.swarm/escalated"; echo block > "${project}/.swarm/escalated/$1"; }
# shut <folder>/<slug> — its board state cannot be read.
shut() { chmod 000 "${project}/.swarm/board-state/$1"; }

git init -q -b main "${project}"
mkdir -p "${board}"
git -C "${project}" commit -q --allow-empty -m base
eval "${steps}"
echo "${board}"
