#!/usr/bin/env bash
# reader_lists_test.sh — the board's list readers (slug_list, fm_list, fm_list_each and story_deps in
# bin/lib/board.sh) run the binary's _reader forms, and a loop over the board reads every story's list
# in one start, so swarm.sh next starts the binary as many times on a big board as on a small one. It
# runs next on graph-fixtures' board (tests/diff_fixtures_graph.sh's graph_board) and on the same board
# with every story copied once more, with SWARMDEV_BIN naming a wrapper that logs each start and then
# runs make test's binary. Both runs must start it the same number of times, take the same first step
# (its ready story may be a copy, which sorts first), and read the lead stories' after: values through
# one `_reader fm-list after` start (board_snap_index's batch).
# status --all reads each blocked story's deps and its epic's one story at a time (blocked_why), from
# the lists the report's snapshot read once (board_snap_lists), and whether a lead story waits on its
# epic from the snapshot's index (after_story): on both boards it must start `_reader story-deps`,
# `fm-list` and `slug-list` the same number of times, and print a blocked row for every blocked story.
# The second board's copy of the after: story writes its after: in brackets, a value only slug_list
# can read. Outside a report, next_step alone (the Stop hook's _step) starts the binary for an after:
# in brackets and not for a bare one.
# A list read that fails is no answer: with the binary's fm-list and story-deps forms made to fail,
# next names no epic for planning, whether or not the epic waits on one still open, and status --all
# keeps a story that waits on a split epic blocked by it, and one stacked on a story it cannot walk to
# tagged (costs money).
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
check "next reads the lead stories' after: values in one _reader fm-list start, with twice the stories too" \
  "1 1" "$(grep -c '^_reader fm-list after$' "${ROOT}/starts.one" || true) $(grep -c '^_reader fm-list after$' "${ROOT}/starts.two" || true)"

# --- A list read that fails holds what the lists gate.
# bad_bin <dir> <form>... — a swarm in <dir> that fails each of those _reader forms with a line on
# stderr and exit 2, as a binary with no such form does, and runs make test's binary for the rest.
bad_bin() {
  local d="$1" forms; shift
  forms="$(printf '"_reader %s"|' "$@")"
  mkdir -p "${d}"
  # shellcheck disable=SC2016 # the $1, $2 and $@ are the wrapper script's own
  printf '#!/bin/sh\ncase "$1 $2" in %s) echo "swarm: _reader $2: made to fail" >&2; exit 2 ;; esac\nexec "%s" "$@"\n' \
    "${forms%|}" "${SWARMDEV_BIN}" > "${d}/swarm"
  chmod +x "${d}/swarm"
}
bad_bin "${ROOT}/bad" fm-list story-deps
bad_bin "${ROOT}/badfm" fm-list
bad_bin "${ROOT}/baddeps" story-deps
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
# If a reader of one story's list (blocked_why, epic_deps, has_child_epics, after_story) ran the
# binary itself in a report, the second board's count is higher: it has twice the blocked stories,
# and an after: in brackets.
check "status --all starts _reader story-deps, fm-list and slug-list as many times on the board with twice the stories" \
  "$(list_starts one)" "$(list_starts two)"
# next_step alone (the Stop hook's _step) takes no snapshot, so it asks waits_on_epic about each lead
# story with an after:. On a board whose one active epic has two of them, one after: bare and one in
# brackets, only the bracketed one starts the binary. If waits_on_epic ran it for a bare after: too,
# this counts 2.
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
check "next_step alone starts _reader slug-list for the after: in brackets, and not for the bare one" \
  "_reader slug-list [e-only]" "$(grep '^_reader slug-list ' "${ROOT}/starts" | sort -u | tr '\n' ';' | sed 's/;$//')"

check "next names e-new for planning when it waits on nothing" "plan-epic e-new" "$(run_with "${WRAP}" free next | sed -n 1p)"
check "next names no epic while e-new waits on an open epic" 0 "$(names_plan "$(run_with "${WRAP}" held next)")"
# If plannable_epics read a failed batch as "no depends_on", this names e-new while e-dep holds it.
check "with the list forms failing, next names no epic while e-new waits on an open epic" 0 \
  "$(names_plan "$(run_with "${ROOT}/bad/swarm" held next)")"
check "the failed reads are said on stderr" yes "$(grep -q 'made to fail' "${ROOT}/err" && echo yes || echo no)"
check "with the list forms failing, next names no epic where e-new waits on nothing either: no read is no answer" 0 \
  "$(names_plan "$(run_with "${ROOT}/bad/swarm" free next)")"
# If has_child_epics read a failed batch as "no children", e-split reads as done and the row says
# waits-split's depends_on is finished.
SPLIT_ROW="  blocked: waits-split (by e-split)"
check "status --all shows waits-split blocked by the split epic" 1 "$(grep -cxF -- "${SPLIT_ROW}" <<< "${sone}" || true)"
check "with fm-list failing, the split epic stays open: waits-split is still blocked by it" 1 \
  "$(grep -cxF -- "${SPLIT_ROW}" <<< "$(run_with "${ROOT}/badfm/swarm" one status --all)" || true)"
# If open_parents read a failed story-deps as "no parents", money_why stops at rev-stacked, whose own
# costs: is none, and never reaches money-parent: the row loses its tag, and swarm.sh merge its hold.
MONEY_ROW="  awaiting your merge (costs money): rev-stacked https://github.com/o/r/pull/14"
check "status --all tags rev-stacked, which is stacked on a story that costs money" 1 "$(grep -cxF -- "${MONEY_ROW}" <<< "${sone}" || true)"
check "with story-deps failing, rev-stacked keeps the tag: a parent it cannot walk to may cost money" 1 \
  "$(grep -cxF -- "${MONEY_ROW}" <<< "$(run_with "${ROOT}/baddeps/swarm" one status --all)" || true)"

if [[ ${fails} -gt 0 ]]; then echo "${fails} failed"; exit 1; fi
echo "all passed"
