#!/usr/bin/env bash
# tidy_board_test.sh — swarm.sh tidy --board lists the stories and epics to go through with the user,
# one line each with its reason: a later story whose file no commit changed in 30 days (not one changed
# 5 days ago), a story whose epic is off the board, an active epic whose stories have all left the
# board, and a story whose depends_on names a slug git never had (not one that left the board, nor a
# hand step). It changes no file and makes no gh call: gh is a stub on PATH that logs each call.
# Commit times are set with GIT_COMMITTER_DATE, which is the date git log gives tidy.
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

DAY=86400
NOW="$(date +%s)"
P="${ROOT}/proj"; S="${P}/board/stories"; E="${P}/board/epics"
mkdir -p "${P}/.claude/swarm" "${S}" "${E}" "${ROOT}/bin"
printf 'board_dir = board\n' > "${P}/.claude/swarm/config"
echo .swarm/ > "${P}/.gitignore"
# The board lists no README.md, and one keeps stories/ in git once its last story is deleted.
echo board > "${S}/README.md"
git -C "${P}" init -q -b main

# item <file> <status> [<key: value>...] — a story or epic file with that front matter.
item() {
  local f="$1" st="$2"; shift 2
  { echo ---; echo "status: ${st}"; for kv in "$@"; do echo "${kv}"; done; echo ---; echo; echo "# ${f##*/}"; } > "${f}"
}
# commit <days ago> <message> — commit everything, dated <days ago> days back.
commit() {
  git -C "${P}" add -A
  GIT_COMMITTER_DATE="$((NOW - $1 * DAY)) +0000" GIT_AUTHOR_DATE="$((NOW - $1 * DAY)) +0000" git -C "${P}" commit -qm "$2"
}

# The epic done-epic had one story, done-story, which finished (deleted, status done) 40 days ago.
item "${E}/done-epic.md" active
item "${S}/done-story.md" "done" "epic: done-epic"
item "${E}/live-epic.md" active
commit 60 init
git -C "${P}" rm -q "${S}/done-story.md"
commit 40 "Merge pull request #1 from o/story/done-story"
item "${S}/old-later.md" later
commit 31 "park old-later"
item "${S}/new-later.md" later
commit 5 "park new-later"
item "${S}/orphan.md" ready "epic: gone-epic"
item "${S}/live.md" ready "epic: live-epic"
commit 2 "plan orphan and live"

printf '#!/bin/sh\necho "gh $*" >> "%s/gh-calls"\nexit 1\n' "${ROOT}" > "${ROOT}/bin/gh"
chmod +x "${ROOT}/bin/gh"

fails=0
is() { if [[ "$3" == "$2" ]]; then echo "ok   $1"; else echo "FAIL $1: want '$2', got '$3'"; fails=$((fails + 1)); fi; }
# tidy_board — swarm.sh tidy --board from the project, outside herdr, stdout and stderr in ${ROOT}/out.
tidy_board() {
  (cd "${P}" && env -u SWARM_PROJECT -u HERDR_ENV PATH="${ROOT}/bin:${PATH}" bash "${SWARM}" tidy --board > "${ROOT}/out" 2>&1) \
    || { echo "tidy --board exited $?:"; cat "${ROOT}/out"; }
}
# listed — the "<kind> <slug>" of each line tidy --board's last run listed, space-separated.
listed() { awk '($1 == "story" || $1 == "epic") { print $1 ":" $2 }' "${ROOT}/out" | paste -sd' ' -; }
# why <slug> — the reason and date of <slug>'s line.
why() { awk -v n="$1" '($1 == "story" || $1 == "epic") && $2 == n { sub(/^ *[a-z]+ +[^ ]+  /, ""); print; exit }' "${ROOT}/out"; }
# tree — every file under the project with its checksum, then git's view of the work tree.
tree() { (cd "${P}" && find . -path ./.git -prune -o -type f -print | LC_ALL=C sort | xargs shasum; git status --porcelain --ignored); }
day() { TZ=UTC date -r "$((NOW - $1 * DAY))" +%Y-%m-%d 2>/dev/null || TZ=UTC date -d "@$((NOW - $1 * DAY))" +%Y-%m-%d; }

before="$(tree)"
tidy_board
is "tidy --board lists the later story untouched 31 days, the story whose epic is gone and the finished epic, not the one touched 5 days ago" \
  "story:old-later story:orphan epic:done-epic" "$(listed)"
is "the stale story's line names its status, its age and its last change" \
  "later, and unchanged for 31 days  (last changed $(day 31))" "$(why old-later)"
is "the story whose epic is gone says which epic" \
  "its epic gone-epic is not on the board  (last changed $(day 2))" "$(why orphan)"
is "the finished epic still on the board says to finish it" \
  "every story of it has left the board, but it is still here: finish it with swarm.sh finish done-epic  (last changed $(day 60))" \
  "$(why done-epic)"
is "tidy --board counts what it looked at" "board: 3 of 6 stories and epics to go through with the user:" "$(head -1 "${ROOT}/out")"
is "tidy --board changes no file" "${before}" "$(tree)"
is "tidy --board makes no gh call" "" "$(cat "${ROOT}/gh-calls" 2>/dev/null || true)"

# depends_on: a slug git never had is listed; one that left the board, and a hand step, are not.
item "${S}/dangling.md" blocked "depends_on: [never-was, operator:hand-step]"
item "${S}/dep-gone-ok.md" blocked "depends_on: [done-story, live]"
commit 1 "plan dangling and dep-gone-ok"
tidy_board
is "a story whose depends_on git never had is listed, naming it; a dependency that left the board and a hand step are not" \
  "its depends_on never-was is neither on the board nor in its git history  (last changed $(day 1))" "$(why dangling)"
is "a blocked story recently changed, whose dependencies are in git, is not listed" "" "$(why dep-gone-ok)"

# A slug made again after its old file left the board, not committed yet, is new: not stale.
item "${S}/done-story.md" later
tidy_board
is "an untracked story under a deleted story's slug counts as changed today, so it is not stale" "" "$(why done-story)"

# The retro step in commands/swarm.md (its `retro v<x.y.z>` item, up to the next item) has the lead run it.
REPO="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
is "commands/swarm.md's retro step names swarm.sh tidy --board" yes \
  "$(awk '/^   - `retro v<x\.y\.z>`:/ { r = 1; next } r && /^   - `/ { exit } r && index($0, "`swarm.sh tidy --board`") { print "yes"; exit }' "${REPO}/commands/swarm.md")"

[[ ${fails} -eq 0 ]] || { echo "${fails} failed"; exit 1; }
echo "all passed"
