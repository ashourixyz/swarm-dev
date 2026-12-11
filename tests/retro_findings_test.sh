#!/usr/bin/env bash
# retro_findings_test.sh — retro's findings section over a fixture findings.tsv in a project tagged
# v0.2.0 ten days ago, with six declines: an out-of-scope one and a deferred one since the tag, one from
# before the tag's day, one later logged --filed, one later fixed, and one a board story carries.
# `swarm.sh retro --since v0.2.0` lists exactly the first two, newest first, each with its reason; a tag
# made today lists none and says so. `swarm.sh next`'s idle block keeps its 30-day window: with no story
# to build, it lists the one from before the tag's day too, but not one from 40 days ago. retro leaves
# its TMPDIR, an empty folder, empty, after a clean run and after one that exits 1. With a binary whose
# out-of-scope read fails, next warns and offers none.
# The window starts on the tag commit's local day: a tag committed at 2026-11-18T01:00:00+13:00, read
# with TZ=UTC, starts it on 2026-11-17, so an out-of-scope decline logged that day is listed.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

REPO="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${tmp}" ] || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
trap 'rm -rf "${ROOT}"' EXIT
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config"   # under its own root, so parallel runs share no ~/.claude
fails=0
check() { # <name> <got> <want>
  if [[ "$2" == "$3" ]]; then echo "ok   $1"; else echo "FAIL $1"; diff <(echo "$3") <(echo "$2") || true; fails=$((fails + 1)); fi
}

# gh and herdr fail. git reads no user config, so no signer is asked.
STUB_BIN="${ROOT}/bin"; mkdir -p "${STUB_BIN}" "${ROOT}/tmp" "${ROOT}/memory"
printf '#!/bin/sh\nexit 1\n' > "${STUB_BIN}/gh"
printf '#!/bin/sh\nexit 1\n' > "${STUB_BIN}/herdr"
chmod +x "${STUB_BIN}/gh" "${STUB_BIN}/herdr"
: > "${ROOT}/gitconfig"
export PATH="${STUB_BIN}:${PATH}" CLAUDE_PROJECTS_DIR="${ROOT}/projects" TMPDIR="${ROOT}/tmp" TZ=UTC \
  GIT_CONFIG_GLOBAL="${ROOT}/gitconfig" GIT_CONFIG_NOSYSTEM=1 GIT_AUTHOR_NAME=t GIT_AUTHOR_EMAIL=t@example.com \
  GIT_COMMITTER_NAME=t GIT_COMMITTER_EMAIL=t@example.com
unset GIT_CONFIG_COUNT GIT_CONFIG_PARAMETERS

# ago <n> — the day n days before today, YYYY-MM-DD (UTC, as TZ is). The real date: bash's idle window
# reads the real clock, and SWARM_DASH_NOW does not move it.
ago() { date -v-"$1"d +%F 2>/dev/null || date -d "$1 days ago" +%F; }
OLD="$(ago 40)"; BEFORE="$(ago 12)"; TAGDAY="$(ago 10)"; D1="$(ago 8)"; D2="$(ago 6)"; TODAY="$(ago 0)"

# The project: v0.2.0 committed on TAGDAY, v0.3.0 today; a board story that carries one finding's text.
# The story is later, so next has none to build and prints its idle block.
P="${ROOT}/p"
git init -q -b main "${P}"
mkdir -p "${P}/.swarm" "${P}/docs/stories"; touch "${P}/docs/stories/README.md"
git -C "${P}" add -A
GIT_COMMITTER_DATE="${TAGDAY}T10:00:00Z" git -C "${P}" commit -q -m one
git -C "${P}" tag v0.2.0
GIT_COMMITTER_DATE="${TODAY}T00:00:00Z" git -C "${P}" commit -q --allow-empty -m two
git -C "${P}" tag v0.3.0
printf -- '---\nkind: code\nstatus: later\n---\n\n# Carry it\n\nFix it: a story carries this text.\n' > "${P}/docs/stories/carry-it.md"

row() { # <day> <kind> <pr> <text> <reason>
  printf '%s\t%s\t%s\t%s\tdeclined\tcodex\t%s\n' "$1" "$2" "$3" "$4" "$5"
}
{
  row "${OLD}" docs o/r#7 "older than the idle window" out-of-scope
  row "${BEFORE}" docs o/r#3 "declined before the tag's day" out-of-scope
  row "${D1}" docs o/r#1 "the README names a gone flag" out-of-scope
  row "${D1}" docs o/r#4 "later filed as a story" out-of-scope
  row "${D1}" test-gap o/r#5 "later fixed on its PR" deferred
  row "${D1}" docs o/r#6 "a story carries this text" out-of-scope
  row "${D2}" test-gap o/r#2 "no case for an empty file" deferred
} > "${P}/.swarm/findings.tsv"
sw() { (cd "${P}" && env -u HERDR_ENV -u SWARM_PROJECT bash "${REPO}/bin/swarm.sh" "$@"); }
sw log-finding --filed --reviewer lead docs o/r#4 "later filed as a story" >/dev/null
sw log-finding --reviewer codex test-gap o/r#5 "later fixed on its PR" >/dev/null

# section <out> — the findings section's lines, its heading first, up to the blank line after it.
section() { sed -n '/^## findings$/,/^$/p' <<< "$1" | sed '/^$/d'; }

