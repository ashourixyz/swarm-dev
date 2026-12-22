#!/usr/bin/env bash
# record.sh — records bash's red_base (merge's freeze on a red base, with red_required and gh_answer)
# from bin/lib/merge.sh at REF over each case in cases.json, and prints the cases, their defaults filled
# in, with what bash did as JSON, which redbase_test.go reads from redbase.json:
#
#   bash internal/merge/testdata/redbase/record.sh > internal/merge/testdata/redbase/redbase.json
#
# REF is d0e4787f0 by default: main before merge-refuse-red-base moved red_base into Go and deleted it,
# after merge-red-base-bash (#2099) and red-base-required-only (#2494) wrote it. merge.sh at REF is
# sourced whole, so red_base, red_required, red_refuse, gh_answer and merge_gh are its own. Every
# function they call that runs the binary is a stub: net_read logs its call (one line of tab-separated
# words) and answers with the case's head, ci or required read (gh, ci_gate base, ci_gate required);
# key_reds answers with the case's reds and live, and fails for an events.tsv that cannot be read;
# red_names_only takes each " https:..." off, and ci_data each "~", which marks where it runs. A case's
# board is a temp folder, named /p in what is recorded.
set -euo pipefail
here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
root="${here%/internal/merge/testdata/redbase}"
ref="${REF:-d0e4787f0}"
tmp="$(mktemp -d)"
trap 'rm -rf "${tmp}"' EXIT
git -C "${root}" show "${ref}:bin/lib/merge.sh" > "${tmp}/merge.sh"
# The defaults a case leaves out: a story PR on main whose base's head is D, green.
defaults='{"base": "main", "target": "s", "item": "story", "events": "none", "reds": [], "live": [], "stories": [],
  "head": {"out": "dddddddddddddddddddddddddddddddddddddddd\n"}, "ci": {}, "required": {}}'

# shellcheck disable=SC2329 # the stubs are called by the merge.sh code a case runs
run_case() {
  local c="$1" s item=""
  BOARD="${tmp}/p/docs"; EVENTS_LOG="${tmp}/p/.swarm/events.tsv"
  # shellcheck source=bin/lib/merge.sh
  source "${tmp}/merge.sh"
  q() { jq -r "$1" <<< "${c}"; }
  log() { local IFS=$'\t'; printf '%s\n' "$*" >> "${tmp}/calls"; }
  # answer <read> — the case's read: its out on stdout and err on stderr, as given, and its rc.
  answer() { jq -j ".$1.out // empty" <<< "${c}"; jq -j ".$1.err // empty" <<< "${c}" >&2; return "$(q ".$1.rc // 0")"; }
  net_read() {
    log net_read "$@"
    case "$3 ${4:-}" in
      "gh "*) answer head ;;
      "ci_gate base") answer ci ;;
      "ci_gate required") answer required ;;
      *) echo "record.sh: no answer for net_read $*" >&2; return 99 ;;
    esac
  }
  key_reds() {
    [[ "$(q .events)" != unreadable ]] || return 1
    if [[ "${2:-}" == live ]]; then q '.live[]'; else q '.reds[]'; fi
  }
  main_key() { echo "$1 $2"; }
  gate_bin() { echo /bin/swarm; }
  # shellcheck disable=SC2001 # a regex, which a bash pattern cannot say without extglob
  red_names_only() { sed 's/ https:[^;]*//g' <<< "$1"; }
  ci_data() { tr -d '~'; }
  mkdir -p "${BOARD}/stories" "${EVENTS_LOG%/*}"
  [[ "$(q .events)" == none ]] || : > "${EVENTS_LOG}"
  while read -r s; do [[ -z "${s}" ]] || : > "${BOARD}/stories/${s}.md"; done <<< "$(q '.stories[]')"
  case "$(q .item)" in
    story) item="${BOARD}/stories/$(q .target).md" ;;
    epic) item="${BOARD}/epics/$(q .target).md" ;;
  esac
  red_base o/r "$(q .base)" "$(q .target)" "${item}"
}

jq -c '.[]' "${here}/cases.json" | while IFS= read -r c; do
  c="$(jq -c --argjson d "${defaults}" '$d + .' <<< "${c}")"
  rm -rf "${tmp}/p" "${tmp}/calls"; : > "${tmp}/calls"
  rc=0
  ( set -euo pipefail; run_case "${c}" ) > "${tmp}/out" 2> "${tmp}/err" || rc=$?
  jq -n --argjson c "${c}" --argjson rc "${rc}" --rawfile out "${tmp}/out" --rawfile err "${tmp}/err" \
    --rawfile calls "${tmp}/calls" --arg tmp "${tmp}" \
    '$c + {want: {rc: $rc, stdout: ($out | split($tmp) | join("")), stderr: $err, calls: ($calls | split("\n") | .[:-1])}}'
done | jq -s .
