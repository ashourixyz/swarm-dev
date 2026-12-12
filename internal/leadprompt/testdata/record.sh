# shellcheck shell=bash
# record.sh — rewrites expected.tsv from bin/lib/lifecycle.sh, the bash that prompt.go replaces. Run it
# from anywhere, with no argument: `/bin/bash internal/leadprompt/testdata/record.sh`.
#
# It cuts prompt_lines, prompt_seen, bedrock_on, manual_mark and STUCK_RECHECK out of lifecycle.sh and
# runs them as they are. Each folder here is one case: a project root with swarm/ (renamed .swarm/ in
# the copy each case runs in, since git ignores every .swarm folder) holding lead/ (stuck, seen,
# manual/, reads/) and agents.tsv, and a file stub that answers the other reads. Every other read is a
# stub here that answers from that file and logs its call. The stub's lines:
#   now <epoch>                 date +%s
#   minutes <n>                 question_minutes (60 when none)
#   agents-fail 1               LEAD_AGENTS_OK unset: the poll could not read herdr's list
#   upgrade 1                   an upgrade holds UPGRADE_PID
#   bedrock 1                   CLAUDE_CODE_USE_BEDROCK=1
#   deadline past               LEAD_READ_DEADLINE has passed (none set when no such line)
#   backlog <name>              conductor_name backlog (conduct-backlog-x when none)
#   row <name> <pane> <key>     a candidate _stuck-rows gives, in order; rows-fail 1 makes it fail
#   ps-fail 1                   poll_ps fails
#   busy <name> 1               resend_busy <name> [backlog] succeeds
#   wait <name> 1               resend_busy <name> "" wait succeeds
#   read <pane> <text>          herdr agent read <pane>'s text; read-fail <pane> 1 makes it fail
#   kind <text> <kind>          _stuck-kinds' kind for a read of <text> (- when none); kinds-fail 1 fails it
#   builder <name> 1            is_builder <name> succeeds
#   slug <name> <slug>          manual_slug's story for a builder <name>
#   sleep-new <name> <0|1>      lead_sleep_exit's first field (its <new> argument when none)
#
# Each row is <case> TAB <stdout> TAB <calls> TAB <files>, the last three Go-quoted without their
# quotes (\\ \" \t \n \r), as strconv.Unquote reads them. <calls> is the call log's lines, sorted.
# <files> is every file under .swarm/lead after the run, sorted by path, each as `== <path>` on a line
# and then its text. prompt_test.go reads the rows, so it needs no bash.
#
# The recorded rows came from this script under bash 3.2 (macOS), LC_ALL=C. Run it again only to add
# a case, and read the diff. A case whose run writes to stderr stops the recording.
# The globals below are read by the functions cut from the bash.
# shellcheck disable=SC2034
set -euo pipefail
export LC_ALL=C

here="$(cd "$(dirname "$0")" && pwd)"
root="$(cd "${here}/../../.." && pwd)"
tmp="$(mktemp -d)"
trap 'rm -rf "${tmp}"' EXIT
out="${here}/expected.tsv"

# cut_fn <file> <function> — the function's definition from <file>, its first line to the first `}` alone
# on a line.
cut_fn() { sed -n "/^$2() {/,/^}\$/p" "${root}/$1"; }

for f in prompt_lines manual_mark; do
  eval "$(cut_fn bin/lib/lifecycle.sh "${f}")"
done
eval "$(grep -E '^(prompt_seen|bedrock_on)\(\) \{.*\}$' "${root}/bin/lib/lifecycle.sh")"
eval "$(grep -E '^STUCK_RECHECK=' "${root}/bin/lib/lifecycle.sh")"
CO_WRITER_ROLES="hld epic"; RESEND_HERDR_WAIT=5; CLAUDE_PROJECTS=/nonexistent

log() { echo "$*" >> "${CALLS}"; }
rel() { printf '%s' "${1#"${CASE_ROOT}/"}"; }
# stub_value <key> <arg> — the rest of stub's first `<key> <arg> ...` line.
stub_value() { awk -v k="$1" -v a="$2" '$1 == k && $2 == a { sub(/^[^ ]+ [^ ]+ ?/, ""); print; exit }' "${CASE_ROOT}/stub"; }
# stub_rest <key> — the rest of stub's first `<key> ...` line.
stub_rest() { awk -v k="$1" '$1 == k { sub(/^[^ ]+ ?/, ""); print; exit }' "${CASE_ROOT}/stub"; }
# stub_has <key> — true when stub has a <key> line.
stub_has() { awk -v k="$1" '$1 == k { f = 1 } END { exit !f }' "${CASE_ROOT}/stub"; }

