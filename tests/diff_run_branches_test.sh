#!/usr/bin/env bash
# diff_run_branches_test.sh — scripts/diff-run-branches.sh on a stacked story PR: a pull_request run on
# story/c also names the branch of each depends_on or stacked_on parent whose changes the head holds, so the
# diff-run check applies that parent's allow entry too. Story c depends on p, n, m and x, and its head
# (which, as a story PR does, deletes c's story file) is stacked on p:
# - p is open, and HEAD holds origin/story/p: it is named, after story/c.
# - g is p's parent, not c's: c's head holds g's changes through p, so g is named after p. p's
#   depends_on names c again and g's names p, and each story is still read once.
# - n is open, but origin/story/n has a commit HEAD does not hold: it is left out.
# - m's PR has merged (its story has left the base's board), though HEAD holds its branch: left out.
# - x has no allow entry in the checkout: left out.
# A story stack_on_clash stacked on p, through its stacked_on with no depends_on, names p and g too.
# Each parent gets one line on stderr saying what was done with it. A parent whose branch origin no
# longer has is left out, and a pull_request run on a branch that is no story/<slug> names no parent.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

REPO="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
ROOT="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${ROOT}" ] || { echo "mktemp -d failed" >&2; exit 1; }
trap 'rm -rf "${ROOT}"' EXIT
export HOME="${ROOT}/home"; mkdir -p "${HOME}"
export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1
export GIT_AUTHOR_NAME=t GIT_AUTHOR_EMAIL=t@t GIT_COMMITTER_NAME=t GIT_COMMITTER_EMAIL=t@t
fails=0
ok() { echo "ok   $1"; }
bad() { echo "FAIL $1: $2"; sed 's/^/  | /' "${ROOT}/err"; fails=$((fails + 1)); }

HEAD="${ROOT}/head"
mkdir -p "${HEAD}/scripts" "${HEAD}/board/stories"
cp "${REPO}/scripts/diff-run-branches.sh" "${HEAD}/scripts/"
git -C "${HEAD}" init -q -b story/c
# commit <msg> — commit everything in the checkout; prints the commit.
commit() {
  git -C "${HEAD}" add -A
  git -C "${HEAD}" commit -q --allow-empty -m "$1"
  git -C "${HEAD}" rev-parse HEAD
}
# entry <slug> — this checkout's allow entry for story <slug>.
entry() {
  mkdir -p "${HEAD}/scripts/allow/stage-1"
  printf -- '---\nstory: %s\nkind: stage\n---\n\n# %s\n' "$1" "$1" > "${HEAD}/scripts/allow/stage-1/$1.md"
}

printf -- '---\nkind: code\ndepends_on: [p, n, "m", x]  # p stacks c\n---\n\n# c\n' > "${HEAD}/board/stories/c.md"
for s in n m x; do printf -- '---\nkind: code\n---\n\n# %s\n' "${s}" > "${HEAD}/board/stories/${s}.md"; done
printf -- '---\nkind: code\ndepends_on: [g, c]\n---\n\n# p\n' > "${HEAD}/board/stories/p.md"
printf -- '---\nkind: code\ndepends_on: [p]\n---\n\n# g\n' > "${HEAD}/board/stories/g.md"
commit "the board" > /dev/null
rm "${HEAD}/board/stories/m.md"
BASE="$(commit "m merged")"
# n's branch: a commit off the base that the head never takes in.
N_TIP="$(git -C "${HEAD}" commit-tree -p "${BASE}" -m "n's change" "${BASE}^{tree}")"
entry g
G_TIP="$(commit "g's change, which p stacks on")"
entry p
P_TIP="$(commit "p's change, which c stacks on")"
entry c; entry n; entry m
rm "${HEAD}/board/stories/c.md"
commit "c's change, which deletes its story" > /dev/null
git -C "${HEAD}" update-ref refs/remotes/origin/story/p "${P_TIP}"
git -C "${HEAD}" update-ref refs/remotes/origin/story/g "${G_TIP}"
git -C "${HEAD}" update-ref refs/remotes/origin/story/n "${N_TIP}"
git -C "${HEAD}" update-ref refs/remotes/origin/story/m "${BASE}"
git -C "${HEAD}" update-ref refs/remotes/origin/story/x "${BASE}"

