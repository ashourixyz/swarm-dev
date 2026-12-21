#!/usr/bin/env bash
# record.sh — records bash's mark_review (bin/lib/board.sh) over each case in cases.json and prints the
# cases with what bash did as JSON, which mark_test.go reads from mark.json:
#
#   bash internal/review/testdata/mark/record.sh > internal/review/testdata/mark/mark.json
#
# Each case runs mark_review itself, sourced from this checkout's bin/lib/board.sh, in a subshell under
# set -euo pipefail as main runs it. Every function mark_review reaches outside its own rules (item_file,
# review_heads, binary_run's _review-threads and _review-held, open_parents, state_set, review_round,
# money_walk, record_event, event_fields, decline_only_round, fm, costs_money, review_note,
# no_agent_granted, handed_review) is a stub that logs its call, one line of tab-separated words, and
# answers as the case says. die is swarm.sh's, without its die file. The case's project is a temp folder,
# named /p in what is recorded. bash's own `${1:?slug}` line is recorded as a die's, `swarm: 1: slug`.
set -euo pipefail
here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
root="${here%/internal/review/testdata/mark}"
cases="${here}/cases.json"
tmp="$(mktemp -d)"
trap 'rm -rf "${tmp}"' EXIT

run_case() {
  local c="$1"
  set -euo pipefail
  PROJECT_DIR="${tmp}/p"; BOARD="${PROJECT_DIR}/docs"
  # shellcheck source=bin/lib/board.sh
  source "${root}/bin/lib/board.sh"
  die() { echo "swarm: $*" >&2; exit 1; }
  q() { jq -r "$1 // empty" <<< "${c}"; }
  log() { local IFS=$'\t'; printf '%s\n' "$*" >> "${tmp}/calls"; }
  CFG_merge="$(q .merge)"
  item_file() {
    log item_file "$1"
    [[ -z "$(q .item_die)" ]] || { echo "swarm: $(q .item_die)" >&2; return 1; }
    if [[ "$(q .kind)" == epic ]]; then echo "${BOARD}/epics/$1.md"; else echo "${BOARD}/stories/$1.md"; fi
  }
  review_heads() {
    log review_heads "$@"
    [[ -z "$(q .heads_die)" ]] || die "$(q .heads_die)"
    REVIEW_NAMED="$(jq -r '.heads_named // [] | join(" ")' <<< "${c}")"
    REVIEW_ACCEPTED="$(jq -r '.heads_accepted // [] | .[] | "\(.url) \(.head) \(.base) \(.merges)"' <<< "${c}")"
    [[ -z "${REVIEW_ACCEPTED}" ]] || REVIEW_ACCEPTED+=$'\n'
  }
  # The two binary entries mark_review runs, answering as cmd/swarm's _review-threads and _review-held do.
  binary_run() {
    local t f
    case "$1" in
      _review-threads)
        log threads "$2"
        t="$(jq -c --arg u "$2" '.threads[$u] // empty' <<< "${c}")"
        [[ -n "${t}" ]] || { echo "no open review-bot thread on $2"; return 0; }
        f="$(jq -r '.fail // empty' <<< "${t}")"
        [[ -z "${f}" ]] || { echo "could not read the review threads of $2: ${f}"; return 2; }
        jq -r '.open[] | "open review-bot thread: \(.path)\(if .line > 0 then ":\(.line)" else "" end): \(.said) (\(.opener), thread \(.id))"' <<< "${t}"
        return 1 ;;
      _review-held)
        if [[ "$2" == --drop ]]; then log unhold "$3"; f="$(q .drop_fail)"; else log hold "${@:2}"; f="$(q .hold_fail)"; fi
        [[ -z "${f}" ]] || { echo "swarm: ${f}" >&2; return 1; } ;;
      *) echo "record.sh: unexpected binary_run $*" >&2; return 99 ;;
    esac
  }
  open_parents() { log open_parents "$1"; [[ "$(q .parents_fail)" != true ]] || return 1; q .parents; }
  state_set() { log state_set "$@"; [[ -z "$(q .state_fail)" ]] || { echo "swarm: $(q .state_fail)" >&2; exit 1; }; }
  review_round() { log review_round "$1"; q .round; }
  money_walk() { log money_walk "$@"; q .money; }
  record_event() { log record_event "$@"; }
  event_fields() { log event_fields "$@"; }
  decline_only_round() { log decline_only_round "$@"; [[ "$(q .decline_fail)" != true ]] || return 1; q .decline; }
  fm() { log fm "$@"; q .epic; }
  costs_money() { log costs_money "$1"; [[ "$(q .costs)" == true ]]; }
  review_note() { log review_note "$@"; }
  no_agent_granted() { log no_agent_granted "$1"; [[ "$(q .granted)" == true ]]; }
  handed_review() { log handed_review "$1"; }
  [[ "$(q .held_file)" != true ]] || { mkdir -p "${PROJECT_DIR}/.swarm/review-held"; : > "${PROJECT_DIR}/.swarm/review-held/a"; }
  local args=()
  while IFS= read -r a; do args+=("${a}"); done < <(jq -r '.args[]' <<< "${c}")
  mark_review ${args[@]+"${args[@]}"}
}

n="$(jq length "${cases}")"
for ((i = 0; i < n; i++)); do
  rm -rf "${tmp}/p" "${tmp}/calls"; : > "${tmp}/calls"
  c="$(jq -c ".[${i}]" "${cases}")"
  # Run as a command of its own, never under || or if, where bash would ignore set -e inside it.
  set +e; ( run_case "${c}" ) > "${tmp}/out" 2> "${tmp}/err"; rc=$?; set -e
  norm() { sed -e "s#${tmp}/p#/p#g" -E -e 's/^.*: line [0-9]+: /swarm: /' "$1"; }
  jq -n --argjson c "${c}" --argjson rc "${rc}" --arg out "$(norm "${tmp}/out"; echo .)" \
    --arg err "$(norm "${tmp}/err"; echo .)" --arg calls "$(norm "${tmp}/calls")" \
    '$c + {want: {rc: $rc, stdout: ($out | rtrimstr(".")), stderr: ($err | rtrimstr(".")),
      calls: ($calls | split("\n") | map(select(. != "")))}}'
done | jq -s .
