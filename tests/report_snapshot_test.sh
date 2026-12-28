#!/usr/bin/env bash
# report_snapshot_test.sh — a report reads the board's files once, at its start, and answers from that
# read, as a user runs swarm.sh (status --all, next, grants), on fixture boards:
# - status --all, next and grants print what the state rules give: a key set in state, a @base the item
#   no longer matches, two names that differ only in - and _2d, an epic's status in state, an epic: in
#   state that swarm.sh does not write, and an HLD's state, never read. A value with $( ) in it is never run.
#   status --all and next print the same with bash's snapshot read failed, as each reads its own.
# - A story made mid-report (by a herdr stub's agent list, after the report's start) is read from its
#   file, in its epic too, and one gone since is no open depends_on. On a board of names the snapshot
#   leaves out, status leaves its caller's stdin to the caller.
# - status --all's idle epics follow the story-to-epic index's rules.
# - The Waiting on you lines of the graph's readers: blocked_why's each reason, open_deps on done, open
#   and hand-step slugs, and costs_tag's (costs money).
# - During one `status` (outside herdr) on fixture boards of 20 stories in 5 epics and 60 in 15, the
#   basename, sed, awk and head runs grow per added story by at most GROWTH_BOUND.
# The snapshot itself is the binary's (internal/boardsnap), and its Go tests hold what it reads.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

REPO="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
SWARM="${REPO}/bin/swarm.sh"
tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${tmp}" ] || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
trap 'rm -rf "${ROOT}"' EXIT
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config" TMPDIR="${ROOT}/tmp"
mkdir -p "${TMPDIR}" "${ROOT}/bin" "${ROOT}/count"
# GROWTH_BOUND: the basename, sed, awk and head runs one status may add per added story. Each grew by
# tens a story: before the snapshot, as fm and get_fm ran sed, head or awk on every read; then as board
# and the report loops ran basename on every item, in walks made once per epic or per story in review.
GROWTH_BOUND=2.5

# The counting wrappers: each logs its name to COUNT_LOG, then runs the real program.
COUNTED="sed awk head basename perl cat rm mkdir mv grep tr wc"
# shellcheck disable=SC2016 # the wrappers' lines are literal
for t in ${COUNTED}; do
  printf '#!/bin/sh\necho %s >> "${COUNT_LOG:-/dev/null}"\nexec %s "$@"\n' "${t}" "$(command -v "${t}")" > "${ROOT}/count/${t}"
  chmod +x "${ROOT}/count/${t}"
done
# shellcheck disable=SC2016 # the stub's lines are literal
printf '#!/bin/sh\ncase "$1 $2" in "pr list") echo "[]" ;; esac\nexit 0\n' > "${ROOT}/bin/gh"
cp "${REPO}/tests/claude_stub.sh" "${ROOT}/bin/claude"
chmod +x "${ROOT}/bin/gh" "${ROOT}/bin/claude"
# nosnap/awk fails the snapshot's one read (the awk given SNAP_BOARD), logging each time to
# nosnap.log, and runs every other awk through the counting wrapper: a report then reads every value
# from the files, as with no snapshot. herdr/herdr is a herdr with no agent list; its agent list call,
# which status makes after the report starts and takes its snapshot, first runs the script HERDR_EDIT names, once.
mkdir -p "${ROOT}/nosnap" "${ROOT}/herdr"
# shellcheck disable=SC2016 # the stubs' lines are literal
printf '#!/bin/sh\n[ -z "${SNAP_BOARD+x}" ] || { echo refused >> "%s"; exit 2; }\nexec "%s" "$@"\n' \
  "${ROOT}/nosnap.log" "${ROOT}/count/awk" > "${ROOT}/nosnap/awk"
# shellcheck disable=SC2016 # the stubs' lines are literal
printf '#!/bin/sh\nif [ "$1 $2" = "agent list" ] && [ -f "${HERDR_EDIT:-}" ]; then sh "${HERDR_EDIT}"; rm -f "${HERDR_EDIT}"; fi\nexit 1\n' \
  > "${ROOT}/herdr/herdr"
chmod +x "${ROOT}/nosnap/awk" "${ROOT}/herdr/herdr"

