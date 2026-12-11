# shellcheck shell=bash
# record.sh — rewrites expected.tsv from bin/lib/board.sh and bin/lib/merge.sh, the bash that
# report.go replaces. Run it from anywhere, with no argument: `/bin/bash internal/next/testdata/report/record.sh`.
#
# It cuts next_report, next_seen, unlisted_prs, unlisted_read, next_lines, read_args and within out of
# the bash and runs them as they are. Every other read they make is a stub here that answers from the
# case's inputs (the C_* globals) and adds its name to a call log: next_step, next_queued,
# running_conductors, conduct_ready, unlisted_prs (in report cases), report_skipped, lead_hold_lines,
# idle_lines and lead_bottleneck, and the report window's helpers, which do nothing. gh is a stub on
# PATH, as within runs a program, never a function. report_test.go reads the rows, so it needs no bash.
#
# Each row is <kind> TAB <case> TAB <field>..., every field Go-quoted without its quotes (\\ \" \t \n \r),
# as strconv.Unquote reads them. "-" in a file's field means no file. The kinds and their fields:
#   report    herdr step held queued running started rc unlisted skipped holds idle bottleneck,
#             then what bash gave: stdout, the call log (space-separated), idle_lines' argument,
#             lead_bottleneck's first two arguments (tab-joined), and next_report's exit with stdout closed.
#   seen      herdr noagent checked now before, then the file after and the lead folder's files.
#   unlisted  origin kept ghout ghrc cut prs, then stdout and gh's arguments (tab-joined; "" when gh
#             never ran). cut 1 puts the report's deadline behind, so within cuts the read at once.
#   lines     step held holds, then stdout.
#
# The recorded rows came from this script under bash 3.2 (macOS), LC_ALL=C. Run it again only to add
# a case, and read the diff.
# The C_* globals, PROJECT_DIR, HERDR_ENV and the next_seen and unlisted_prs globals are read by the
# functions cut from the bash.
# shellcheck disable=SC2034
set -euo pipefail
export LC_ALL=C

here="$(cd "$(dirname "$0")" && pwd)"
root="$(cd "${here}/../../../.." && pwd)"
tmp="$(mktemp -d)"
trap 'rm -rf "${tmp}"' EXIT
out="${here}/expected.tsv"

# cut <file> <function> — the function's definition from <file>, its first line to the first `}` or
# `)` alone on a line: a function of more than one line.
cut() { sed -n "/^$2() [{(]/,/^[})]\$/p" "${root}/bin/lib/$1"; }

for f in next_report next_seen unlisted_prs unlisted_read next_lines; do eval "$(cut board.sh "${f}")"; done
eval "$(cut merge.sh within)"
eval "$(grep -E '^read_args\(\) ' "${root}/bin/lib/merge.sh")"
eval "$(grep -E '^UNLISTED_LIMIT=' "${root}/bin/lib/board.sh")"
unlisted_real="$(declare -f unlisted_prs)"

# The gh stub: its arguments, tab-joined, to GH_ARGS; GH_OUT's text on stdout; exit GH_RC.
mkdir -p "${tmp}/bin"
cat > "${tmp}/bin/gh" <<'GH'
#!/bin/bash
(IFS=$'\t'; printf '%s' "$*") > "${GH_ARGS}"
printf '%s' "${GH_OUT}"
exit "${GH_RC}"
GH
chmod +x "${tmp}/bin/gh"
export PATH="${tmp}/bin:${PATH}"

