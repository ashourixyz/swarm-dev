#!/usr/bin/env bash
# events_tail_merge_test.sh — the events.tsv readers merge, next and a stacked start run read the outcome
# without its key=value tail (eventsoutcome): base_merged (dropped_lines' read too, with an empty slug),
# base_merged_from, key_reds, red_mains, main_key and stacked_parents, each through the swarm.sh entry that
# holds it. Each runs over two stand-in projects (events_tail_helpers.sh):
# the committed fixture plus inline rows for forms its cut lacks, plain, and the same with a tail on
# every row. For every target of the rows it reads (every main_key for key_reds), a text reader prints
# the same in both and a predicate gives the same status; each gives its expected output, or its
# expected success and failure statuses, in both. next's readers of the log moved to Go (internal/next's
# ReportCollected, FixMainOwner and MergeRefused, read through eventsoutcome): their tests' events.tsv
# has tailed rows. So do last_event's and reset_at's (internal/boardstate's TestStoryReads).
# swarm.sh hold refuses a story whose last row is a tailed reconcile reopen, as it does untailed.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO="$(cd "${HERE}/.." && pwd)"
tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${tmp}" ] || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
trap 'rm -rf "${ROOT}"' EXIT
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config"
# shellcheck source=tests/events_tail_helpers.sh
. "${HERE}/events_tail_helpers.sh"
fails=0

check() { # <name> <test...>
  local name="$1"; shift
  if "$@"; then echo "ok   ${name}"; else echo "FAIL ${name}"; fails=$((fails + 1)); fi
}

# The tail: the separator the log's format puts after an outcome, and two fields.
TAIL=" ~~ round=2 verdict=pass"

# Inline rows for forms the fixture's cut lacks, after its last row (2026-10-29T01:14:39Z).
# zzx: GitHub's merge of the base, named alone (BM1, the older form) and with the head it came from
# (BM2 from BM0). o/r main: red R1, a main-green naming no red (an older record, clearing R1), then red
# R2. o/s main: red S2, then red S1, whose fix-main story retired, superseded by S2's (red_mains gives
# S2). zzh: a held merge, then a new review that clears it. zzr: a ready story reset, then reopened by
# reconcile, its last row. zzc: a stacked start on zzd that a close follows, an abandoned start.
BM0=b000000000000000000000000000000000000000; BM1=b100000000000000000000000000000000000000
BM2=b200000000000000000000000000000000000000
R1=c100000000000000000000000000000000000000; R2=c200000000000000000000000000000000000000
S1=d100000000000000000000000000000000000000; S2=d200000000000000000000000000000000000000
G0=e000000000000000000000000000000000000000
EVENTS="${ROOT}/events.tsv"
cp "${EVENTS_FIXTURE}" "${EVENTS}"
row() { printf '2026-10-29T0%s:00:00Z\t%s\t%s\twz:pz\t%s\n' "$1" "$2" "$3" "$4" >> "${EVENTS}"; }
row 2 merge zzx "base-merged ${BM1}"
row 2 merge zzx "base-merged ${BM2} from ${BM0}"
row 3 main-red "${R1}" "o/r main test (failure)"
row 3 main-green "${G0}" "o/r main"
row 3 main-red "${R2}" "o/r main test (failure)"
row 4 main-red "${S2}" "o/s main test (failure)"
row 4 main-red "${S1}" "o/s main test (failure)"
row 4 fix-main "fix-main-${S1:0:7}" "retired: superseded by fix-main-${S2:0:7}"
row 5 merge zzh "held: https://github.com/o/r/pull/90 (costs money); the user merges it"
row 5 review zzh "ok (https://github.com/o/r/pull/90)"
row 6 reset zzr "ok (re-scoped)"
row 6 reconcile zzr "ok (reopened)"
row 7 stacked zzc "ok (on zzd)"
row 7 close zzc ok

# Both projects: the fixture's zzd story was started from pane wb:pb, which a tab record names as
# conductor conduct-zzq, and zzr and zzs are ready stories on the board (hold).
PLAIN="${ROOT}/plain/proj"; TAILED="${ROOT}/tailed/proj"
for p in "${PLAIN}" "${TAILED}"; do
  if [[ "${p}" == "${TAILED}" ]]; then events_project "${p}" "${EVENTS}" "${TAIL}"; else events_project "${p}" "${EVENTS}"; fi
  mkdir -p "${p}/.swarm/state"; echo "wb:pb conduct-zzq" > "${p}/.swarm/state/zzq"
  for s in zzr zzs; do printf -- '---\nkind: code\nstatus: ready\n---\n\n# %s\n' "${s}" > "${p}/docs/stories/${s}.md"; done
done
all_tailed() { awk -F'\t' -v t="${TAIL}" 'substr($5, length($5) - length(t) + 1) != t { bad = 1 } END { exit bad || NR < 400 }' "$1"; }
check "the tailed copy's rows all end in the tail" all_tailed "${TAILED}/.swarm/events.tsv"

# targets <commands> — every target of the events file's rows whose command matches the regex
# <commands>. A reader runs for each target of the rows it reads: for any other it reads no row, and
# gives the same in both projects.
targets() { awk -F'\t' -v c="$1" '$2 ~ c { print $3 }' "${EVENTS}" | sort -u; }
# Every main_key the main-red and main-green rows name (key_reds' argument).
KEYS="$(awk -F'\t' '$2 == "main-red" || $2 == "main-green" { split($5, w, " "); print w[1] " " w[2] }' "${EVENTS}" | sort -u)"