# sw <project> <command>... — swarm.sh <command> run in <project> as a user runs it, with its stderr,
# outside herdr, the counting wrappers first on PATH (logging to COUNT_LOG when it is set). With
# NOSNAP=1 the snapshot's read fails (nosnap); with HERDR_EDIT it runs inside the herdr stub. A
# command that fails ends its output with its exit status and adds that line to sw-fails, which the
# check after the from-outside sections wants empty; the file does not stop there under set -e.
sw() {
  local pre="${ROOT}/count:${ROOT}/bin" in=(-u HERDR_ENV)
  [[ -z "${NOSNAP:-}" ]] || pre="${ROOT}/nosnap:${pre}"
  [[ -z "${HERDR_EDIT:-}" ]] || { pre="${ROOT}/herdr:${pre}"; in=(HERDR_ENV=1); }
  # shellcheck disable=SC2031 # PATH is the test's own here
  (cd "$1" && env -u HERDR_PANE_ID "${in[@]}" SWARM_REPORT_SECONDS=3600 PATH="${pre}:${PATH}" bash "${SWARM}" "${@:2}" 2>&1) \
    || { local rc=$?; echo "swarm.sh ${*:2} in ${1##*/} exited ${rc}" | tee -a "${ROOT}/sw-fails"; }
}
# project <dir> — make <dir> a git project with one commit, as status and next need.
project() {
  git -C "$1" init -q -b main
  git -C "$1" -c user.name=t -c user.email=t@t add -A
  git -C "$1" -c user.name=t -c user.email=t@t commit -qm init
}
# same <name> <project> <command>... — <command>'s output is the same with bash's snapshot read failed:
# status and next are the binary, which takes its own snapshot of the board in its own process, so the
# failing awk never reaches it.
same() { is "$1" "$(NOSNAP=1 sw "${@:2}")" "$(sw "${@:2}")"; }

fails=0
is() { if [[ "$3" == "$2" ]]; then echo "ok   $1"; else echo "FAIL $1: want '$2', got '$3'"; fails=$((fails + 1)); fi; }
holds() {
  if awk -v a="$3" -v b="$4" "BEGIN { exit !($2) }"; then echo "ok   $1"
  else echo "FAIL $1: $2 with a=$3, b=$4"; fails=$((fails + 1)); fi
}

# --- The fixture board: E's docs/{stories,epics,hld} and .swarm/board-state.
E="${ROOT}/eq"; B="${E}/docs"; ST="${E}/.swarm/board-state"
mkdir -p "${B}/stories" "${B}/epics" "${B}/hld" "${ST}/stories" "${ST}/epics" "${ST}/hld"
put() { printf '%s\n' "${@:2}" > "${B}/$1"; }
# a: status and prs set in state over the file's values (prs's @base empty, as the file's value is);
# epic in state, a key swarm.sh never writes there, is ignored; owner only in the body; a status in the
# body comes after the front matter's.
put stories/a.md --- 'status: ready' 'kind: code' 'epic: e' 'prs:' 'depends_on: []' --- '' '# a' \
  'owner: body-only' 'status: in-body'
printf 'status: review\nstatus@base: ready\nprs: https://github.com/o/r/pull/1\nprs@base:\nepic: other\n' > "${ST}/stories/a"
# b: a status@base the file no longer has (the file's value wins); held_by cleared in state, over a
# held_by line in the body.
put stories/b.md --- 'status: ready' 'kind:    code' 'title: spaced   ' --- '' 'held_by: body-val'
printf 'status: review\nstatus@base: blocked\nheld_by:\nheld_by@base:\n' > "${ST}/stories/b"
# c: no front matter; d: a third --- and a key after the front matter's end.
put stories/c.md 'status: loose' 'kind: code'
put stories/d.md --- 'status: done' --- 'kind: late' --- 'epic: later'
# Two names the snapshot's encoding must keep apart, and one it leaves out (a space).
# shellcheck disable=SC2016 # a value that must never run
put stories/x-y.md --- 'status: ready' 'note: it'"'"'s $(touch '"${ROOT}"'/pwned) a=b' ---
put stories/x_2dy.md --- 'status: blocked' ---
put 'stories/odd name.md' --- 'status: ready' ---
# An epic with the slug a, with a state of its own; an HLD, with a state file swarm.sh never reads.
put epics/a.md --- 'status: active' 'hld: h' ---
printf 'status: done\nstatus@base: active\n' > "${ST}/epics/a"
put hld/h.md --- 'status: agreed' 'grants: [epics]' ---
printf 'status: draft\n' > "${ST}/hld/h"
# The epic a's story counts in (its file's epic:), under h.
put epics/e.md --- 'status: active' 'hld: h' ---