die() { echo "swarm: $*" >&2; exit 1; }
log() { printf '%s ' "$1" >> "${C_LOG}"; }
main_red() { :; }
binary_run() { return 1; }
report_start() { REPORT_END=9999999999.000; }
report_cache_on() { :; }
report_cleanup() { :; }
report_read() { shift; "$@"; }
next_reads() { :; }
herdr() { :; }
next_step() { log step; printf '%s\n' "${C_STEP}"; RELEASE_HELD="${C_HELD}"; }
next_queued() { log queued; printf '%s' "${C_QUEUED}"; }
running_conductors() { log running; printf '%s' "${C_RUNNING}"; }
conduct_ready() { log conduct; printf '%s' "${C_STARTED}"; return "${C_RC}"; }
report_skipped() { log skipped; printf '%s' "${C_SKIPPED}"; }
lead_hold_lines() { log holds; [[ -z "${C_HOLDS}" ]] || printf '%s\n' "${C_HOLDS}"; }
idle_lines() { log idle; printf '%s' "$1" > "${C_IDLE_ARG}"; printf '%s' "${C_IDLE}"; }
lead_bottleneck() { log bottleneck; printf '%s\t%s' "$1" "$2" > "${C_BOTTLENECK_ARG}"; printf '%s' "${C_BOTTLENECK}"; }
git() { [[ -n "${C_ORIGIN}" ]] || return 2; printf '%s\n' "${C_ORIGIN}"; }
kept_read() { [[ "${C_KEPT}" != - ]] || return 1; printf '%s' "${C_KEPT}"; }
board() { [[ "$1" == stories ]] || return 0; [[ -z "${C_PRS}" ]] || printf '%s\n' "${C_PRS}"; }
# fm <file> prs — board's stub lists each prs: value as a file, so it is its own value.
fm() { printf '%s\n' "$1"; }

# q <text> — <text> Go-quoted without its quotes.
q() {
  local v="$1"
  v="${v//\\/\\\\}"; v="${v//\"/\\\"}"; v="${v//$'\t'/\\t}"; v="${v//$'\n'/\\n}"; v="${v//$'\r'/\\r}"
  printf '%s' "${v}"
}

# row <field>... — one row of Go-quoted fields.
row() {
  local f sep=""
  for f in "$@"; do printf '%s%s' "${sep}" "$(q "${f}")"; sep=$'\t'; done
  printf '\n'
}

# file_or_none <path> — the file's text, or - with none.
file_or_none() { if [[ -f "$1" ]]; then cat "$1"; printf x; else printf -- '-x'; fi; }

# report <case> <herdr> <step> <held> <queued> <running> <started> <rc> <unlisted> <skipped> <holds>
# <idle> <bottleneck> — next_report on those inputs, as a report row.
report() {
  local name="$1" got calls closed=0
  HERDR_ENV="$2"; C_STEP="$3"; C_HELD="$4"; C_QUEUED="$5"; C_RUNNING="$6"; C_STARTED="$7"; C_RC="$8"
  C_UNLISTED="$9"; C_SKIPPED="${10}"; C_HOLDS="${11}"; C_IDLE="${12}"; C_BOTTLENECK="${13}"
  C_LOG="${tmp}/log"; C_IDLE_ARG="${tmp}/idle-arg"; C_BOTTLENECK_ARG="${tmp}/bottleneck-arg"
  : > "${C_LOG}"; : > "${C_IDLE_ARG}"; : > "${C_BOTTLENECK_ARG}"
  unlisted_prs() { log unlisted; printf '%s' "${C_UNLISTED}"; }
  next_seen() { :; }
  got="$( (next_report); printf x)"; got="${got%x}"
  calls="$(cat "${C_LOG}")"
  (next_report) >&- 2>/dev/null || closed=$?
  row report "${name}" "$2" "$3" "$4" "$5" "$6" "$7" "$8" "$9" "${10}" "${11}" "${12}" "${13}" \
    "${got}" "${calls% }" "$(cat "${C_IDLE_ARG}")" "$(cat "${C_BOTTLENECK_ARG}")" "${closed}"
}

