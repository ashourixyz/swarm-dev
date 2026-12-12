#!/usr/bin/env bash
# non_fix_cache_test.sh — the patch gate's non-fix cache through the binary's _non-fix-cache entry
# (cmd/swarm/non_fix_cache.go), driven from outside: swarm.sh _non-fix-cache and swarm.sh next. The
# heredocs below hold what the inline Python that imported gh_cache.py, in an older tree's bash, wrote
# and printed, so an old session's bash and the binary read each other's entries:
#   rels     for each board rel, as hex: the file its put wrote under the cache, for repo Acme/Gate,
#            rule 2 and the commits FROM and TO. Every byte but NUL is in one of the bytes-* rels.
#   answers  for each answer: get's stdout, as hex (- for none), and the JSON file put wrote from that
#            answer and the newline <<< adds, which get then read back.
#   misses   records get printed nothing for and exited 1 on.
# The base ran under LC_ALL=C, whose Python streams use surrogateescape: a byte that is not UTF-8 is
# written as U+DC00 plus the byte, and read back as the byte (the not-utf-8 answer). Under a UTF-8
# locale every other row is the same, and for the not-utf-8 answer the base wrote nothing and missed.
# Each is a function's heredoc, not a $(cat <<...) one: bash 3.2 reads a quote inside a heredoc in
# $(...) as code, and the misses' "abc then fails the whole file's parse.
# The binary's put of the same stdin writes the same bytes at the same path, and its get of the same
# file prints the same bytes. It also misses with no file, under SWARM_GH_FRESH and with no cache,
# and dies on the wrong arguments. Then swarm.sh next, on a gate project whose one change since its
# tag is no fix: with the binary it writes the one file; with SWARMDEV_BIN naming a file gone after
# load_settings it exits 0, offers no patch and writes no cache file, since no bash copy of the gate is
# left to work the answer out; with a binary whose release-fixes form fails (the binary still answers
# next's other release forms) it exits 0, offers no patch, names the binary's exit as the reason and
# writes no cache file; and on a cache seeded with an answer it could not work out, it prints that
# answer.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

REPO="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
SWARM="${REPO}/bin/swarm.sh"
if [[ -z "${SWARMDEV_BIN:-}" || ! -x "${SWARMDEV_BIN}" ]]; then
  echo "FAIL SWARMDEV_BIN names no executable binary ('${SWARMDEV_BIN:-}'): run this test through make test, which builds it"
  exit 1
fi
ROOT="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
trap 'rm -rf "${ROOT}"' EXIT
ROOT="$(cd "${ROOT}" && pwd -P)"
# Under its own root, so parallel runs share no ~ and no ~/.claude.
export HOME="${ROOT}/home" CLAUDE_CONFIG_DIR="${ROOT}/claude-config"
mkdir -p "${HOME}"
# git reads no config but the test's own: no signing, no hooks, a fixed name.
printf '[user]\n\tname = t\n\temail = t@t\n[commit]\n\tgpgsign = false\n[tag]\n\tgpgsign = false\n[init]\n\tdefaultBranch = main\n' > "${ROOT}/gitconfig"
export GIT_CONFIG_GLOBAL="${ROOT}/gitconfig" GIT_CONFIG_NOSYSTEM=1
unset GIT_CONFIG_COUNT GIT_CONFIG_PARAMETERS
fails=0
check() { # <name> <want> <got>
  if [[ "$3" == "$2" ]]; then echo "ok   $1"; else printf 'FAIL %s\n  want: %s\n  got:  %s\n' "$1" "$2" "$3"; fails=$((fails + 1)); fi
}
# unhex <hex> — the bytes, - for none.
unhex() { [[ "$1" == - ]] || perl -e 'print pack("H*", $ARGV[0])' "$1"; }
# hexof <file> — the file's bytes as hex.
hexof() { perl -0777 -ne 'print unpack("H*", $_)' "$1" 2>&1; }
# same <name> <file a> <file b> — the two files hold the same bytes; a failure shows both as hex.
same() {
  if cmp -s "$2" "$3"; then echo "ok   $1"
  else printf 'FAIL %s\n  want: %s\n  got:  %s\n' "$1" "$(hexof "$2")" "$(hexof "$3")"; fails=$((fails + 1)); fi
}

