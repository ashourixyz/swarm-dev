#!/usr/bin/env bash
# tidy_worktrees_test.sh — swarm.sh tidy lists, and tidy --yes removes, only the worktrees under
# <repo>-wt/ that hold nothing to lose: a story gone from the board, clean, with its HEAD on origin
# (origin/<its branch>, or origin/main). It keeps, saying why, a worktree with an unpushed commit, one
# whose story is on the board, one with an uncommitted file, a board-pr worktree whose PR is open, a
# fresh board-pr worktree never pushed (its PR not opened yet), one a herdr pane is in and a locked one, and never lists the main checkout. origin is a local bare repo;
# herdr and gh are stubs on PATH: herdr answers from ${ROOT}/panes.json, and gh's `pr list` prints the
# open PRs' heads in ${ROOT}/open-heads, or fails while ${ROOT}/gh.fail exists.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

SWARM="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)/bin/swarm.sh"
tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${tmp}" ] || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
trap 'rm -rf "${ROOT}"' EXIT
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config"
# git reads no config of the user's (no signing key, no hooks), only what the fixture sets.
: > "${ROOT}/gitconfig"
export GIT_CONFIG_GLOBAL="${ROOT}/gitconfig" GIT_CONFIG_NOSYSTEM=1
export GIT_AUTHOR_NAME=t GIT_AUTHOR_EMAIL=t@t GIT_COMMITTER_NAME=t GIT_COMMITTER_EMAIL=t@t
unset GIT_CONFIG_COUNT GIT_CONFIG_PARAMETERS

P="${ROOT}/proj"; WTD="${ROOT}/proj-wt"
mkdir -p "${P}/.claude/swarm" "${P}/board/stories" "${P}/.swarm" "${ROOT}/bin"
printf 'board_dir = board\n' > "${P}/.claude/swarm/config"
echo .swarm/ > "${P}/.gitignore"
echo story > "${P}/board/stories/onboard.md"
git init -q --bare "${ROOT}/origin.git"; git -C "${ROOT}/origin.git" symbolic-ref HEAD refs/heads/main
git -C "${P}" init -q -b main
git -C "${P}" add -A
git -C "${P}" commit -qm init
git -C "${P}" remote add origin "${ROOT}/origin.git"
git -C "${P}" push -q -u origin main

echo '{"result":{"agents":[]}}' > "${ROOT}/agents.json"
printf '#!/bin/sh\nR="%s"\n' "${ROOT}" > "${ROOT}/bin/herdr"
cat >> "${ROOT}/bin/herdr" <<'STUB'
case "$1 $2" in
  "agent list") cat "$R/agents.json" ;;
  "pane list") cat "$R/panes.json" ;;
  *) echo "stub: unexpected herdr $*" >&2; exit 1 ;;
esac
STUB
printf '#!/bin/sh\nR="%s"\n' "${ROOT}" > "${ROOT}/bin/gh"
cat >> "${ROOT}/bin/gh" <<'STUB'
case "$1 $2" in
  "pr list") [ ! -e "$R/gh.fail" ] || exit 1; cat "$R/open-heads" ;;
  *) echo "stub: unexpected gh $*" >&2; exit 1 ;;
esac
STUB
chmod +x "${ROOT}/bin/herdr" "${ROOT}/bin/gh"

# wt <name> <branch> [push] — a worktree <repo>-wt/<name> on a new <branch> from origin/main, with one
# commit of its own, pushed to origin when the third argument is push.
wt() {
  git -C "${P}" worktree add -q -b "$2" "${WTD}/$1" origin/main
  echo "$1" > "${WTD}/$1/f-$1"
  git -C "${WTD}/$1" add -A
  git -C "${WTD}/$1" commit -qm "$1"
  [[ "${3:-}" != push ]] || git -C "${WTD}/$1" push -q -u origin "$2"
}
wt gone-pushed story/gone-pushed push
wt gone-unpushed story/gone-unpushed
wt onboard story/onboard push
wt gone-dirty story/gone-dirty push; echo scratch > "${WTD}/gone-dirty/scratch.txt"
wt _board-open board/open push
wt gone-pane story/gone-pane push; mkdir "${WTD}/gone-pane/sub"
wt gone-locked story/gone-locked push; git -C "${P}" worktree lock "${WTD}/gone-locked"
# No commit of its own and never pushed: its HEAD is origin/main's, so main contains it.
git -C "${P}" worktree add -q -b story/gone-main "${WTD}/gone-main" origin/main
# As board-pr start leaves one: on board/<name> at origin/main, before the first commit and push.
git -C "${P}" worktree add -q -b board/new "${WTD}/_board-new" origin/main
# A board PR pushed and merged: its commit is on origin/main, and origin/board/merged stays behind.
wt _board-merged board/merged push; git -C "${WTD}/_board-merged" push -q origin HEAD:main
echo board/open > "${ROOT}/open-heads"
printf '{"result":{"panes":[{"pane_id":"w:0","cwd":"%s"},{"pane_id":"w:7","cwd":"%s/gone-pane/sub"}]}}\n' "${P}" "${WTD}" > "${ROOT}/panes.json"

