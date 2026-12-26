#!/usr/bin/env bash
# tidy_worktrees_test.sh — swarm.sh tidy lists, and tidy --yes removes, only the worktrees under
# <repo>-wt/ that hold nothing to lose: a story gone from the board, clean, with its HEAD on origin
# (origin/<its branch>, or origin/main). It keeps, saying why, a worktree with an unpushed commit, one
# whose story is on the board, one with an uncommitted file, a board-pr worktree whose PR is open, a
# fresh board-pr worktree never pushed (its PR not opened yet), one a herdr pane is in and a locked one, and never lists the main checkout.
# In a second project, swarm.sh reconcile writes .swarm/pr-ends.tsv from gh's answers, and tidy then
# removes the board/* and release/v* worktrees whose PR ended at their HEAD, with their local branches, and
# keeps each other one, saying why. origin is a local bare repo;
# herdr and gh are stubs on PATH: herdr answers from ${ROOT}/panes.json, and gh's `pr list` prints the
# open PRs' heads in ${ROOT}/open-heads, or fails while ${ROOT}/gh.fail exists. gh's graphql answers for
# each branch asked with the state, URL and head in ${ROOT}/prs/<branch>. Each gh call is a line of ${ROOT}/gh.log.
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
mkdir -p "${P}/.claude/swarm" "${P}/board/stories" "${P}/.swarm" "${ROOT}/bin" "${ROOT}/prs"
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
printf '%s' "$*" | tr '\n' ' ' >> "$R/gh.log"; echo >> "$R/gh.log"
case "$1 $2" in
  "pr list") [ ! -e "$R/gh.fail" ] || exit 1; cat "$R/open-heads" ;;
  "repo view") echo o/r ;;
  "api graphql")
    sep=""; printf '{"data":{"repository":{'
    for ask in $(printf '%s' "$*" | grep -oE 'e[0-9]+: pullRequests\(headRefName: "[^"]+"' | tr -d ' "' | sed 's/:pullRequests(headRefName:/=/'); do
      read -r state url head < "$R/prs/${ask#*=}" || exit 1
      printf '%s"%s":{"nodes":[{"url":"%s","state":"%s","headRefOid":"%s"}]}' "$sep" "${ask%%=*}" "$url" "$state" "$head"; sep=,
    done
    echo '}}}' ;;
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

# --- The ended PRs of board and release branches: reconcile records them, and tidy goes by its record.
rm "${ROOT}/gh.fail"
P="${ROOT}/ended"; WTD="${ROOT}/ended-wt"
git clone -q "${ROOT}/origin.git" "${P}"
printf -- '---\nstatus: later\n---\n' > "${P}/board/stories/release-x.md"
git -C "${P}" add -A
git -C "${P}" commit -qm "release-x on the board"
git -C "${P}" push -q origin main
# pr <branch> <state> — gh's answer for the branch's newest PR: that state, and the branch's commit as its head.
pr() { mkdir -p "$(dirname "${ROOT}/prs/$1")"; echo "$2 $(url "$1") $(git -C "${P}" rev-parse "$1")" > "${ROOT}/prs/$1"; }
url() { echo "https://github.com/o/r/pull/$(cksum <<< "$1" | cut -d' ' -f1)"; }
short() { git -C "${P}" rev-parse --short=7 "$1"; }
wt _board-x board/x; pr board/x MERGED
wt release-v9.9.9 release/v9.9.9; pr release/v9.9.9 CLOSED
wt _board-dirty board/dirty; pr board/dirty MERGED; echo scratch > "${WTD}/_board-dirty/scratch.txt"
wt _board-past board/past; pr board/past MERGED; PAST="$(short board/past)"
git -C "${WTD}/_board-past" commit -q --allow-empty -m "past the PR's head"
wt _board-isopen board/isopen push; pr board/isopen OPEN
wt _board-pane board/pane; pr board/pane MERGED
wt _board-reopened board/reopened; pr board/reopened CLOSED
wt _board-scope-e board/scope-e; pr board/scope-e CLOSED
wt _board-twice board/twice; pr board/twice MERGED
git -C "${P}" worktree add -q -f "${ROOT}/elsewhere" board/twice
wt release-x story/release-x
printf '%s\n' board/isopen board/reopened > "${ROOT}/open-heads"
printf '{"result":{"panes":[{"pane_id":"w:0","cwd":"%s"},{"pane_id":"w:9","cwd":"%s/_board-pane"}]}}\n' "${P}" "${WTD}" > "${ROOT}/panes.json"
ENDED=(_board-dirty _board-isopen _board-pane _board-past _board-reopened _board-scope-e _board-twice _board-x release-v9.9.9 release-x)
# branches — the local board/*, release/* and story/* branches, sorted, space-separated.
branches() { git -C "${P}" for-each-ref --format='%(refname:short)' refs/heads/board refs/heads/release refs/heads/story | LC_ALL=C sort | paste -sd' ' -; }
KEPT="board/dirty board/isopen board/pane board/past board/reopened board/scope-e board/twice"
XLINE="  remove  _board-x  (board/x: nothing uncommitted, its PR $(url board/x) MERGED at HEAD $(short board/x))"
RLINE="  remove  release-v9.9.9  (release/v9.9.9: nothing uncommitted, its PR $(url release/v9.9.9) CLOSED at HEAD $(short release/v9.9.9))"

