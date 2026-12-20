#!/usr/bin/env bash
# fixture.sh <root> <rel> <pulled> [<when>:<file>=<front matter>]... — the project of one case, for record.sh
# and ready_test.go alike: the git repo <root>/project on main, with its board in <rel> ("" for a board at
# the root, else a folder with a slash after it), and the temp folder <root>/tmp. It prints the board PR's
# merge commit, then each path the PR changes.
#   prev:  a file as it was on the board the PR merged onto
#   pr:    as the PR left it
#   later: as a PR merged after it left it, pulled with it
# <file> is under <rel>, or outside it with a ../, and without its .md. Its front matter's lines are separated by ;, and "gone" deletes it.
# With <pulled> no, the checkout stays on the board the PR merged onto.
set -euo pipefail
root="$1"; rel="$2"; pulled="$3"; shift 3
export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1
export GIT_AUTHOR_NAME=t GIT_AUTHOR_EMAIL=t@example.com GIT_COMMITTER_NAME=t GIT_COMMITTER_EMAIL=t@example.com
project="${root}/project"
git init -q -b main "${project}"
mkdir -p "${project}/${rel}stories" "${project}/${rel}epics" "${root}/tmp"

# put <when> <field>... — commits each of that when's files.
put() {
  local when="$1" f v; shift
  for f in "$@"; do
    [[ "${f}" == "${when}:"* ]] || continue
    f="${f#*:}"; v="${f#*=}"; f="${rel}${f%%=*}.md"
    if [[ "${v}" == gone ]]; then git -C "${project}" rm -q "${f}"
    else mkdir -p "${project}/${f%/*}"; printf -- '---\n%s\n---\n' "${v//;/$'\n'}" > "${project}/${f}"; fi
  done
  mkdir -p "${project}/${rel}stories" "${project}/${rel}epics"   # git rm takes a folder it empties
  git -C "${project}" add -A
  git -C "${project}" commit -q --allow-empty -m "${when}"
}
put prev "$@"; prev="$(git -C "${project}" rev-parse HEAD)"
put pr "$@"; oid="$(git -C "${project}" rev-parse HEAD)"
put later "$@"
[[ "${pulled}" != no ]] || git -C "${project}" update-ref HEAD "${prev}"
echo "${oid}"
git -C "${project}" diff --name-only "${prev}" "${oid}"
