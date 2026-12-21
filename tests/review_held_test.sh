#!/usr/bin/env bash
# review_held_test.sh — the record of a held review (the review entry's held record, cmd/swarm/review.go's
# reviewHold and reviewUnhold): through swarm.sh review on a story whose parent is
# still on the board, a --head review is held as before and writes .swarm/review-held/<slug> with the
# PR URL, the full head and the parent; the same review with no --head writes no record; and a later
# pass, once the parent has left the board, removes it. gh and herdr are stubs on PATH.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

SWARM="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)/bin/swarm.sh"
tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${tmp}" ] || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
trap 'rm -rf "${ROOT}"' EXIT
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config"
mkdir -p "${CLAUDE_CONFIG_DIR}"
fails=0
U="https://github.com/o/svc/pull"
# The reviewed head: every PR's head is VH, and no other PR is open (internal/review's Heads).
VH=cccccccccccccccccccccccccccccccccccccccc

check() { # <name> <want> <got>
  if [[ "$3" == "$2" ]]; then echo "ok   $1"; else echo "FAIL $1: want '$2', got '$3'"; fails=$((fails + 1)); fi
}
item() { # <board> <path> <front-matter line>... — a fresh item: its file, and no state file
  local path="$1/$2" title; rm -f "$(dirname "$1")/.swarm/board-state/${2%.md}"; shift 2
  title="$(basename "${path}" .md)"
  mkdir -p "$(dirname "${path}")"
  { echo ---; printf '%s\n' "$@"; echo ---; echo; echo "# ${title}"; } > "${path}"
}

mkdir -p "${ROOT}/bin"
# Its read of the review threads (review --head's) finds none open.
# shellcheck disable=SC2016 # the stub's own shell expands $1 and $2
printf '%s\n' '#!/bin/sh' 'case "$1 $2" in' "  'pr list') echo '[]' ;;" "  'pr view') echo '{\"headRefOid\":\"${VH}\"}' ;;" \
  "  'api graphql') echo '{\"data\":{\"repository\":{\"pullRequest\":{\"headRefOid\":\"${VH}\",\"reviewThreads\":{\"pageInfo\":{\"hasNextPage\":false,\"endCursor\":\"\"},\"nodes\":[]}}}}}' ;;" \
  '  *) exit 1 ;;' 'esac' > "${ROOT}/bin/gh"
printf '%s\n' '#!/bin/sh' 'exit 0' > "${ROOT}/bin/herdr"
chmod +x "${ROOT}/bin/gh" "${ROOT}/bin/herdr"

p="${ROOT}/proj"; b="${p}/docs"; rec="${p}/.swarm/review-held"
mkdir -p "${p}/.claude/swarm"; : > "${p}/.claude/swarm/config"
run() { (cd "${p}" && env -u HERDR_ENV -u SWARM_PROJECT PATH="${ROOT}/bin:${PATH}" bash "${SWARM}" "$@" 2>&1); }
# held_line <slug> <output> — held when the review printed its held refusal and no other line: a
# record's write prints nothing, and a review with no --head writes no record to refuse it.
held_line() {
  if [[ "$2" == *"held: $1 waits for vp to merge"* && "$2" != *$'\n'* ]]; then echo held; else echo "not held alone, got: $2"; fi
}

item "${b}" stories/vp.md "status: ready" "kind: code"
item "${b}" stories/vh.md "status: ready" "kind: code" "depends_on: [vp]"
item "${b}" stories/vn.md "status: ready" "kind: code" "depends_on: [vp]"

# --- A held --head review: refused as before, and its record names the PR, the full head and the parent.
rc=0; out="$(run review vh --head "${VH}" "${U}/10")" || rc=$?
check "review --head on a story whose parent is on the board is held, as before" "1|held" "${rc}|$(held_line vh "${out}")"
check "and .swarm/review-held/vh names the PR URL, the full head and the parent" \
  "slug: vh|pr: ${U}/10|head: ${VH}|held_by: vp" "$(paste -sd'|' - < "${rec}/vh" 2>&1)"

# --- The same held review with no --head writes no record.
rc=0; out="$(run review vn "${U}/11")" || rc=$?
check "review with no --head is held, as before, and writes no record" "1|held|no record" \
  "${rc}|$(held_line vn "${out}")|$([[ -e "${rec}/vn" ]] && echo "record: $(cat "${rec}/vn")" || echo no record)"

# --- Once the parent has left the board, the review passes and the record goes.
rm -f "${b}/stories/vp.md"
rc=0; out="$(run review vh --head "${VH}" "${U}/10")" || rc=$?
check "a later --head review that passes removes the held record" "0|no record" \
  "${rc}|$([[ -e "${rec}/vh" ]] && echo "record left; review said: ${out}" || echo no record)"

if [[ ${fails} -gt 0 ]]; then echo "${fails} check(s) failed"; exit 1; fi
echo "all review_held checks passed"