# A swarm project for _non-fix-cache to run in, and the cache it reads and writes.
P="${ROOT}/proj"; CACHE="${ROOT}/cache"
mkdir -p "${P}/.claude/swarm" "${P}/docs/stories"
git -C "${P}" init -q; : > "${P}/.claude/swarm/config"; echo "# Stories" > "${P}/docs/stories/README.md"
FROM=1111111111111111111111111111111111111111 TO=2222222222222222222222222222222222222222
# nfc <op> <rel> [VAR=value...] — swarm.sh _non-fix-cache <op> 2 Acme/Gate <rel> FROM TO in the
# project, the cache in CACHE, stdin the caller's: its stdout in ${ROOT}/out, stderr in ${ROOT}/err,
# exit code in CODE.
nfc() {
  local op="$1" rel="$2"; shift 2; CODE=0
  (cd "${P}" && env -u SWARM_PROJECT -u HERDR_ENV -u SWARM_GH_FRESH SWARM_GH_CACHE="${CACHE}" "$@" \
    bash "${SWARM}" _non-fix-cache "${op}" 2 Acme/Gate "${rel}" "${FROM}" "${TO}") > "${ROOT}/out" 2> "${ROOT}/err" || CODE=$?
}
# files — each file under CACHE, its path from there, one a line.
files() { [[ ! -d "${CACHE}" ]] || (cd "${CACHE}" && find . -type f | sed 's|^\./||' | LC_ALL=C sort); }
# seed <file> <bytes> — the cache holds only <file>, with those bytes.
seed() { rm -rf "${CACHE}"; mkdir -p "$(dirname "${CACHE}/$1")"; printf '%s' "$2" > "${CACHE}/$1"; }