# --- From outside: status --all, next and grants on a copy of E.
EO="${ROOT}/eq-out"; cp -R "${E}" "${EO}"; project "${EO}"
same "status --all prints the same with bash's snapshot read failed, as it reads its own" "${EO}" status --all
same "next prints the same with bash's snapshot read failed, as it reads its own" "${EO}" next
eo="$(sw "${EO}" status --all)"
is "status --all: a's status and prs from its state, over the file's" \
  "  awaiting your merge: a https://github.com/o/r/pull/1" "$(grep '^  awaiting your merge' <<< "${eo}" || true)"
is "status --all: b's state, set on a @base the file no longer has, loses to the file's ready" \
  "  story b" "$(grep -A1 '^Next$' <<< "${eo}" | sed -n 2p)"
is "status --all: x_2dy is blocked and x-y is not, two names the snapshot's encoding keeps apart" \
  "  blocked: x_2dy (by hand: no depends_on)" "$(grep '^  blocked:' <<< "${eo}" || true)"
is "status --all: the epic a is done from its state, so it is no idle epic to plan" \
  "" "$(grep '^  idle: epic a ' <<< "${eo}" || true)"
is "grants a: a's epic is its file's e, not its state's, and h is agreed from its file, as an HLD's state is never read" \
  "${EO}/docs/hld/h.md|epics|" "$(sw "${EO}" grants a | tr '\n' '|')"
is "status and next run none of a value" "" "$(ls "${ROOT}/pwned" 2>/dev/null || true)"

# A story made after the snapshot, and one gone since: herdr's agent list, mid-report, adds new, which
# depends on c, and removes c, which is open in the snapshot.
EM="${ROOT}/eq-mid"; cp -R "${E}" "${EM}"; project "${EM}"
printf "printf '%%s\\\\n' --- 'status: blocked' 'depends_on: [c]' --- > '%s'\nrm -f '%s'\n" \
  "${EM}/docs/stories/new.md" "${EM}/docs/stories/c.md" > "${ROOT}/edit-eq"
is "status --all reads a story made after the snapshot, and one gone since is no open depends_on" \
  "  blocked: new (its depends_on is finished: swarm.sh unblock readies it)" \
  "$(HERDR_EDIT="${ROOT}/edit-eq" sw "${EM}" status --all | grep '^  blocked: new' || true)"

# A board of only a name the snapshot leaves out: status leaves its caller's stdin to the caller.
mkdir -p "${ROOT}/odd-out/docs/stories"; printf -- '---\nstatus: ready\n---\n' > "${ROOT}/odd-out/docs/stories/a b.md"
project "${ROOT}/odd-out"
left="$({ sw "${ROOT}/odd-out" status --all > /dev/null; IFS= read -r l || true; printf '%s' "${l}"; } <<< "left for the caller")"
is "status on a board of names the snapshot leaves out leaves the caller's stdin to it" "left for the caller" "${left}"

# --- From outside: the index through status --all's idle lines, which name each active epic no story
# counts in. V has one epic per rule: va's only story is an after: lead story of its own, vb's a
# lead story whose after: names ve, vc's one whose kind: lead is in state (after: vc), vd's one whose
# epic: is only in its body, and ve has a ready code story.
V="${ROOT}/v"
mkdir -p "${V}/docs/stories" "${V}/docs/epics" "${V}/.swarm/board-state/stories"
vput() { printf '%s\n' "${@:2}" > "${V}/docs/$1"; }
for e in va vb vc vd ve; do vput "epics/${e}.md" --- 'status: active' ---; done
vput stories/a1.md --- 'kind: code' 'epic: ve' 'status: ready' ---
vput stories/b-after.md --- 'kind: lead' 'epic: va' 'after: va' 'status: ready' ---
vput stories/c_other.md --- 'kind: lead' 'epic: vb' 'after: [ve]' 'status: ready' ---
vput stories/d.md --- 'kind: code' 'status: ready' ---
vput stories/e.md --- 'kind: code' 'epic: vc' 'after: vc' 'status: ready' ---
printf 'kind: lead\nkind@base: code\n' > "${V}/.swarm/board-state/stories/e"
vput stories/f.md --- 'kind: code' 'status: ready' --- '' 'epic: vd'
project "${V}"
idle() { grep '^  idle: epic ' | sed 's/^  idle: epic \([^ ]*\) .*/\1/' | tr '\n' ' ' || true; }
same "status --all prints the same on V with bash's snapshot read failed, as it reads its own" "${V}" status --all
is "status --all's idle epics: an after: lead story of its own epic, or of kind: lead in state, counts in none; one naming another epic counts, and so does an epic: in the body" \
  "va vc " "$(sw "${V}" status --all | idle)"
