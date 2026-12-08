#!/usr/bin/env bash
# reconcile_combined_test.sh — reconcile reads who closed a closed-unmerged PR and its comments
# (the binary's _combined-into) before it reopens the story. A story whose PR its closer marked
# `combined into #<n>` stays in review, its prs: names #<n> and `reconcile <slug> ok (combined into #<n>)`
# is logged; once #<n> reads merged, the next reconcile retires it. One with no marker is reopened as
# before. One whose comment read fails keeps its status and prs:, logs
# `reconcile <slug> skipped (combined read failed)`, is readied by nothing and holds the pull, as an
# unread PR does; once the read works, the next reconcile acts on it and pulls.
# gh is a stub on PATH; the project is a clone of a local bare repo, outside herdr.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

SWARM="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)/bin/swarm.sh"
tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${tmp}" ] || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
trap 'rm -rf "${ROOT}"' EXIT
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config"
GIT=(git -c user.name=t -c user.email=t@t -c init.defaultBranch=main)
U="https://github.com/o/r/pull"
fails=0

check() { # <name> <want> <got>
  if [[ "$3" == "$2" ]]; then echo "ok   $1"; else echo "FAIL $1: want '$2', got '$3'"; fails=$((fails + 1)); fi
}
has() { if grep -qF -- "$1" <<< "$2"; then echo yes; else echo "no, got: $2"; fi; }

# gh answers pr view with the state ROOT/prs gives the URL (lines of "<url> <state>"). api
# repos/o/r/issues/<n> answers with closed_by ROOT/closer (null when it is empty), and its
# comments read with ROOT/comments.<n>, as two pages, or no page when that file is not there. While
# ROOT/comments.<n>.fail is there, that comments read fails. graphql fails, so reconcile reads each PR with
# pr view. An api read not pinned to github.com (--hostname), and anything else, fails. Each api
# call's path goes to ROOT/gh.log.
mkdir -p "${ROOT}/bin"
printf '#!/bin/sh\nH="%s"\n' "${ROOT}" > "${ROOT}/bin/gh"
cat >> "${ROOT}/bin/gh" <<'EOF'
case "$1 $2" in
  "pr view") st=$(awk -v u="$3" '$1 == u { print $2 }' "$H/prs"); [ -n "$st" ] || exit 1; echo "{\"state\":\"$st\"}" ;;
  "api graphql") exit 1 ;;
  "api repos/o/r/issues/"*)
    [ "$3 $4" = "--hostname github.com" ] || exit 1
    echo "$2" >> "$H/gh.log"
    login=$(cat "$H/closer"); if [ -n "$login" ]; then echo "{\"number\":1,\"closed_by\":{\"login\":\"$login\"}}"; else echo '{"closed_by":null}'; fi ;;
  "api --paginate")
    [ "$4 $5" = "--hostname github.com" ] || exit 1
    echo "$3" >> "$H/gh.log"
    n=${3#repos/o/r/issues/}; n=${n%%/*}
    [ ! -e "$H/comments.$n.fail" ] || exit 1
    [ ! -e "$H/comments.$n" ] || cat "$H/comments.$n" ;;
  *) echo "stub gh: unexpected $*" >&2; exit 1 ;;
esac
EOF
chmod +x "${ROOT}/bin/gh"
echo lead > "${ROOT}/closer"
# PR 1 was combined into PR 2 by its closer, after another login's comment naming #9 and before a
# later one of the closer's naming #8: the first of the closer's counts. PR 3's comment is another
# login's, so it has no marker. PR 4's comments read fails.
cat > "${ROOT}/comments.1" <<'EOF'
[{"user":{"login":"someone"},"body":"combined into #9"},{"user":{"login":"lead"},"body":"Closing: combined into #2, which carries both."}]
[{"user":{"login":"lead"},"body":"combined into #8"}]
EOF
echo '[{"user":{"login":"someone"},"body":"combined into #2"}]' > "${ROOT}/comments.3"
echo '[{"user":{"login":"lead"},"body":"combined into #2"}]' > "${ROOT}/comments.4"
printf '%s\n' "${U}/1 CLOSED" "${U}/2 OPEN" "${U}/3 CLOSED" > "${ROOT}/prs"