# rels: <label> TAB <rel as hex, - for empty> TAB <the file the base's put wrote, under the cache>.
rels() {
  cat <<'EOF'
docs	646f63732f	acme--gate/non-fix/rule2-docs%2F-1111111111111111111111111111111111111111-2222222222222222222222222222222222222222.json
root	-	acme--gate/non-fix/rule2--1111111111111111111111111111111111111111-2222222222222222222222222222222222222222.json
space	6d7920626f6172642f	acme--gate/non-fix/rule2-my%20board%2F-1111111111111111111111111111111111111111-2222222222222222222222222222222222222222.json
upper	446f63732f	acme--gate/non-fix/rule2-%44ocs%2F-1111111111111111111111111111111111111111-2222222222222222222222222222222222222222.json
non-ascii-rel	74c3a2636865732f	acme--gate/non-fix/rule2-t%C3%A2ches%2F-1111111111111111111111111111111111111111-2222222222222222222222222222222222222222.json
percent	3530252f	acme--gate/non-fix/rule2-50%25%2F-1111111111111111111111111111111111111111-2222222222222222222222222222222222222222.json
bytes-1-32	0102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f20	acme--gate/non-fix/rule2-%01%02%03%04%05%06%07%08%09%0A%0B%0C%0D%0E%0F%10%11%12%13%14%15%16%17%18%19%1A%1B%1C%1D%1E%1F%20-1111111111111111111111111111111111111111-2222222222222222222222222222222222222222.json
bytes-33-64	2122232425262728292a2b2c2d2e2f303132333435363738393a3b3c3d3e3f40	acme--gate/non-fix/rule2-%21%22%23%24%25%26%27%28%29%2A%2B%2C-.%2F0123456789%3A%3B%3C%3D%3E%3F%40-1111111111111111111111111111111111111111-2222222222222222222222222222222222222222.json
bytes-65-96	4142434445464748494a4b4c4d4e4f505152535455565758595a5b5c5d5e5f60	acme--gate/non-fix/rule2-%41%42%43%44%45%46%47%48%49%4A%4B%4C%4D%4E%4F%50%51%52%53%54%55%56%57%58%59%5A%5B%5C%5D%5E_%60-1111111111111111111111111111111111111111-2222222222222222222222222222222222222222.json
bytes-97-128	6162636465666768696a6b6c6d6e6f707172737475767778797a7b7c7d7e7f80	acme--gate/non-fix/rule2-abcdefghijklmnopqrstuvwxyz%7B%7C%7D%7E%7F%80-1111111111111111111111111111111111111111-2222222222222222222222222222222222222222.json
bytes-129-160	8182838485868788898a8b8c8d8e8f909192939495969798999a9b9c9d9e9fa0	acme--gate/non-fix/rule2-%81%82%83%84%85%86%87%88%89%8A%8B%8C%8D%8E%8F%90%91%92%93%94%95%96%97%98%99%9A%9B%9C%9D%9E%9F%A0-1111111111111111111111111111111111111111-2222222222222222222222222222222222222222.json
bytes-161-192	a1a2a3a4a5a6a7a8a9aaabacadaeafb0b1b2b3b4b5b6b7b8b9babbbcbdbebfc0	acme--gate/non-fix/rule2-%A1%A2%A3%A4%A5%A6%A7%A8%A9%AA%AB%AC%AD%AE%AF%B0%B1%B2%B3%B4%B5%B6%B7%B8%B9%BA%BB%BC%BD%BE%BF%C0-1111111111111111111111111111111111111111-2222222222222222222222222222222222222222.json
bytes-193-224	c1c2c3c4c5c6c7c8c9cacbcccdcecfd0d1d2d3d4d5d6d7d8d9dadbdcdddedfe0	acme--gate/non-fix/rule2-%C1%C2%C3%C4%C5%C6%C7%C8%C9%CA%CB%CC%CD%CE%CF%D0%D1%D2%D3%D4%D5%D6%D7%D8%D9%DA%DB%DC%DD%DE%DF%E0-1111111111111111111111111111111111111111-2222222222222222222222222222222222222222.json
bytes-225-255	e1e2e3e4e5e6e7e8e9eaebecedeeeff0f1f2f3f4f5f6f7f8f9fafbfcfdfeff	acme--gate/non-fix/rule2-%E1%E2%E3%E4%E5%E6%E7%E8%E9%EA%EB%EC%ED%EE%EF%F0%F1%F2%F3%F4%F5%F6%F7%F8%F9%FA%FB%FC%FD%FE%FF-1111111111111111111111111111111111111111-2222222222222222222222222222222222222222.json
EOF
}
# answers: <label> TAB <get's stdout as hex, - for none> TAB <the JSON file's bytes>.
answers() {
  cat <<'EOF'
empty	-	""
one-line	61626331323334202331322073746f72792f783a20646f63732f73746f726965732f782e6d6420686164206e6f206669783a2074727565206265666f726520746865206d65726765	"abc1234 #12 story/x: docs/stories/x.md had no fix: true before the merge"
escapes	61202271756f74656422205c206261636b5c736c61736809746162202f736c617368	"a \"quoted\" \\ back\\slash\ttab /slash"
multi-line	61626331323334202331322073746f72792f783a20646f63732f73746f726965732f782e6d6420686164206e6f206669783a2074727565206265666f726520746865206d657267650a646566353637383a206e6f206d657267656420505220686173207468697320636f6d6d69740a303132336162632023313320686561643a206e6f7420612073746f7279206f72206669782d6d61696e206272616e6368	"abc1234 #12 story/x: docs/stories/x.md had no fix: true before the merge\ndef5678: no merged PR has this commit\n0123abc #13 head: not a story or fix-main branch"
non-ascii	616263313233342023332073746f72792fc3a93a20646f63732f73746f726965732fc3a92e6d6420686164206669783a20c3b120e2809420f09f98802c206e6f742074727565	"abc1234 #3 story/\u00e9: docs/stories/\u00e9.md had fix: \u00f1 \u2014 \ud83d\ude00, not true"
not-utf-8	61ff62	"a\udcffb"
EOF
}