# seen <case> <herdr> <noagent> <checked> <now> <before> — next_seen on those inputs, as a seen row.
seen() {
  local dir="${tmp}/seen-$1" after files
  LEAD_DIR="${dir}/lead"; NEXT_SEEN="${LEAD_DIR}/next-seen"
  if [[ "$6" != - ]]; then mkdir -p "${LEAD_DIR}"; printf '%s' "$6" > "${NEXT_SEEN}"; fi
  HERDR_ENV="$2"; NEXT_NO_AGENT="$3"; NO_AGENT_CHECKED="$4"; NO_AGENT_NOW="$5"
  eval "$(cut board.sh next_seen)"
  next_seen
  after="$(file_or_none "${NEXT_SEEN}")"
  files="$(cd "${LEAD_DIR}" 2>/dev/null && find . -mindepth 1 -maxdepth 1 | sed 's|^\./||' | sort | tr '\n' ' ')" || files=""
  row seen "$1" "$2" "$3" "$4" "$5" "$6" "${after%x}" "${files% }"
}

# unlisted <case> <origin> <kept> <ghout> <ghrc> <cut> <prs> — unlisted_prs on those inputs, as an
# unlisted row.
unlisted() {
  local got args
  C_ORIGIN="$2"; C_KEPT="$3"; C_PRS="$7"
  export GH_OUT="$4" GH_RC="$5" GH_ARGS="${tmp}/gh-args"
  rm -f "${GH_ARGS}"
  PROJECT_DIR="${tmp}"; REPORT_SECONDS=30; REPORT_CACHE_RUN=()
  if [[ "$6" == 1 ]]; then REPORT_END=1.000; else REPORT_END=9999999999.000; fi
  eval "${unlisted_real}"
  got="$(unlisted_prs; printf x)"; got="${got%x}"
  args=""; [[ ! -f "${GH_ARGS}" ]] || args="$(cat "${GH_ARGS}")"
  row unlisted "$1" "$2" "$3" "$4" "$5" "$6" "$7" "${got}" "${args}"
}

# lines <case> <step> <held> <holds> — next_lines on those inputs, as a lines row.
lines() {
  local got
  C_STEP="$2"; C_HELD="$3"; C_HOLDS="$4"; C_LOG="${tmp}/log"
  got="$(next_lines; printf x)"; got="${got%x}"
  row lines "$1" "$2" "$3" "$4" "${got}"
}

wait_step=$'wait conduct-a\nthe conductor conduct-a is still working (it has not written its report)'
also=$'also: lead lead-a blocks s1 s2'
noagent_step=$'no-agent s1\ns1 has started and no agent works on it; run its exit: swarm.sh tell s1 resume <file>'
plan_step=$'plan-epic e2\nthe active epic e2 has no stories yet, and the conductor conduct-a is still working: start swarm.sh wait --until-report conduct-a in the background, then plan e2'
gate_step=$'gate\nonly you can move the board now:\n  lead story lead-a: its steps\n  PR awaiting your merge: https://github.com/o/r/pull/3'
release_step=$'release v1.2.0\norigin/main has 3 commit(s) since v1.1.0 that change files outside the board'
done_step=$'done\nnothing is open; start the next epic with /epic <title>'
queued=$'queued: https://github.com/o/r/pull/7 is green and waits for a review agent (conduct-a)\nqueued: https://github.com/o/r/pull/8 is green and waits for a review agent (conduct-a)'
started=$'started: conduct-b (ready work in the active epic b)'
held=$'release-held: stage v1.3.0 waits on epic e3'
holds=$'lead-hold: s4 (waiting on the user), exit: swarm.sh hold --release s4'
unl=$'unlisted: not checked: open PRs of yours that no story or epic lists (gh pr list failed, exit 4)'
skipped='skipped (over 30 s): gh pr list, herdr agent list'
idle=$'idle: s5 is blocked on s6, which shares no touches part with it, exit: set it ready\nidle: epic e4 has no plan running, exit: /swarm-dev:plan-epic e4'
bneck='lead-bottleneck: the lead has worked 40 min with an agent idle'

