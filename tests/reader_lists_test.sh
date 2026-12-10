#!/usr/bin/env bash
# reader_lists_test.sh — the board's list readers (slug_list, fm_list, fm_list_each and story_deps in
# bin/lib/board.sh) run the binary's _reader forms, and a loop over the board reads every story's list
# in one start, so swarm.sh next starts the binary as many times on a big board as on a small one. It
# runs next on graph-fixtures' board (tests/diff_fixtures_graph.sh's graph_board) and on the same board
# with every story copied once more, with SWARMDEV_BIN naming a wrapper that logs each start and then
# runs make test's binary. Both runs must start it the same number of times, take the same first step
# (its ready story may be a copy, which sorts first), and read the lead stories' after: values through
# one `_reader fm-list` start (board_snap_index's batch).
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

REPO="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
if [[ -z "${SWARMDEV_BIN:-}" || ! -x "${SWARMDEV_BIN}" ]]; then
  echo "FAIL SWARMDEV_BIN names no executable binary ('${SWARMDEV_BIN:-}'): run this test through make test, which builds it"
  exit 1
fi
tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[[ -d "${tmp}" ]] || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
trap 'rm -rf "${ROOT}"' EXIT
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config"   # under its own root, as every test file

fails=0
check() { # <name> <want> <got>
  if [[ "$2" == "$3" ]]; then echo "ok   $1"; else echo "FAIL $1: want '$2', got '$3'"; fails=$((fails + 1)); fi
}

WRAP="${ROOT}/wrap/swarm"; mkdir -p "${ROOT}/wrap"
# shellcheck disable=SC2016 # the $1 and $2 are the wrapper script's own
printf '#!/bin/sh\necho "$1 $2" >> "%s/starts"\nexec "%s" "$@"\n' "${ROOT}" "${SWARMDEV_BIN}" > "${WRAP}"
chmod +x "${WRAP}"

# graph_board, as the differential run's status_board and next_board fixtures build it.
# shellcheck source=tests/diff_fixtures_graph.sh
source "${REPO}/tests/diff_fixtures_graph.sh"
graph_board "${ROOT}/one"
graph_board "${ROOT}/two"
for f in "${ROOT}/two/docs/stories"/*.md; do
  [[ "${f##*/}" != README.md ]] || continue
  cp "${f}" "${f%.md}-copy.md"
done
check "the second board has twice the first one's stories" \
  "$(( $(find "${ROOT}/one/docs/stories" -name '*.md' ! -name README.md | wc -l) * 2 ))" "$(find "${ROOT}/two/docs/stories" -name '*.md' ! -name README.md | wc -l | tr -d ' ')"

# next_on <board> — swarm.sh next from the board's project, with the wrapper as the binary and the
# report's hour graph_board sets; prints its stdout, and leaves its starts in ${ROOT}/starts.<board>.
next_on() {
  : > "${ROOT}/starts"
  (cd "${ROOT}/$1" || exit 1
   env -u HERDR_ENV -u SWARM_PROJECT SWARMDEV_BIN="${WRAP}" SWARM_REPORT_SECONDS=3600 bash "${REPO}/bin/swarm.sh" next) \
    < /dev/null 2> "${ROOT}/err.$1"
  mv "${ROOT}/starts" "${ROOT}/starts.$1"
}
one="$(next_on one)"
two="$(next_on two)"
check "next names its step on the first board" "conduct e-core" "$(sed -n 1p <<< "${one}")"
check "next takes the same first step on both boards" "$(sed -n 1p <<< "${one}")" "$(sed -n 1p <<< "${two}")"
check "next prints nothing on stderr on the first board" "" "$(cat "${ROOT}/err.one")"
check "next starts the binary as many times on the board with twice the stories" \
  "$(wc -l < "${ROOT}/starts.one" | tr -d ' ')" "$(wc -l < "${ROOT}/starts.two" | tr -d ' ')"
check "next reads the lead stories' after: values in one _reader fm-list start, with twice the stories too" \
  "1 1" "$(grep -c '^_reader fm-list$' "${ROOT}/starts.one") $(grep -c '^_reader fm-list$' "${ROOT}/starts.two")"

if [[ ${fails} -gt 0 ]]; then echo "${fails} failed"; exit 1; fi
echo "all passed"