# misses: <label> TAB <the record's bytes>.
misses() {
  cat <<'EOF'
a number	12
null	null
a list	["x"]
not JSON	"abc
a lone high surrogate	"a\ud800b"
a lone surrogate below U+DC80	"a\udc7fb"
a lone surrogate past U+DCFF	"a\udd00b"
EOF
}

# The one-line answer, which each rel's put and get carry.
IFS=$'\t' read -r _ LINE_HEX LINE_JSON <<< "$(answers | grep '^one-line	')"
[[ -n "${LINE_JSON}" ]] || { echo "FAIL the answers heredoc has no one-line row"; exit 1; }

# --- Each answer, under the docs/ board: put writes the base's bytes, and get prints what the base's get printed.
while IFS=$'\t' read -r label hex json; do
  rm -rf "${CACHE}"
  { unhex "${hex}"; echo; } > "${ROOT}/in"
  nfc put docs/ < "${ROOT}/in"
  file="$(awk -F'\t' '$1 == "docs" { print $3 }' < <(rels))"
  check "${label}: put exits 0 and writes the one file the base's put wrote" "0|${file}" "${CODE}|$(files)"
  printf '%s' "${json}" > "${ROOT}/want"
  same "${label}: put writes the bytes the base's put wrote" "${ROOT}/want" "${CACHE}/${file}"
  seed "${file}" "${json}"
  nfc get docs/ < /dev/null
  check "${label}: get of the base's file exits 0" 0 "${CODE}"
  unhex "${hex}" > "${ROOT}/want"
  same "${label}: get prints what the base's get printed" "${ROOT}/want" "${ROOT}/out"
done < <(answers)

# --- Each board rel, with the one-line answer: the file is the one the base named.
while IFS=$'\t' read -r label hex file; do
  rel="$(unhex "${hex}"; printf x)"; rel="${rel%x}"
  rm -rf "${CACHE}"
  { unhex "${LINE_HEX}"; echo; } > "${ROOT}/in"
  nfc put "${rel}" < "${ROOT}/in"
  check "rel ${label}: put writes at the path the base's put wrote" "0|${file}" "${CODE}|$(files)"
  seed "${file}" "${LINE_JSON}"
  nfc get "${rel}" < /dev/null
  unhex "${LINE_HEX}" > "${ROOT}/want"
  check "rel ${label}: get of the base's file exits 0" 0 "${CODE}"
  same "rel ${label}: get of the base's file prints its answer" "${ROOT}/want" "${ROOT}/out"
done < <(rels)

# --- The misses: exit 1, nothing printed.
DOCS_FILE="$(awk -F'\t' '$1 == "docs" { print $3 }' < <(rels))"
while IFS=$'\t' read -r label rec; do
  seed "${DOCS_FILE}" "${rec}"
  nfc get docs/ < /dev/null
  check "get of ${label} misses, as the base's get did" "1|" "${CODE}|$(cat "${ROOT}/out")"
done < <(misses)
rm -rf "${CACHE}"; nfc get docs/ < /dev/null
check "get with no file misses" "1|" "${CODE}|$(cat "${ROOT}/out")"
seed "${DOCS_FILE}" "${LINE_JSON}"; nfc get docs/ SWARM_GH_FRESH=1 < /dev/null
check "get under SWARM_GH_FRESH misses, with the answer there" "1|" "${CODE}|$(cat "${ROOT}/out")"
nfc get docs/ SWARM_GH_CACHE= < /dev/null
check "get with no cache misses" "1|" "${CODE}|$(cat "${ROOT}/out")"
printf 'abc\n' > "${ROOT}/in"; nfc put docs/ SWARM_GH_FRESH=1 < "${ROOT}/in"
check "put under SWARM_GH_FRESH still writes" "0|${DOCS_FILE}|\"abc\"" "${CODE}|$(files)|$(cat "${CACHE}/${DOCS_FILE}")"
rm -rf "${CACHE}"; CODE=0
(cd "${P}" && env -u SWARM_PROJECT -u HERDR_ENV SWARM_GH_CACHE="${CACHE}" bash "${SWARM}" _non-fix-cache get 2 Acme/Gate) \
  > "${ROOT}/out" 2> "${ROOT}/err" < /dev/null || CODE=$?
