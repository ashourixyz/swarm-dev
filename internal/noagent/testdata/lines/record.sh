# shellcheck shell=bash
# record.sh — rewrites expected.tsv from bin/lib/lifecycle.sh, the bash that lines.go replaces. Run it
# from anywhere, with no argument: `/bin/bash internal/noagent/testdata/lines/record.sh`.
#
# It cuts no_agent_lines, no_review_line and stories_fm out of lifecycle.sh, with what they run in the
# shell (pr_words, no_agent_name, agent_name, agent_kind, json) and the three folds over events.tsv,
# and runs them as they are. Each folder here whose name starts with lines- is one case: a project
# root with board/, swarm/ (renamed .swarm/ in the copy each case runs in, since git ignores every
# .swarm folder), agents.json (herdr's list) and a file stub that answers the other reads. Each of
# those reads is a stub here that answers from that file and logs its call. The stub's lines:
#   record                      run no_agent_lines record
#   agents-fail                 LEAD_AGENTS_OK is empty: herdr's list failed
#   merge <v>                   CFG_merge (human when none)
#   unreadable <path>           the copy's <path> is made unreadable first
#   upgrade <scope>             upgrade_holder succeeds with <scope> (read only while swarm/upgrade.pid is there)
#   grant <slug> 1              granted_merge names <slug>
#   theirs <slug> 1             no_agent_theirs succeeds for <slug>
#   repo-fail <repo> 1          repo_dir fails for <repo> (- for none); it prints repos/<repo> otherwise
#   built <slug> 1              build_exists succeeds for <slug>
#   pane <pane>                 a line of own_panes
#   ps <text>                   a line of ps's list; ps-fail makes ps fail
#   closed <slug> 1             step_up_closed succeeds for <slug>
#   pass <slug> <head>          review_pass <slug> <head> succeeds
#   brief <slug> <url>          review_brief_url's URL for <slug>
#   reviewpr <slug> <url>       no_review_pr's URL for <slug>
#   restarted <slug> 1          review_restart succeeds for <slug>
#   origin <dir> <url>          git -C <dir> remote get-url origin's URL
# step_up_running succeeds for <slug> when a ps line holds the word stepup-<slug>, and no_agent_busy
# when one holds busy-<slug>, so both read the list the poll took.
#
# It also writes starts and kinds, the NO_AGENT_STARTS and AGENT_KINDS it ran with, for the test to
# pass to Events and Lines, so each list keeps its one copy in the bash.
#
# Each row is <case> TAB <status> TAB <stdout> TAB <stderr> TAB <calls>, the last three Go-quoted
# without their quotes (\\ \" \t \n \r), as strconv.Unquote reads them. <calls> is the call log's
# lines in order. A path under the copy is written from the case's root. lines_test.go reads the
# rows, so it needs no bash.
#
# The recorded rows came from this script under bash 3.2 (macOS), LC_ALL=C. Run it again only to add
# a case, and read the diff.
# The globals below are read by the functions cut from the bash.
# shellcheck disable=SC2034
set -euo pipefail
export LC_ALL=C

here="$(cd "$(dirname "$0")" && pwd)"
root="$(cd "${here}/../../../.." && pwd)"
tmp="$(mktemp -d)"
trap 'chmod -R u+rwx "${tmp}"; rm -rf "${tmp}"' EXIT
out="${here}/expected.tsv"

# cut_fn <file> <function> [new name] — the function's definition from <file>, its first line to the
# first `}` alone on a line, renamed when a new name is given.
cut_fn() { sed -n "/^$2() {/,/^}\$/p" "${root}/$1" | sed "1s/^$2()/${3:-$2}()/"; }

for f in no_agent_lines no_review_line stories_fm pr_words no_agent_name; do
  eval "$(cut_fn bin/lib/lifecycle.sh "${f}")"
done
for f in no_agent_events no_review_events review_restart_try; do
  eval "$(cut_fn bin/lib/lifecycle.sh "${f}" "real_${f}")"
done
eval "$(cut_fn bin/lib/build.sh agent_kind)"
eval "$(cut_fn bin/swarm.sh agent_name)"
eval "$(grep -E '^json\(\) \{' "${root}/bin/swarm.sh")"
eval "$(grep -E '^(NO_AGENT_STARTS|PR_WORDS)=' "${root}/bin/lib/lifecycle.sh")"
eval "$(grep -E '^AGENT_KINDS=' "${root}/bin/lib/build.sh")"
eval "$(grep -E '^AGENT_NAME_MAX=' "${root}/bin/swarm.sh")"
eval "$(grep -E '^EVENT_SEP=' "${root}/bin/lib/agents.sh")"
eval "$(grep -E '^EVENT_OUTCOME_AWK=' "${root}/bin/lib/agents.sh")"

# The case's STARTS_PER_REVIEW.
STARTS_PER_REVIEW=3

log() { echo "$*" >> "${CALLS}"; }
# stub_value <key> <arg> — the rest of stub's first `<key> <arg> ...` line.
stub_value() { awk -v k="$1" -v a="$2" '$1 == k && $2 == a { sub(/^[^ ]+ [^ ]+ ?/, ""); print; exit }' "${CASE_ROOT}/stub"; }
# stub_rest <key> — the rest of stub's first `<key> ...` line.
stub_rest() { awk -v k="$1" '$1 == k { sub(/^[^ ]+ ?/, ""); print; exit }' "${CASE_ROOT}/stub"; }
# stub_has <key> — true when stub has a <key> line.
stub_has() { awk -v k="$1" '$1 == k { f = 1 } END { exit !f }' "${CASE_ROOT}/stub"; }
# ps_has <word> — true when a line of the poll's process list holds <word>.
ps_has() { awk -v w="$1" '{ for (i = 1; i <= NF; i++) if ($i == w) f = 1 } END { exit !f }' <<< "${NO_AGENT_PS}"; }