fails=0
is() { if [[ "$3" == "$2" ]]; then echo "ok   $1"; else echo "FAIL $1: want '$2', got '$3'"; fails=$((fails + 1)); fi; }
# tidy [--yes] — swarm.sh tidy from the main checkout, stdout and stderr in ${ROOT}/out.
tidy() {
  (cd "${P}" && env -u SWARM_PROJECT HERDR_ENV=1 HERDR_WORKSPACE_ID=w HERDR_PANE_ID=w:0 PATH="${ROOT}/bin:${PATH}" \
    bash "${SWARM}" tidy "$@" > "${ROOT}/out" 2>&1) || { echo "tidy $* exited $?:"; cat "${ROOT}/out"; }
}
# marked <remove|keep> — the names tidy's last run marked so, sorted, space-separated.
marked() { awk -v k="$1" '$1 == k { print $2 }' "${ROOT}/out" | LC_ALL=C sort | paste -sd' ' -; }
# why <name> — the reason tidy's last run gave for keeping <name>.
why() { awk -v n="$1" '$1 == "keep" && $2 == n { sub(/^ *keep +[^ ]+ +/, ""); print; exit }' "${ROOT}/out"; }
there() { local d out=""; for d in "$@"; do if [[ -d "${WTD}/${d}" ]]; then out+="${d} "; fi; done; echo "${out% }"; }
ALL=(_board-merged _board-new _board-open gone-dirty gone-locked gone-main gone-pane gone-pushed gone-unpushed onboard)

tidy
is "tidy lists only the gone, clean, pushed worktrees for removal (on origin/<branch>, and on origin/main)" \
  "_board-merged gone-main gone-pushed" "$(marked remove)"
is "tidy alone removes nothing" "${ALL[*]}" "$(there "${ALL[@]}")"
is "a story gone from the board with an unpushed commit is kept, as not on origin" \
  "it has commits not on origin (its HEAD $(git -C "${WTD}/gone-unpushed" rev-parse --short=7 HEAD) is on neither origin/story/gone-unpushed nor origin/main)" \
  "$(why gone-unpushed)"
is "a story still on the board is kept, and says so" "its story is on the board" "$(why onboard)"
is "a worktree with an uncommitted file is kept, as having uncommitted work" "it has uncommitted work" "$(why gone-dirty)"
is "a _board- worktree whose board PR is open is kept" "its branch board/open has an open PR" "$(why _board-open)"
is "a fresh _board- worktree whose branch origin has no ref for is kept" "its board PR is not opened yet" "$(why _board-new)"
is "a worktree a herdr pane is in (in a folder under it) is kept" "pane w:7 is open in it" "$(why gone-pane)"
is "a locked worktree is kept" "it is locked (git worktree unlock it first)" "$(why gone-locked)"
is "the main checkout is never listed, to remove or to keep" "" \
  "$(awk '($1 == "remove" || $1 == "keep") && $2 == "proj"' "${ROOT}/out")"

tidy --yes
is "tidy --yes removes only the three it listed" "_board-new _board-open gone-dirty gone-locked gone-pane gone-unpushed onboard" "$(there "${ALL[@]}")"
is "tidy --yes says how many it removed and the space it freed" yes \
  "$(grep -qE '^removed 3 of 3 worktrees, freed [0-9]+ (KB|MB|GB)$' "${ROOT}/out" && echo yes || echo no)"
is "tidy --yes leaves the removed worktrees' local branches" "yes yes" \
  "$(for b in gone-pushed gone-main; do git -C "${P}" show-ref -q --verify "refs/heads/story/${b}" && echo yes || echo no; done | paste -sd' ' -)"
is "tidy --yes leaves git no record of the removed ones" "" \
  "$(git -C "${P}" worktree list --porcelain | grep -E "^worktree ${WTD}/gone-(pushed|main)$" || true)"
is "the main checkout is still there after tidy --yes" yes "$([[ -d "${P}/.git" ]] && echo yes || echo no)"

# gh fails: whether a branch has an open PR is unknown, so a worktree that got that far is kept.
touch "${ROOT}/gh.fail"
git -C "${P}" worktree unlock "${WTD}/gone-locked"
tidy
is "with gh failing, a worktree that reaches the open-PR check is kept, naming gh" \
  "gh could not list the open PRs, so whether story/gone-locked has one is unknown" "$(why gone-locked)"
is "with gh failing, nothing is listed for removal" "" "$(marked remove)"

[[ ${fails} -eq 0 ]] || { echo "${fails} failed"; exit 1; }
echo "all passed"