date() { stub_rest now; }
own_panes() { :; }
conductor_name() { local v; v="$(stub_rest backlog)"; printf '%s' "${v:-conduct-backlog-x}"; }
upgrade_holder() { ! stub_has upgrade || echo 1; }
poll_ps() { log ps; ! stub_has ps-fail; }
binary_run() {
  local f fs=() t v
  case "$1" in
    _stuck-rows)
      log rows
      ! stub_has rows-fail || return 1
      awk '$1 == "row" { print $2 "\t" $3 "\t" $4 }' "${CASE_ROOT}/stub" ;;
    _stuck-kinds)
      shift
      for f in "$@"; do fs+=("$(rel "${f}")"); done
      log "kinds ${fs[*]}"
      ! stub_has kinds-fail || return 1
      for f in "$@"; do t="$(cat "${f}")"; v="$(stub_value kind "${t}")"; echo "${v:--}"; done ;;
    *) return 99 ;;
  esac
}
resend_busy() {
  if [[ -n "${3:-}" ]]; then log "wait $1"; [[ -n "$(stub_value wait "$1")" ]]
  else log "busy $1 ${2:-}"; [[ -n "$(stub_value busy "$1")" ]]; fi
}
within() { shift; "$@"; }
herdr() {
  [[ "$1 $2" == "agent read" ]] || return 99
  log "read $3"
  [[ -z "$(stub_value read-fail "$3")" ]] || return 1
  stub_value read "$3"
}
manual_slug() { log "slug $1"; [[ -n "$(stub_value builder "$1")" ]] || return 0; stub_value slug "$1"; }
is_builder() { [[ -n "$(stub_value builder "$1")" ]]; }
no_agent_exit() { log "exit $1"; echo "swarm.sh restart $1, or swarm.sh hold $1 <reason>"; }
lead_sleep_exit() {
  local n
  log "sleep-exit $1 $2 $(rel "$3") $4 $5 $6 $7"
  n="$(stub_value sleep-new "$1")"
  printf '%s none, wait --lead resumed it (swarm.sh tell %s resume <file>)\n' "${n:-$5}" "$1"
}

# q <text> — <text> Go-quoted without its quotes.
q() {
  local v="$1"
  v="${v//\\/\\\\}"; v="${v//\"/\\\"}"; v="${v//$'\t'/\\t}"; v="${v//$'\n'/\\n}"; v="${v//$'\r'/\\r}"
  printf '%s' "${v}"
}

# files — every file under .swarm/lead, sorted by path, each as `== <path>` and then its text.
files() {
  local f
  while IFS= read -r f; do
    printf '== %s\n' "${f#"${LEAD_DIR}/"}"
    cat "${f}"
  done < <(find "${LEAD_DIR}" -type f | LC_ALL=C sort)
}

# run_case <case> — prompt_lines over a copy of the case, as one row.
run_case() {
  local name="$1" got calls left v
  export CASE_ROOT="${tmp}/${name}" CALLS="${tmp}/${name}.calls"
  cp -R "${here}/${name}" "${CASE_ROOT}"
  [[ ! -d "${CASE_ROOT}/swarm" ]] || mv "${CASE_ROOT}/swarm" "${CASE_ROOT}/.swarm"
  mkdir -p "${CASE_ROOT}/.swarm/lead"
  : > "${CALLS}"
  LEAD_DIR="${CASE_ROOT}/.swarm/lead"; LEAD_STUCK="${LEAD_DIR}/stuck"; LEAD_SEEN="${LEAD_DIR}/seen"
  LEAD_MANUAL="${LEAD_DIR}/manual"; LEAD_READS=""; AGENTS_LOG="${CASE_ROOT}/.swarm/agents.tsv"
  UPGRADE_PID="${CASE_ROOT}/.swarm/upgrade.pid"
  if stub_has upgrade; then echo 1 > "${UPGRADE_PID}"; else rm -f "${UPGRADE_PID}"; fi
  LEAD_AGENTS=""; LEAD_AGENTS_READ=1; LEAD_AGENTS_OK=1
  ! stub_has agents-fail || LEAD_AGENTS_OK=""
  LEAD_READ_DEADLINE=""; ! stub_has deadline || LEAD_READ_DEADLINE=0
  v="$(stub_rest minutes)"; CFG_question_minutes="${v:-60}"
  CLAUDE_CODE_USE_BEDROCK=""; ! stub_has bedrock || CLAUDE_CODE_USE_BEDROCK=1
  ( prompt_lines > "${tmp}/out" 2> "${tmp}/err" )
  if [[ -s "${tmp}/err" ]]; then echo "record.sh: ${name} wrote to stderr:" >&2; cat "${tmp}/err" >&2; exit 1; fi
  got="$(cat "${tmp}/out"; printf x)"; got="${got%x}"
  calls="$(LC_ALL=C sort "${CALLS}")"
  left="$(files; printf x)"; left="${left%x}"
  printf '%s\t%s\t%s\t%s\n' "${name}" "$(q "${got}")" "$(q "${calls}")" "$(q "${left}")"
}

{
  for d in "${here}"/*/; do run_case "$(basename "${d}")"; done
} > "${out}"