# The reads no_agent_lines and no_review_line make, each logged.
upgrade_holder() { log upgrade; stub_has upgrade || return 1; echo "$(stub_rest upgrade) pid 1, log x"; }
granted_merge() {
  local s
  log "granted $*"
  for s in "$@"; do [[ -z "$(stub_value grant "${s}")" ]] || echo "${s}"; done
}
no_agent_events() { log "events $*"; real_no_agent_events "$@"; }
no_review_events() { log "review_events $*"; real_no_review_events "$@"; }
review_restart_try() { log "restart_try $*"; real_review_restart_try "$@"; }
no_agent_theirs() { log "theirs $1 $2 $3"; [[ -n "$(stub_value theirs "$1")" ]]; }
repo_dir() { log "repo_dir $1"; [[ -z "$(stub_value repo-fail "${1:--}")" ]] || return 1; echo "repos/${1:--}"; }
build_exists() { log "build_exists $1 $2"; [[ -n "$(stub_value built "$2")" ]]; }
own_panes() { log own_panes; awk '$1 == "pane" { print $2 }' "${CASE_ROOT}/stub"; }
ps() { log "ps $*"; ! stub_has ps-fail || return 1; awk '$1 == "ps" { sub(/^ps /, ""); print }' "${CASE_ROOT}/stub"; }
step_up_closed() { log "closed $1"; [[ -n "$(stub_value closed "$1")" ]]; }
step_up_running() { log "running $1"; ps_has "stepup-$1"; }
no_agent_busy() {
  local w
  read -r -a w <<< "$3"
  log busy "$1" "$2" ${w[@]+"${w[@]}"}
  ps_has "busy-$1"
}
no_agent_exit() { log "exit $1"; echo "stub exit for $1"; }
record_event() { log "record $*"; }
review_pass() { log "pass $1 $2"; [[ "$(stub_value pass "$1")" == "$2" ]]; }
review_brief_url() { log "brief $1"; stub_value brief "$1"; }
no_review_pr() { log "reviewpr $1 $2 $3"; stub_value reviewpr "$1"; }
review_restart() { log "restart $1 $2 $3"; [[ -n "$(stub_value restarted "$1")" ]]; }
git() {
  local v
  log "git $*"
  v="$(stub_value origin "$2")"
  [[ -n "${v}" ]] || return 1
  echo "${v}"
}

# q <text> — <text> Go-quoted without its quotes.
q() {
  local v="$1"
  v="${v//\\/\\\\}"; v="${v//\"/\\\"}"; v="${v//$'\t'/\\t}"; v="${v//$'\n'/\\n}"; v="${v//$'\r'/\\r}"
  printf '%s' "${v}"
}

# run_case <case> — no_agent_lines over a copy of the case, as one row.
run_case() {
  local name="$1" rc=0 got err calls p pre args=()
  export CASE_ROOT="${tmp}/${name}" CALLS="${tmp}/${name}.calls"
  cp -R "${here}/${name}" "${CASE_ROOT}"
  [[ ! -d "${CASE_ROOT}/swarm" ]] || mv "${CASE_ROOT}/swarm" "${CASE_ROOT}/.swarm"
  while read -r p; do [[ -z "${p}" ]] || chmod 000 "${CASE_ROOT}/${p}"; done < <(awk '$1 == "unreadable" { print $2 }' "${CASE_ROOT}/stub")
  : > "${CALLS}"; pre="${CASE_ROOT}/"
  PROJECT_DIR="${CASE_ROOT}"; BOARD="${CASE_ROOT}/board"; BOARD_STATE_DIR="${CASE_ROOT}/.swarm/board-state"
  EVENTS_LOG="${CASE_ROOT}/.swarm/events.tsv"; UPGRADE_PID="${CASE_ROOT}/.swarm/upgrade.pid"
  CFG_merge="$(stub_rest merge)"; CFG_merge="${CFG_merge:-human}"
  LEAD_AGENTS="$(cat "${CASE_ROOT}/agents.json" 2>/dev/null || true)"; LEAD_AGENTS_READ=1; LEAD_AGENTS_OK=1
  ! stub_has agents-fail || LEAD_AGENTS_OK=""
  NO_AGENT_LIVE=""; NO_AGENT_PS=""
  ! stub_has record || args=(record)
  ( no_agent_lines ${args[@]+"${args[@]}"} > "${tmp}/out" 2> "${tmp}/err" ) || rc=$?
  got="$(cat "${tmp}/out"; printf x)"; got="${got%x}"
  err="$(cat "${tmp}/err"; printf x)"; err="${err%x}"; err="${err//${pre}/}"
  calls="$(cat "${CALLS}")"
  printf '%s\t%s\t%s\t%s\t%s\n' "${name}" "${rc}" "$(q "${got}")" "$(q "${err}")" "$(q "${calls}")"
}

{
  for d in "${here}"/lines-*/; do
    run_case "$(basename "${d}")"
  done
} > "${out}"
printf '%s\n' "${NO_AGENT_STARTS}" > "${here}/starts"
printf '%s\n' "${AGENT_KINDS}" > "${here}/kinds"