# branches <event> [NAME=value...] — run the checkout's diff-run-branches.sh, its stdout in ${ROOT}/out
# and its stderr in ${ROOT}/err; exit 0 or say why.
branches() {
  local event="$1" rc=0; shift
  env -u HEAD_REF -u HEAD_SHA -u BASE_REF GITHUB_EVENT_NAME="${event}" BASE_SHA="${BASE}" GITHUB_REPOSITORY=o/r "$@" \
    bash "${HEAD}/scripts/diff-run-branches.sh" > "${ROOT}/out" 2> "${ROOT}/err" || rc=$?
  [[ ${rc} == 0 ]] || { echo "exit ${rc}, not 0"; return 1; }
}
# says <name> <line> — the last run's stderr has the line <line>.
says() { if grep -qxF -- "$2" "${ROOT}/err"; then ok "$1"; else bad "$1" "no line '$2'"; fi; }

if ! branches pull_request HEAD_REF=story/c > "${ROOT}/why"; then bad "a stacked story PR's branches are read" "$(cat "${ROOT}/why")"
elif [[ "$(cat "${ROOT}/out")" != "story/c"$'\n'"story/p"$'\n'"story/g" ]]; then
  bad "open parents the head holds, p and its parent g, are named after the PR's own branch, each once, and no other" "printed: $(tr '\n' ' ' < "${ROOT}/out")"
else ok "open parents the head holds, p and its parent g, are named after the PR's own branch, each once, and no other"; fi
says "the parent named gets a line" "diff-run-branches: adds parent story/p: story c depends on it, and HEAD holds its head ${P_TIP}"
says "a parent's parent gets a line naming the story that depends on it" "diff-run-branches: adds parent story/g: story p depends on it, and HEAD holds its head ${G_TIP}"
says "a parent whose branch head the head does not hold gets a line" "diff-run-branches: leaves out parent story/n: HEAD does not hold its head ${N_TIP}"
says "a merged parent gets the merged skip line" "diff-run-branches: skips scripts/allow/stage-1/m.md (story/m): story m has left the board: the base ${BASE} has no board/stories/m.md, which ${BASE} removed, so its PR has merged"
says "a parent with no entry gets a line" "diff-run-branches: leaves out parent story/x: this checkout has no allow entry for it"

# With p's branch gone from origin (as when its PR merged and the branch was deleted), p is left out,
# and g, whose branch is still there, is still named through p's depends_on.
git -C "${HEAD}" update-ref -d refs/remotes/origin/story/p
if ! branches pull_request HEAD_REF=story/c > "${ROOT}/why"; then bad "a parent with no branch on origin is read" "$(cat "${ROOT}/why")"
elif [[ "$(cat "${ROOT}/out")" != "story/c"$'\n'"story/g" ]]; then bad "a parent with no branch on origin is left out" "printed: $(tr '\n' ' ' < "${ROOT}/out")"
else ok "a parent with no branch on origin is left out"; fi
git -C "${HEAD}" update-ref refs/remotes/origin/story/p "${P_TIP}"

# Story s was stacked on p by stack_on_clash: its stacked_on names p, and it has no depends_on. HEAD
# holds origin/story/p, so p is named as a depends_on parent is, and g after it through p's depends_on.
printf -- '---\nkind: code\nstacked_on: [p]  # stack_on_clash\n---\n\n# s\n' > "${HEAD}/board/stories/s.md"
if ! branches pull_request HEAD_REF=story/s > "${ROOT}/why"; then bad "a story stacked through stacked_on is read" "$(cat "${ROOT}/why")"
elif [[ "$(cat "${ROOT}/out")" != "story/s"$'\n'"story/p"$'\n'"story/g" ]]; then
  bad "a stacked_on parent the head holds is named as a depends_on parent is" "printed: $(tr '\n' ' ' < "${ROOT}/out")"
else ok "a stacked_on parent the head holds is named as a depends_on parent is"; fi
says "a stacked_on parent gets a line" "diff-run-branches: adds parent story/p: story s depends on it, and HEAD holds its head ${P_TIP}"
rm "${HEAD}/board/stories/s.md"

if ! branches pull_request HEAD_REF=fix/c > "${ROOT}/why"; then bad "a branch that is no story/<slug> is read" "$(cat "${ROOT}/why")"
elif [[ "$(cat "${ROOT}/out")" != "fix/c" ]]; then bad "a branch that is no story/<slug> names no parent" "printed: $(tr '\n' ' ' < "${ROOT}/out")"
else ok "a branch that is no story/<slug> names no parent"; fi

[[ ${fails} == 0 ]] || { echo "${fails} failed"; exit 1; }
echo "all passed"