# entry <reader> [args...] — `swarm.sh _<reader> [args...]` over the project in the current directory
# (same_output cd's into it), with the reader's underscores as dashes. One that is no read-only command logs
# a line under its own name, which no reader here reads.
entry() {
  local name="_${1//_/-}"; shift
  env -u HERDR_ENV -u SWARM_PROJECT bash "${REPO}/bin/swarm.sh" "${name}" "$@"
}
# each <list> <reader> [args...] — for each line of <list> and an empty one (base_merged's any
# story, dropped_lines' read): a line `<it>:`, then what entry <reader> <it> [args...] prints.
each() {
  local t list="$1" fn="$2"; shift 2
  while IFS= read -r t <&3; do echo "${t}:"; entry "${fn}" "${t}" "$@"; done 3<<< "${list}"$'\n'
}
# each_rc <list> <reader> [args...] — for each of each's lines, `<it><tab><exit status>`.
each_rc() {
  local t r list="$1" fn="$2"; shift 2
  while IFS= read -r t <&3; do r=0; entry "${fn}" "${t}" "$@" || r=$?; printf '%s\t%s\n' "${t}" "${r}"; done 3<<< "${list}"$'\n'
}
# rc <reader> [args...] — the exit status of entry <reader>, printed.
rc() { local r=0; entry "$@" || r=$?; echo "${r}"; }
# both <want> <command>... — <command> prints <want> over the plain project and over the tailed one.
both() {
  local want="$1" p got; shift
  for p in "${PLAIN}" "${TAILED}"; do
    got="$(cd "${p}" && "$@" 2>/dev/null)" || true
    [[ "${got}" == "${want}" ]] || { echo "  ${p#"${ROOT}/"}: want '${want}', got '${got}'" >&2; return 1; }
  done
}
same() { same_output "${PLAIN}" "${TAILED}" "$@"; }

# Every target, plain and tailed: the same output for a text reader, the same status for a predicate.
MERGES="$(targets '^merge$')"
check "base_merged, a head named alone: the same status for every merge target" same each_rc "${MERGES}" base_merged "${BM1}"
check "base_merged, a head named with its from: the same status for every merge target" same each_rc "${MERGES}" base_merged "${BM2}"
check "base_merged_from: the same head for every merge target" same each "${MERGES}" base_merged_from "${BM2}"
check "key_reds: the same reds for every key" same each "${KEYS}" key_reds
check "key_reds live: the same reds for every key" same each "${KEYS}" key_reds live
check "red_mains: the same reds" same entry red_mains
check "stacked_parents: the same parents for every stacked, story, close or reset target" \
  same each "$(targets '^(stacked|story|close|reset)(:|$)')" stacked_parents

# What each gives, plain and tailed: a text reader prints its value; a predicate succeeds and fails.
check "base_merged: a head named alone is zzx's base merge" both 0 rc base_merged zzx "${BM1}"
check "base_merged: a head named with the head it came from is zzx's base merge" both 0 rc base_merged zzx "${BM2}"
check "base_merged: the head it came from is not" both 1 rc base_merged zzx "${BM0}"
check "base_merged: zzx's base merge is not another story's" both 1 rc base_merged zzep "${BM2}"
check "base_merged, empty slug (dropped_lines): any story's base merge" both 0 rc base_merged "" "${BM2}"
check "base_merged, empty slug (dropped_lines): not a head no row names" both 1 rc base_merged "" "${BM0}"
check "base_merged_from: the head zzx's base merge came from" both "${BM0}" entry base_merged_from zzx "${BM2}"
check "key_reds: both of o/r main's reds" both "${R1}"$'\n'"${R2}" entry key_reds "o/r main"
check "key_reds live: the red after the green that names no red" both "${R2}" entry key_reds "o/r main" live
check "red_mains: each key's live red, oldest first, a superseded red giving way to the one covering it" \
  both "0000000000000000000000000000000000000002 zzbp/swarm-dev main test (failure)"$'\n'"${R2} o/r main test (failure)"$'\n'"${S2} o/s main test (failure)" entry red_mains
check "main_key: the key those rows hold, whatever case the repo's name came in" both "o/r main" entry main_key O/R main
check "stacked_parents: zzm's build stacked on zzd" both zzd entry stacked_parents zzm
check "stacked_parents: zzc's stacked start, which a close follows, gives no parents" both "" entry stacked_parents zzc

# swarm.sh hold: zzr's last row is reconcile's reopen, so hold refuses it, tailed as untailed. zzs, a
# ready story whose last row is not reconcile's reopen, is held in both: the refusal is zzr's own.
hold() { # <project> <slug> — hold's status and the line it printed last
  local out r=0
  out="$(cd "$1" && env -u HERDR_ENV -u SWARM_PROJECT bash "${REPO}/bin/swarm.sh" hold "$2" 'touches x' 2>&1)" || r=$?
  echo "${r} ${out##*$'\n'}"
}
REFUSED="1 swarm: hold: zzr's PR was closed unmerged; it is the lead's: list it in your report"
check "hold refuses zzr, its last row reconcile's reopen, untailed" [ "$(hold "${PLAIN}" zzr)" == "${REFUSED}" ]
check "hold refuses zzr, its last row reconcile's reopen, tailed" [ "$(hold "${TAILED}" zzr)" == "${REFUSED}" ]
check "hold holds zzs, a ready story whose last row is not reconcile's reopen, untailed and tailed" \
  [ "$(hold "${PLAIN}" zzs)|$(hold "${TAILED}" zzs)" == "0 logged: hold zzs: touches x|0 logged: hold zzs: touches x" ]

[[ ${fails} -eq 0 ]] || { echo "${fails} failed"; exit 1; }
echo "all passed"
