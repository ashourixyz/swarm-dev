#!/usr/bin/env bash
# reader_lists_test.sh — the board's list readers (slug_list, fm_list, fm_list_each and story_deps in
# bin/lib/board.sh) run the binary's _reader forms, and a loop over the board reads every story's list
# in one start, so swarm.sh next starts the binary as many times on a big board as on a small one. It
# runs next on graph-fixtures' board (tests/diff_fixtures_graph.sh's graph_board) and on the same board
# with every story copied once more, with SWARMDEV_BIN naming a wrapper that logs each start and then
# runs make test's binary. Both runs must start it the same number of times, take the same first step
# (its ready story may be a copy, which sorts first), and read the lead stories' after: values through
# one `_reader fm-list after` start (board_snap_index's batch).
# status --all prints a blocked row for every blocked story, and on both boards it must start
# `_reader story-deps`, `fm-list` and `slug-list` the same number of times: the report's snapshot
# reads the stories' and epics' lists once (board_snap_lists), and no reader of one item's list runs
# the binary itself. The second board's copy of the after: story writes its after: in brackets, a
# value only slug_list can read. next, on a board whose active epic has no stories, reads that epic's
# parent: and depends_on from the snapshot. Outside a report, next_step alone (the Stop hook's _step)
# starts the binary for an after: in brackets and not for a bare one.
# A list read that fails is no answer: with the binary's fm-list and story-deps forms made to fail,
# next names no epic for planning, whether or not the epic waits on one still open.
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
# Each start is a line: the entry, its form and its first argument (fm-list's key, story-deps' first file).
# shellcheck disable=SC2016 # the $1, $2 and $3 are the wrapper script's own
printf '#!/bin/sh\necho "$1 $2 $3" >> "%s/starts"\nexec "%s" "$@"\n' "${ROOT}" "${SWARMDEV_BIN}" > "${WRAP}"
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
# The copy of the lead story that waits on its epic writes that in brackets.
sed -i.bak 's/^after: e-after$/after: [e-after]/' "${ROOT}/two/docs/stories/after-lead-copy.md" && rm -f "${ROOT}/two/docs/stories/after-lead-copy.md.bak"
check "the second board's copy of after-lead writes its after: in brackets" 1 "$(grep -c -x 'after: \[e-after\]' "${ROOT}/two/docs/stories/after-lead-copy.md" || true)"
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
# next is the binary, which reads every list in its own process: it starts no _reader for them.
check "next reads the lead stories' after: values in its own process, with no _reader fm-list start, with twice the stories too" \
  "0 0" "$(grep -c '^_reader fm-list after$' "${ROOT}/starts.one" || true) $(grep -c '^_reader fm-list after$' "${ROOT}/starts.two" || true)"

# --- A list read that fails holds what the lists gate.
# plan_board <name> [<front-matter line of e-new>...] — a board whose active epic e-new has no stories:
# next names it for planning unless a depends_on holds it. e-dep is active with one story, blocked by
# hand, so it is open and holds an epic that waits on it (dep_holds).
plan_board() {
  local p="${ROOT}/$1"; shift
  mkdir -p "${p}/.claude/swarm" "${p}/.swarm" "${p}/docs/stories" "${p}/docs/epics"
  git -C "${p}" init -q
  : > "${p}/.claude/swarm/config"
  printf '# the board\n' > "${p}/docs/stories/README.md"
  graph_item "${p}/docs/epics" e-dep "status: active"
  graph_item "${p}/docs/stories" d1 "status: blocked" "kind: code" "epic: e-dep"
  graph_item "${p}/docs/epics" e-new "status: active" "$@"
}
plan_board held "depends_on: [e-dep]"
plan_board free
# run_with <binary> <board> <command>... — swarm.sh <command> from the board's project with that
# binary; prints its stdout, and leaves its stderr in ${ROOT}/err.
run_with() {
  local bin="$1" b="$2"; shift 2
  (cd "${ROOT}/${b}" || exit 1
   env -u HERDR_ENV -u SWARM_PROJECT SWARMDEV_BIN="${bin}" SWARM_REPORT_SECONDS=3600 bash "${REPO}/bin/swarm.sh" "$@") \
    < /dev/null 2> "${ROOT}/err"
}
# names_plan <output> — how many of next's lines name e-new for planning (its step, or an idle: line).
names_plan() { grep -c 'plan-epic e-new' <<< "$1" || true; }