p="${ROOT}/p"; b="${p}/docs"
mkdir -p "${p}/.claude/swarm" "${b}/stories" "${b}/epics"
: > "${p}/.claude/swarm/config"
echo ".swarm/" > "${p}/.gitignore"
story() { # <slug> <front-matter line>...
  local slug="$1"; shift
  { echo ---; printf '%s\n' "$@"; echo ---; echo; echo "# ${slug}"; } > "${b}/stories/${slug}.md"
}
story c "status: review" "kind: code" "prs: ${U}/1"
story n "status: review" "kind: code" "prs: ${U}/3"
"${GIT[@]}" init -q --bare "${ROOT}/origin.git"
"${GIT[@]}" init -q "${p}"
"${GIT[@]}" -C "${p}" add .gitignore docs .claude
"${GIT[@]}" -C "${p}" commit -q -m board
"${GIT[@]}" -C "${p}" remote add origin "${ROOT}/origin.git"
"${GIT[@]}" -C "${p}" push -q -u origin main

run() { (cd "${p}" || exit 1 && env -u HERDR_ENV -u SWARM_PROJECT PATH="${ROOT}/bin:${PATH}" bash "${SWARM}" "$@" 2>&1); }
# val <slug> <key> — <key> of a story as swarm.sh reads it: board.sh's own get_fm.
# shellcheck source=/dev/null
val() { (export BOARD="${b}" PROJECT_DIR="${p}"; . "${SWARM%/*}/lib/board.sh"; get_fm "${b}/stories/$1.md" "$2"); }
# last <slug> — the outcome of the slug's last reconcile line in events.tsv.
last() { awk -F'\t' -v s="$1" '$2 == "reconcile" && $3 == s { o = $5 } END { sub(/ ~~ .*/, "", o); print o }' "${p}/.swarm/events.tsv"; }

out="$(run reconcile)" || true
check "a story whose PR its closer marked combined stays in review" review "$(val c status)"
check "its prs: names the PR it was combined into" "${U}/2" "$(val c prs)"
check "the combine is logged" "ok (combined into #2)" "$(last c)"
check "reconcile says so" yes "$(has "combined: c's PR ${U}/1 closed, combined into #2" "${out}")"
check "a story whose PR has no marker of its closer's is reopened as before" ready "$(val n status)"
check "its reopen is logged as before" "ok (reopened)" "$(last n)"
check "each closed PR's closer and comments were read" yes "$(has "repos/o/r/issues/3/comments?per_page=100" "$(cat "${ROOT}/gh.log")")"

# The combined PR merges, while PR 4's comments read fails: the story stays as it was, fails closed,
# is readied by nothing, and holds the pull, so c waits for the pull to be finished.
# Story m's first closed PR fails its read and its second has no marker: the failed read wins.
printf '%s\n' "${U}/1 CLOSED" "${U}/2 MERGED" "${U}/3 CLOSED" "${U}/4 CLOSED" "${U}/5 CLOSED" "${U}/6 CLOSED" > "${ROOT}/prs"
story u "status: review" "kind: code" "prs: ${U}/4"
story m "status: review" "kind: code" "prs: ${U}/5 ${U}/6"
touch "${ROOT}/comments.4.fail" "${ROOT}/comments.5.fail"
out="$(run reconcile)" || true
check "a failed comments read leaves the story's status" review "$(val u status)"
check "a failed comments read leaves its prs:" "${U}/4" "$(val u prs)"
check "a failed comments read logs the skipped line" "skipped (combined read failed)" "$(last u)"
check "reconcile says the read failed" yes "$(has "cannot read whether ${U}/4 was combined into another PR; u stays in review" "${out}")"
check "a failed comments read readies nothing" "" "$(awk -F'\t' '$2 == "reconcile" && $3 == "u" && $5 ~ /^ok/' "${p}/.swarm/events.tsv")"
check "a failed comments read holds the pull" yes "$(has "reconcile: not pulling ${p}: gh cannot read " "${out}")"
check "the held pull names the story whose read failed" yes "$(has "whether ${U}/4 was combined (u)" "${out}")"
check "so the merged story waits for the pull" review "$(val c status)"
check "a failed read on one closed PR outweighs no marker on another" "review skipped (combined read failed)" "$(val m status) $(last m)"

# The read works again: the next reconcile reads it again and acts on it.
rm -f "${ROOT}/comments.4.fail" "${ROOT}/comments.5.fail"
out="$(run reconcile)" || true
check "the next reconcile reads again and acts" "ok (combined into #2)" "$(last u)"
check "once both its reads work, a story with no marker on either closed PR is reopened" "ready ok (reopened)" "$(val m status) $(last m)"
check "and pulls" "" "$(grep -F "not pulling" <<< "${out}" || true)"
check "once the combined PR merged and the pull ran, reconcile retires the story" "done" "$(val c status)"
check "its finish is logged" "ok (finished)" "$(last c)"

[[ ${fails} -eq 0 ]] || { echo "${fails} failed"; exit 1; }
echo "all passed"