rc=0; out="$(sw retro --since v0.2.0 --memory "${ROOT}/memory")" || rc=$?
check "retro --since v0.2.0 exits 0" "${rc}" 0
check "it lists exactly the open out-of-scope and deferred findings since the tag, newest first, with their reasons" \
  "$(section "${out}")" "## findings"$'\n'"deferred ${D2} test-gap o/r#2: no case for an empty file"$'\n'"out-of-scope ${D1} docs o/r#1: the README names a gone flag"

check "a tag made today lists none and says so" "$(section "$(sw retro --since v0.3.0 --memory "${ROOT}/memory")")" \
  "## findings"$'\n'"no out-of-scope or deferred findings open since v0.3.0"

# next's idle block reads the last 30 days: the decline from before the tag's day too, not the 40-day-old
# one. Its finding lines, each "  <reason> finding: <line>", newest first.
findings() { grep '^  [a-z-]* finding: ' <<< "$1" || true; }
rc=0; out="$(sw next)" || rc=$?
check "next exits 0" "${rc}" 0
check "next's idle block keeps its 30-day window" "$(findings "${out}")" \
  "  deferred finding: ${D2} test-gap o/r#2: no case for an empty file"$'\n'"  out-of-scope finding: ${D1} docs o/r#1: the README names a gone flag"$'\n'"  out-of-scope finding: ${BEFORE} docs o/r#3: declined before the tag's day"

# A binary that starts and then fails on the out-of-scope findings is a read that failed: next says so
# on stderr and offers none, never as if there were none to offer. The stand-in hands every other entry
# to make test's binary.
FAILING_BIN="${ROOT}/failing-oosf"
# shellcheck disable=SC2016 # the stand-in script's own $1 and $@
printf '#!/bin/sh\n[ "$1" = _out-of-scope-findings ] && { echo "oosf broke" >&2; exit 3; }\nexec "%s" "$@"\n' "${SWARMDEV_BIN}" > "${FAILING_BIN}"
chmod +x "${FAILING_BIN}"
rc=0; out="$(SWARMDEV_BIN="${FAILING_BIN}" sw next 2> "${ROOT}/next.err")" || rc=$?
err="$(cat "${ROOT}/next.err")"
check "next with a binary whose out-of-scope read fails exits 0, warns with the binary's line, and offers no finding" \
  "${rc}|$(grep -c '^oosf broke$' <<< "${err}")|$(grep -c '^warning: the out-of-scope findings could not be read (exit 3), so no idle finding is offered$' <<< "${err}")|$(findings "${out}")" "0|1|1|"

# retro's temp file (the open findings it hands its sections) is gone after the run, clean or not. The
# failing run's events.tsv is a folder, which the incidents section cannot read, so it exits 1.
EMPTY="${ROOT}/empty-tmp"; mkdir -p "${EMPTY}"
left() { find "${EMPTY}" -mindepth 1 | wc -l | tr -d ' '; }
rc=0; TMPDIR="${EMPTY}" sw retro --since v0.2.0 --memory "${ROOT}/memory" > /dev/null 2>&1 || rc=$?
check "a clean retro exits 0 and leaves its TMPDIR empty" "${rc} $(left)" "0 0"
mv "${P}/.swarm/events.tsv" "${ROOT}/events.tsv.aside"; mkdir "${P}/.swarm/events.tsv"
rc=0; out="$(TMPDIR="${EMPTY}" sw retro --since v0.2.0 --memory "${ROOT}/memory" 2> /dev/null)" || rc=$?
rmdir "${P}/.swarm/events.tsv"; mv "${ROOT}/events.tsv.aside" "${P}/.swarm/events.tsv"
check "a retro whose incidents section fails exits 1 and leaves its TMPDIR empty" \
  "${rc} $(grep -c '^error: incidents' <<< "${out}") $(left)" "1 1 0"

# The local day: the tag's commit is 2026-11-18 in its committer's +13:00 and 2026-11-17 in UTC, the zone
# log-finding dated the decline in. The window starts on the UTC day, so the decline is in it.
L="${ROOT}/local-day"
git init -q -b main "${L}"
mkdir -p "${L}/.swarm" "${L}/docs/stories"; touch "${L}/docs/stories/README.md"
git -C "${L}" add -A
GIT_COMMITTER_DATE="2026-11-18T01:00:00+13:00" git -C "${L}" commit -q -m one
git -C "${L}" tag v0.4.0
row 2026-11-17 docs o/r#8 "logged on the tag's local day" out-of-scope > "${L}/.swarm/findings.tsv"
rc=0; out="$(cd "${L}" && env -u HERDR_ENV -u SWARM_PROJECT bash "${REPO}/bin/swarm.sh" retro --since v0.4.0 --memory "${ROOT}/memory")" || rc=$?
check "the window starts on the tag commit's local day, and lists a decline logged on it" \
  "${rc} $(head -1 <<< "${out}")"$'\n'"$(section "${out}")" \
  "0 retro since v0.4.0: from 2026-11-17, the day of its commit"$'\n'"## findings"$'\n'"out-of-scope 2026-11-17 docs o/r#8: logged on the tag's local day"

[[ ${fails} -eq 0 ]] || { echo "${fails} failed"; exit 1; }
echo "all passed"