VM="${ROOT}/v-mid"; cp -R "${V}" "${VM}"
printf "printf '%%s\\\\n' --- 'kind: code' 'epic: va' 'status: ready' --- > '%s'\n" "${VM}/docs/stories/g.md" > "${ROOT}/edit-v"
is "status --all counts a story made after the snapshot in its epic, read from its file" \
  "vc " "$(HERDR_EDIT="${ROOT}/edit-v" sw "${VM}" status --all | idle)"

# --- From outside: the graph's readers through status --all's Waiting on you lines: blocked_why on
# each reason a story waits, open_deps on done, open and hand-step slugs, and costs_tag on costs: money,
# a block list, none, and a stacked child of a story that costs money.
G="${ROOT}/g"; mkdir -p "${G}/docs/stories" "${G}/docs/epics"
gput() { printf '%s\n' "${@:2}" > "${G}/docs/$1"; }
gput epics/ge.md --- 'status: active' 'depends_on: [s-open]' ---
gput stories/s-done.md --- 'kind: code' 'status: done' ---
gput stories/s-open.md --- 'kind: code' 'status: ready' ---
gput stories/blk-hand.md --- 'kind: code' 'status: blocked' ---
gput stories/blk-done.md --- 'kind: code' 'status: blocked' 'depends_on: [s-done]' ---
gput stories/blk-open.md --- 'kind: code' 'status: blocked' 'depends_on: [s-done, s-open]' ---
gput stories/blk-step.md --- 'kind: code' 'status: blocked' 'depends_on: [operator:x]' ---
gput stories/blk-epic.md --- 'kind: code' 'status: blocked' 'epic: ge' 'depends_on: [s-done]' ---
gput stories/m.md --- 'kind: code' 'status: review' 'costs: money' 'prs: https://github.com/o/r/pull/7' ---
gput stories/n.md --- 'kind: code' 'status: review' 'costs: none' 'prs: https://github.com/o/r/pull/8' ---
gput stories/k.md --- 'kind: code' 'status: review' 'depends_on: [m]' 'prs: https://github.com/o/r/pull/9' ---
gput stories/q.md --- 'kind: code' 'status: review' 'costs:' '  - Money' 'prs: https://github.com/o/r/pull/10' ---
project "${G}"
same "status --all prints the same on G with bash's snapshot read failed, as it reads its own" "${G}" status --all
go="$(sw "${G}" status --all)"
is "blocked_why: a blocked story with no depends_on waits by hand" \
  "  blocked: blk-hand (by hand: no depends_on)" "$(grep '^  blocked: blk-hand ' <<< "${go}" || true)"
is "blocked_why: an open depends_on story, and a hand step, which no agent builds" \
  "  blocked: blk-open (by s-open)|  blocked: blk-step (by operator:x, which no agent builds)|" \
  "$(grep -E '^  blocked: blk-(open|step) ' <<< "${go}" | tr '\n' '|' || true)"
is "blocked_why: a finished depends_on whose epic still waits names the epic's open one" \
  "  blocked: blk-epic (its depends_on is finished, but its epic ge waits on s-open)" "$(grep '^  blocked: blk-epic ' <<< "${go}" || true)"
is "open_deps: a done story is not open, so its blocked story is unblock's" \
  "  blocked: blk-done (its depends_on is finished: swarm.sh unblock readies it)" "$(grep '^  blocked: blk-done ' <<< "${go}" || true)"