check "the wrong number of arguments: exit 2 and one line" \
  "2|swarm: _non-fix-cache takes get|put <rule> <owner/repo> <board rel> <from> <to>, and was given 3 argument(s)" \
  "${CODE}|$(cat "${ROOT}/err")"

# --- next, on a gate project in G: tagged v1.2.0, then story s9's PR, which changes bin/x and is no fix.
# Its gh stub names repo o/r and lists the merged PRs in ${ROOT}/prs (<commit> <head>, numbered from 1).
G="${ROOT}/gate"
mkdir -p "${G}/docs/stories" "${G}/.claude/swarm" "${G}/.claude-plugin" "${G}/bin" "${ROOT}/bin"
git init -q --bare "${ROOT}/origin.git"
git -C "${G}" init -q; git -C "${G}" remote add origin "${ROOT}/origin.git"
echo "# Stories" > "${G}/docs/stories/README.md"; : > "${G}/.claude/swarm/config"
echo '{"name":"x","version":"1.2.0"}' > "${G}/.claude-plugin/plugin.json"
git -C "${G}" add -A; git -C "${G}" commit -q -m init; git -C "${G}" tag v1.2.0
echo "$(git -C "${G}" rev-parse HEAD) release/v1.2.0" > "${ROOT}/prs"
printf -- '---\nkind: code\n---\n' > "${G}/docs/stories/s9.md"
git -C "${G}" add -A; git -C "${G}" commit -q -m "Plan s9"
echo "$(git -C "${G}" rev-parse HEAD) board/plan-s9" >> "${ROOT}/prs"
echo x > "${G}/bin/x"; git -C "${G}" rm -q docs/stories/s9.md; git -C "${G}" add -A; git -C "${G}" commit -q -m "Merge story/s9"
echo "$(git -C "${G}" rev-parse HEAD) story/s9" >> "${ROOT}/prs"
git -C "${G}" push -q --tags origin HEAD:main; git -C "${G}" fetch -q origin   # next reads the tag from origin
git -C "${G}" symbolic-ref refs/remotes/origin/HEAD refs/remotes/origin/main
{ printf '#!/bin/sh\nPRS=%q\n' "${ROOT}/prs"
  cat <<'GH'
case "$1 $2" in
  "repo view") echo '{"nameWithOwner":"o/r"}'; exit 0 ;;
  "pr list") case "$*" in
    *"--state merged"*)
      exec awk 'BEGIN { printf "[" } { printf "%s{\"number\":%d,\"headRefName\":\"%s\",\"mergeCommit\":{\"oid\":\"%s\"}}", (NR > 1 ? "," : ""), NR, $2, $1 } END { print "]" }' "${PRS}" ;;
    *"--state open"*) echo '[]'; exit 0 ;;
  esac ;;