{
  # report <case> <herdr> <step> <held> <queued> <running> <started> <rc> <unlisted> <skipped> <holds> <idle> <bottleneck>
  report wait-started-queued 1 "${wait_step}" "" "${queued}" conduct-a "${started}" 0 "" "" "" "" ""
  report wait-third-line 1 "${wait_step}"$'\n'"${also}" "" "${queued}" conduct-a "${started}" 0 "" "" "" "" ""
  report wait-start-fails 1 "${wait_step}" "" "${queued}" conduct-a "${started}" 3 "" "" "" "" ""
  report wait-start-fails-silent 1 "${wait_step}" "" "" conduct-a "" 1 "" "" "" "" ""
  report wait-started-only 1 "${wait_step}" "" "" conduct-a "${started}" 0 "" "" "" "" ""
  report wait-queued-only 1 "${wait_step}"$'\n'"${also}" "" "${queued}" conduct-a "" 0 "" "" "" "" ""
  report noagent-conductor 1 "${noagent_step}" "" "${queued}" conduct-a "${started}" 0 "" "" "" "" ""
  report noagent-no-conductor 1 "${noagent_step}" "" "" "" "${started}" 0 "" "" "" "" ""
  report noagent-outside-herdr 0 "${noagent_step}" "" "" conduct-a "${started}" 0 "" "" "" "" ""
  report plan-epic-queued 1 "${plan_step}" "" "${queued}" conduct-a "${started}" 0 "" "" "" "" ""
  report gate 1 "${gate_step}" "" "" "" "${started}" 0 "" "" "" "${idle}" ""
  report release-every-line 0 "${release_step}" "${held}" "" "" "" 0 "${unl}" "${skipped}" "${holds}" "${idle}" "${bneck}"
  report bottleneck-alone 0 "${done_step}" "" "" "" "" 0 "" "" "" "" "${bneck}"
  report trailing-newlines 1 "${wait_step}" "" "${queued}"$'\n\n' conduct-a "${started}"$'\n' 0 "${unl}"$'\n' "${skipped}"$'\n' "${holds}"$'\n' "${idle}"$'\n\n' ""
  report done-idle 0 "${done_step}" "" "" "" "" 0 "" "" "" "${idle}" ""

  l0='no-agent: s0, exit: swarm.sh tell s0 resume <file>'
  l1='no-agent: s1, exit: swarm.sh tell s1 resume <file>'
  l2='no-agent: s2, exit: swarm.sh tell s2 resume <file>'
  # seen <case> <herdr> <noagent> <checked> <now> <before>
  seen outside-herdr 0 "${l1}" 1 "${l1}" -
  seen named-no-folder 1 "${l1}" 1 "${l1}"$'\n'"${l2}" -
  seen read-drops-gone 1 "" 1 "${l1}"$'\nother\n'"${l2}" "${l0}"$'\n'"${l1}"$'\nother\n'
  seen read-drops-all 1 "" 1 "" "${l0}"$'\n'
  seen no-read-keeps 1 "${l2}" "" "" "${l0}"$'\n'
  seen nothing-named 1 "" "" "${l1}" "${l0}"$'\n'
  seen read-no-file 1 "" 1 "${l1}" -
  seen outside-herdr-read 0 "" 1 "" "${l0}"$'\n'
  seen keeps-twins 1 "${l2}" 1 "${l1}" "${l1}"$'\n'"${l1}"$'\n'
  seen named-again 1 "${l1}" 1 "${l1}" "${l1}"$'\n'

  origin=https://github.com/o/r.git
  prs=$'https://github.com/o/r/pull/1 https://github.com/o/r/pull/9\nhttps://github.com/o/r/pull/10'
  mixed='[{"url":"https://github.com/o/r/pull/1","headRefName":"feat/x"},{"url":"https://github.com/o/r/pull/2","headRefName":"fix/y"},{"url":"https://github.com/o/r/pull/3","headRefName":"story/z"},{"url":"https://github.com/o/r/pull/4","headRefName":"board/scope-e"},{"url":"https://github.com/o/r/pull/5","headRefName":"release/v1.2.0"},{"url":"https://github.com/o/r/pull/6","headRefName":"release/x"}]'
  # unlisted <case> <origin> <kept> <ghout> <ghrc> <cut> <prs>
  unlisted listed-and-unlisted "${origin}" - "${mixed}" 0 0 "${prs}"
  unlisted gh-fails "${origin}" - "" 4 0 "${prs}"
  unlisted cut "${origin}" - "${mixed}" 0 1 "${prs}"
  unlisted kept-past-cut "${origin}" '[{"url":"https://github.com/o/r/pull/11","headRefName":"x"}]' "" 9 1 "${prs}"
  unlisted not-a-list "${origin}" - '{"url":"https://github.com/o/r/pull/2","headRefName":"x"}' 0 0 "${prs}"
  unlisted null "${origin}" - null 0 0 "${prs}"
  unlisted not-json "${origin}" - 'not json' 0 0 "${prs}"
  unlisted empty-answer "${origin}" - '' 0 0 "${prs}"
  unlisted empty-list "${origin}" - '[]' 0 0 "${prs}"
  unlisted url-with-space "${origin}" - '[{"url":"https://github.com/o/r/pull/2 x","headRefName":"fix/y"}]' 0 0 "${prs}"
  unlisted url-other-host "${origin}" - '[{"url":"https://example.com/o/r/pull/2","headRefName":"fix/y"}]' 0 0 "${prs}"
  unlisted url-newline "${origin}" - '[{"url":"https://github.com/o/r/pull/2\n","headRefName":"fix/y"}]' 0 0 "${prs}"
  unlisted head-with-space "${origin}" - '[{"url":"https://github.com/o/r/pull/2","headRefName":"fix y"}]' 0 0 "${prs}"
  unlisted head-with-tab "${origin}" - '[{"url":"https://github.com/o/r/pull/2","headRefName":"fix\ty"}]' 0 0 "${prs}"
  unlisted head-with-nbsp "${origin}" - '[{"url":"https://github.com/o/r/pull/2","headRefName":"fix\u00a0y"}]' 0 0 "${prs}"
  unlisted head-empty "${origin}" - '[{"url":"https://github.com/o/r/pull/2","headRefName":""}]' 0 0 "${prs}"
  unlisted head-missing "${origin}" - '[{"url":"https://github.com/o/r/pull/2"}]' 0 0 "${prs}"
  unlisted head-not-text "${origin}" - '[{"url":"https://github.com/o/r/pull/2","headRefName":7}]' 0 0 "${prs}"
  unlisted pr-not-object "${origin}" - '["https://github.com/o/r/pull/2"]' 0 0 "${prs}"
  unlisted bad-pr-after-good "${origin}" - '[{"url":"https://github.com/o/r/pull/2","headRefName":"fix/y"},{"url":"x","headRefName":"y"}]' 0 0 "${prs}"
  unlisted unicode-head "${origin}" - '[{"url":"https://github.com/o/r/pull/12","headRefName":"fix/caf\u00e9"}]' 0 0 "${prs}"
  unlisted only-own-heads "${origin}" - '[{"url":"https://github.com/o/r/pull/3","headRefName":"story/z"}]' 0 0 "${prs}"
  unlisted no-board "${origin}" - '[{"url":"https://github.com/o/r/pull/1","headRefName":"feat/x"}]' 0 0 ""
  unlisted no-origin "" - "${mixed}" 0 0 "${prs}"

  # lines <case> <step> <held> <holds>
  lines step-held-holds "${release_step}" "${held}" "${holds}"
  lines step-alone "${wait_step}"$'\n'"${also}" "" ""
} > "${out}"