# --- status --all reads each blocked story's lists from the report's snapshot.
# status_on <board> — swarm.sh status --all from the board's project with the logging wrapper; prints
# its stdout, and leaves its starts in ${ROOT}/starts.status.<board>.
status_on() {
  : > "${ROOT}/starts"
  run_with "${WRAP}" "$1" status --all
  mv "${ROOT}/starts" "${ROOT}/starts.status.$1"
}
# list_starts <board> — how many of that run's starts are the three list forms.
list_starts() { grep -c -E '^_reader (story-deps|fm-list|slug-list) ' "${ROOT}/starts.status.$1" || true; }
sone="$(status_on one)"
stwo="$(status_on two)"
blocked="$(grep -l '^status: blocked' "${ROOT}/one/docs/stories"/*.md | wc -l | tr -d ' ')"
check "status --all has a blocked row for each of the first board's blocked stories" \
  "${blocked}" "$(grep -c '^  blocked: ' <<< "${sone}" || true)"
check "and for each of the second board's, twice as many" \
  "$((blocked * 2))" "$(grep -c '^  blocked: ' <<< "${stwo}" || true)"
check "status --all starts the list readers on the first board" yes \
  "$([[ "$(list_starts one)" -gt 0 ]] && echo yes || echo no)"
# If a reader of one story's list ran the binary itself in a report (board_snap_index's after_story
# for each story, in place of its one batch), the second board's count is higher: it has twice the
# stories, and an after: in brackets.
check "status --all starts _reader story-deps, fm-list and slug-list as many times on the board with twice the stories" \
  "$(list_starts one)" "$(list_starts two)"
# The Stop hook's _step is the binary too, and reads each lead story's after:, bare or in brackets, in
# its own process: it starts no _reader slug-list for either.
ab="${ROOT}/afterb"
mkdir -p "${ab}/.claude/swarm" "${ab}/.swarm" "${ab}/docs/stories" "${ab}/docs/epics"
git -C "${ab}" init -q
: > "${ab}/.claude/swarm/config"
printf '# the board\n' > "${ab}/docs/stories/README.md"
graph_item "${ab}/docs/epics" e-only "status: active"
graph_item "${ab}/docs/stories" a1 "status: blocked" "kind: lead" "epic: e-only" "after: e-only"
graph_item "${ab}/docs/stories" a2 "status: blocked" "kind: lead" "epic: e-only" "after: [e-only]"
: > "${ROOT}/starts"
run_with "${WRAP}" afterb _step > /dev/null
check "next_step alone starts no _reader slug-list, for the after: in brackets or the bare one" \
  "" "$(grep '^_reader slug-list ' "${ROOT}/starts" | sort -u | tr '\n' ';' | sed 's/;$//')"

check "next names e-new for planning when it waits on nothing" "plan-epic e-new" "$(run_with "${WRAP}" free next | sed -n 1p)"
: > "${ROOT}/starts"
held_out="$(run_with "${WRAP}" held next)"
check "next names no epic while e-new waits on an open epic" 0 "$(names_plan "${held_out}")"
# e-new is an active epic with no stories, so next's held-deps rule reads its parent: and depends_on,
# in its own process: no list-reader start.
check "next reads e-new's lists in its own process, with no list-reader start" 0 \
  "$(grep -c -E '^_reader (story-deps|fm-list|slug-list) ' "${ROOT}/starts" || true)"
# A read of e-new that fails is no answer: next names no epic for planning, on the board where e-new
# waits on nothing as on the one where e-dep holds it, and says on stderr which read failed. The read
# that fails is one next makes itself: e-new's epic file, at mode 000, whose status, parent: and
# depends_on are all read from it. If a failed read counted as no depends_on, the free board's next
# would name e-new. Under root a mode-000 file can still be read, so the checks are left out there.
if [[ "$(id -u)" == 0 ]]; then
  echo "skip with e-new's epic file unreadable, next names no epic and says why (root reads mode-000 files)"
else
  for b in free held; do
    cp -R "${ROOT}/${b}" "${ROOT}/${b}-unread"; chmod 000 "${ROOT}/${b}-unread/docs/epics/e-new.md"
    out="$(run_with "${SWARMDEV_BIN}" "${b}-unread" next)" || true   # a read that stops next's step stops next
    chmod 644 "${ROOT}/${b}-unread/docs/epics/e-new.md"
    check "with e-new's epic file unreadable on the ${b} board, next names no epic: no read is no answer" 0 "$(names_plan "${out}")"
    check "with e-new's epic file unreadable on the ${b} board, next says on stderr that its read failed" yes \
      "$(grep -qF "open ${ROOT}/${b}-unread/docs/epics/e-new.md: permission denied" "${ROOT}/err" && echo yes || echo "no: $(cat "${ROOT}/err")")"
  done
fi

if [[ ${fails} -gt 0 ]]; then echo "${fails} failed"; exit 1; fi
echo "all passed"