esac
exit 1
GH
} > "${ROOT}/bin/gh"
chmod +x "${ROOT}/bin/gh"
GATE_FILE="o--r/non-fix/rule3-docs%2F-$(git -C "${G}" rev-parse v1.2.0)-$(git -C "${G}" rev-parse origin/main).json"
S9="$(git -C "${G}" rev-parse --short=7 origin/main) #3 story/s9: docs/stories/s9.md had no fix: true before the merge"
# gate_next <cache> [VAR=value...] — swarm.sh next in G with the cache in <cache>: its output in OUT.
gate_next() {
  local c="$1"; shift
  OUT="$(cd "${G}" && env -u SWARM_PROJECT -u HERDR_ENV -u SWARM_GH_FRESH SWARM_GH_CACHE="${c}" SWARM_REPORT_SECONDS=240 \
    PATH="${ROOT}/bin:${PATH}" "$@" bash "${SWARM}" next 2>&1)" || OUT="exit $?: ${OUT}"
}
# offers_patch <next's output> — yes when next offers a patch: a bare release step, a stage's
# `release v<x.y.z> (patch)`, or a why that ends `, a patch`; else no.
offers_patch() {
  if grep -qE '^release( v[0-9]+\.[0-9]+\.[0-9]+ \(patch\))?$|, a patch$' <<< "$1"; then echo yes; else echo no; fi
}
gate_next "${ROOT}/c-bin"; WITH_BIN="${OUT}"
check "next with the binary names s9's change, worked out" yes "$(grep -qF -- "${S9}" <<< "${WITH_BIN}" && echo yes || echo "no: ${WITH_BIN}")"
CACHE="${ROOT}/c-bin"
check "next with the binary caches its answer in the one file" "${GATE_FILE}|\"${S9}\"" "$(files)|$(cat "${CACHE}/${GATE_FILE}" 2>&1)"
# load_only_bin's stand-in answers load_settings, which every call runs first, then is gone for the rest of the call.
load_only_bin "${ROOT}/no-such-binary"
gate_next "${ROOT}/c-none" SWARMDEV_BIN="${ROOT}/no-such-binary"
# release_due and release_stage run the binary's release forms, so a binary gone for the whole call
# names no release at all. If release_reader gave release_due its `failed:` line, next would read the
# line's words as a count, a tag and a base, and offer a release here.
check "next with SWARMDEV_BIN naming a missing file exits 0 and offers no patch" "ran|no" \
  "$([[ "${OUT}" == "exit "* ]] && echo "${OUT%%:*}" || echo ran)|$(offers_patch "${OUT}")"
CACHE="${ROOT}/c-none"
check "and writes no cache file" "" "$(files)"
# NO_FIXES' swarm fails the release-fixes form and runs make test's binary for every other entry, so
# next reaches the gate and the gate cannot answer. A gate that cannot answer is no patch: if
# release_reader read that failure as an empty answer (every change a fix), next would offer one here.
NO_FIXES="${ROOT}/no-fixes-bin"
# shellcheck disable=SC2016 # the $1, $2 and $@ are the wrapper's own
printf '#!/bin/sh\n[ "$1 $2" = "_reader release-fixes" ] && exit 3\nexec "%s" "$@"\n' "${SWARMDEV_BIN}" > "${NO_FIXES}"
chmod +x "${NO_FIXES}"
gate_next "${ROOT}/c-fail" SWARMDEV_BIN="${NO_FIXES}"
check "next with a binary whose release-fixes form fails exits 0, offers no patch and names the binary's exit" "ran|no|yes" \
  "$([[ "${OUT}" == "exit "* ]] && echo "${OUT%%:*}" || echo ran)|$(offers_patch "${OUT}")|$(grep -qF -- "non_fix_change cannot tell the fixes (the swarm binary exited 3)" <<< "${OUT}" && echo yes || echo "no: ${OUT}")"
CACHE="${ROOT}/c-fail"
check "and writes no cache file" "" "$(files)"
GHOST="abc1234 #99 story/ghost: docs/stories/ghost.md had no fix: true before the merge"
CACHE="${ROOT}/c-ghost"; seed "${GATE_FILE}" "\"${GHOST}\""
gate_next "${CACHE}"
check "next on a cache seeded with a line naming a PR the project lacks prints that line, not s9's" "yes|no" \
  "$(grep -qF -- "${GHOST}" <<< "${OUT}" && echo yes || echo no)|$(grep -qF -- "${S9}" <<< "${OUT}" && echo yes || echo no)"
CACHE="${ROOT}/c-empty"; seed "${GATE_FILE}" '""'
gate_next "${CACHE}"
check "next on a cache seeded with \"\" prints no non-fix line, and differs from the worked-out answer" "no|differs" \
  "$(grep -qF -- "${S9}" <<< "${OUT}" && echo yes || echo no)|$([[ "${OUT}" != "${WITH_BIN}" ]] && echo differs || echo same)"
# The same read tells a patch when there is one, so its no above is not a read that never matches.
check "next on a cache seeded with \"\" offers a patch" yes "$(offers_patch "${OUT}")"

if [[ ${fails} -gt 0 ]]; then echo "${fails} failed"; exit 1; fi
echo "all passed"