is "costs_tag: costs: money, a block list's Money and a story stacked on one cost money; costs: none does not" \
  "  awaiting your merge (costs money): k https://github.com/o/r/pull/9|  awaiting your merge (costs money): m https://github.com/o/r/pull/7|  awaiting your merge: n https://github.com/o/r/pull/8|  awaiting your merge (costs money): q https://github.com/o/r/pull/10|" \
  "$(grep '^  awaiting your merge' <<< "${go}" | tr '\n' '|' || true)"

is "every swarm.sh command the from-outside checks ran exited 0" "" "$(cat "${ROOT}/sw-fails" 2>/dev/null || true)"

# --- status's basename, sed, awk and head runs on 20 and 60 stories.
# board <n> — a project of <n> stories, in <n>/4 epics under an agreed HLD: ready, blocked on the one
# before, in review through state, done, in turn.
board() {
  local P="${ROOT}/p$1" i e ne=$(( $1 / 4 ))
  mkdir -p "${P}/docs/stories" "${P}/docs/epics" "${P}/docs/hld" "${P}/.swarm/board-state/stories"
  git -C "${P}" init -q -b main
  it() { { echo ---; printf '%s\n' "${@:3}"; echo ---; echo; echo "# $2"; } > "${P}/docs/$1/$2.md"; }
  it hld h 'status: agreed' 'grants: [epics]'
  for ((e = 1; e <= ne; e++)); do it epics "e${e}" 'status: active' 'hld: h'; done
  for ((i = 1; i <= $1; i++)); do
    e=$(( i % ne + 1 ))
    case $(( i % 4 )) in
      0) it stories "s${i}" 'kind: code' "epic: e${e}" 'status: ready' 'depends_on: []' ;;
      1) it stories "s${i}" 'kind: code' "epic: e${e}" 'status: blocked' "depends_on: [s$(( i > 1 ? i - 1 : 1 ))]" ;;
      2) it stories "s${i}" 'kind: code' "epic: e${e}" 'status: ready' 'depends_on: []'
         printf 'status: review\nstatus@base: ready\nprs: https://github.com/o/r/pull/%s\nprs@base:\n' "${i}" > "${P}/.swarm/board-state/stories/s${i}" ;;
      3) it stories "s${i}" 'kind: code' "epic: e${e}" 'status: done' 'depends_on: []' ;;
    esac
  done
  git -C "${P}" -c user.name=t -c user.email=t@t add -A
  git -C "${P}" -c user.name=t -c user.email=t@t commit -qm init
}
# runs <n> — the basename, sed, awk and head runs of one status on board <n>; its output goes to ${ROOT}/out<n>.
# Its deadline is an hour (SWARM_REPORT_SECONDS): on a loaded host status's own work on 60 stories can
# pass the default 30 s, and Waiting on you, due past it, would be skipped with no rows to count.
runs() {
  : > "${ROOT}/count$1"
  # shellcheck disable=SC2031 # PATH is the test's own here
  (cd "${ROOT}/p$1" && env -u HERDR_ENV -u HERDR_PANE_ID COUNT_LOG="${ROOT}/count$1" SWARM_REPORT_SECONDS=3600 \
    PATH="${ROOT}/count:${ROOT}/bin:${PATH}" bash "${SWARM}" status > "${ROOT}/out$1" 2>&1) || echo "status on $1 stories failed: $(cat "${ROOT}/out$1")" >&2
  grep -cxE 'basename|sed|awk|head' "${ROOT}/count$1" || true
}
board 20; board 60
c20="$(runs 20)"; c60="$(runs 60)"
echo "status's basename, sed, awk and head runs: ${c20} on 20 stories, ${c60} on 60"
is "status on 60 stories lists the 15 in review" 15 "$(grep -c '^  awaiting your merge: ' "${ROOT}/out60" || true)"
holds "status's basename, sed, awk and head runs grow per added story by at most ${GROWTH_BOUND} (tens before the snapshot, and before board named its files with no basename)" \
  "(b - a) / 40 <= ${GROWTH_BOUND}" "${c20}" "${c60}"

[[ ${fails} -eq 0 ]] || { echo "${fails} failed"; exit 1; }
echo "all passed"