(cd "${P}" && env -u HERDR_ENV -u SWARM_PROJECT PATH="${ROOT}/bin:${PATH}" bash "${SWARM}" reconcile > "${ROOT}/out" 2>&1) \
  || { echo "reconcile exited $?:"; cat "${ROOT}/out"; }
: > "${ROOT}/gh.log"
tidy
is "tidy lists the worktrees whose PR ended at their HEAD, each with its branch, PR and state" "${XLINE}"$'\n'"${RLINE}" "$(grep '^  remove ' "${ROOT}/out")"
is "tidy alone leaves an ended PR's worktree and branch" "${ENDED[*]}|${KEPT} board/x release/v9.9.9 story/release-x" "$(there "${ENDED[@]}")|$(branches)"

tidy --yes
is "tidy --yes removes the worktrees whose PR ended at their HEAD" \
  "_board-dirty _board-isopen _board-pane _board-past _board-reopened _board-scope-e _board-twice release-x" "$(there "${ENDED[@]}")"
is "tidy --yes deletes their local branches, and no other" "${KEPT} story/release-x" "$(branches)"
is "tidy --yes names each worktree, PR and branch it removed" "${XLINE}"$'\n'"${RLINE}"$'\n'"deleted branch board/x"$'\n'"deleted branch release/v9.9.9" \
  "$(grep -E '^(  remove |deleted )' "${ROOT}/out")"
is "an ended PR's worktree with an uncommitted file is kept" "it has uncommitted work" "$(why _board-dirty)"
is "a worktree with a commit past its PR's head is kept, naming both commits" \
  "it has unpushed work (its HEAD $(short board/past) is not ${PAST}, where its PR $(url board/past) MERGED)" "$(why _board-past)"
is "a worktree whose PR is open is kept" "its branch board/isopen has an open PR" "$(why _board-isopen)"
is "an ended PR's worktree a herdr pane is in is kept" "pane w:9 is open in it" "$(why _board-pane)"
is "a worktree whose PR was reopened since reconcile ran is kept" "its branch board/reopened has an open PR" "$(why _board-reopened)"
is "a plan's worktree whose PR closed unmerged is kept, naming what clears it" \
  "its PR $(url board/scope-e) closed unmerged; swarm.sh board-pr done scope-e clears it" "$(why _board-scope-e)"
is "a worktree whose branch is checked out elsewhere too is kept" "its branch board/twice is checked out at ${ROOT}/elsewhere too" "$(why _board-twice)"
is "a release- folder whose story is on the board is kept" "its story is on the board" "$(why release-x)"
is "tidy's only gh call is its list of the open PRs, once a run" \
  "pr list -R ${ROOT}/origin.git --state open --limit 1000 --json headRefName --jq .[].headRefName"$'\n'"pr list -R ${ROOT}/origin.git --state open --limit 1000 --json headRefName --jq .[].headRefName" "$(cat "${ROOT}/gh.log")"

[[ ${fails} -eq 0 ]] || { echo "${fails} failed"; exit 1; }
echo "all passed"
