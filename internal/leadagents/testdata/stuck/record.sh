# shellcheck shell=bash
# record.sh — rewrites expected.tsv from bin/lib/lifecycle.sh, the bash that stuck.go and queue.go
# replace. Run it from anywhere, with no argument:
# `/bin/bash internal/leadagents/testdata/stuck/record.sh`. Since _lead-queue runs the Go, lead_queue is
# that entry's one-line wrapper and stuck_lines is gone, so run it on a checkout from before those
# switches, such as 2e40532f.
#
# It cuts stuck_lines, stuck_seen and lead_queue out of lifecycle.sh and runs them as they are. Each
# folder here whose name starts with stuck- or queue- is one case: a project root with swarm/ (renamed
# .swarm/ in the copy each case runs in, since git ignores every .swarm folder), board/ for a queue
# case, rows (story_pr_rows' lines) for a stuck case, and a file stub that answers the other reads.
# Every read is a stub here that answers from that file and logs its call. The stub's lines:
#   now <epoch>                 date +%s
#   minutes <n>                 STUCK_MINUTES (60 when none)
#   agents-ok 1                 LEAD_AGENTS_OK
#   name <slug> <name>          no_agent_name's name for <slug> (the slug when none)
#   pane_id <name> <pane>       list_field <name> pane_id
#   agent_status <name> <st>    list_field <name> agent_status
#   state <name> <st>           session_state <name> <claude> (unknown when none)
#   claude <text>               claude agents --json's output; claude-fail 1 makes it fail
#   bg <name> 1                 bg_running <name> succeeds
#   test-run <pane> 1           stuck_test_run <pane> succeeds
#   pass <slug> <head>          review_pass <slug> <head> succeeds
#   holds <text>                a line of protected_holds' output; holds-fail <n> fails its first n reads with
#                               holds-rc's status (1 when none), saying so on stderr
#   heldfor-fail <slug> <rc>    get_fm <slug's story> held_for fails with <rc>
#   escalated <slug> 1          is_escalated succeeds for <slug>
#   idle-fail 1                 idle_warned warns on stderr and fails
#   out <producer> <line>       a line the producer prints, in order
#   rc <producer> <n>           the producer returns <n>; die <producer> <n> exits <n>, as die does
#   stuck-prs <url>...          the PR URLs the stuck_lines stub leaves in STUCK_PRS
# A queue case's producers are review (_review-lines), idle, noagent, stop, review-idle, plans, stuck,
# prs, queue-dropped, restack, main-red, reported, sign and unpushed.
#
# Each row is <function> TAB <case> TAB <status> TAB <stdout> TAB <stderr> TAB <calls> TAB <pr-heads
# after> TAB <STUCK_PRS>, the last five Go-quoted without their quotes (\\ \" \t \n \r), as
# strconv.Unquote reads them. <calls> is the call log's lines, sorted. <pr-heads after> is the file's
# text, or - when there is none. stuck_test.go reads the rows, so it needs no bash.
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
trap 'rm -rf "${tmp}"' EXIT
out="${here}/expected.tsv"

# cut_fn <file> <function> — the function's definition from <file>, its first line to the first `}` alone
# on a line.
cut_fn() { sed -n "/^$2() {/,/^}\$/p" "${root}/$1"; }

for f in stuck_lines stuck_seen lead_queue; do
  eval "$(cut_fn bin/lib/lifecycle.sh "${f}")"
done
eval "$(grep -E '^STUCK_READ_WAIT=' "${root}/bin/lib/lifecycle.sh")"
eval "$(grep -E '^EVENT_SEP=' "${root}/bin/lib/agents.sh")"

log() { echo "$*" >> "${CALLS}"; }
rel() { printf '%s' "${1#"${CASE_ROOT}/"}"; }
# stub_value <key> <arg> — the rest of stub's first `<key> <arg> ...` line.
stub_value() { awk -v k="$1" -v a="$2" '$1 == k && $2 == a { sub(/^[^ ]+ [^ ]+ ?/, ""); print; exit }' "${CASE_ROOT}/stub"; }
# stub_rest <key> — the rest of stub's first `<key> ...` line.
stub_rest() { awk -v k="$1" '$1 == k { sub(/^[^ ]+ ?/, ""); print; exit }' "${CASE_ROOT}/stub"; }
# stub_has <key> — true when stub has a <key> line.
stub_has() { awk -v k="$1" '$1 == k { f = 1 } END { exit !f }' "${CASE_ROOT}/stub"; }

# The stuck_lines reads.
date() { stub_rest now; }
story_pr_rows() { log rows; cat "${CASE_ROOT}/rows" 2>/dev/null || true; }
review_pass() { log "pass $1 $2"; [[ "$(stub_value pass "$1")" == "$2" ]]; }
lead_agents() { log lead_agents; }
no_agent_name() { local v; log "name $2"; v="$(stub_value name "$2")"; printf -v "$1" '%s' "${v:-$2}"; }
list_field() { log "field $1 $2"; stub_value "$2" "$1"; }
within() { log "within $1 $2"; shift; "$@"; }
claude() { log "claude $*"; ! stub_has claude-fail || return 1; stub_rest claude; }
session_state() { local v; log "state $1 $2"; v="$(stub_value state "$1")"; echo "${v:-unknown}"; }
bg_running() { log "bg $1"; [[ -n "$(stub_value bg "$1")" ]]; }
stuck_test_run() { log "test-run $1 ${STUCK_READ_WAIT}"; [[ -n "$(stub_value test-run "$1")" ]]; }

# The lead_queue reads.
protected_holds() {
  local n fails rc
  log holds
  n="$(cat "${CASE_ROOT}/holds.n" 2>/dev/null || echo 0)"; echo $(( n + 1 )) > "${CASE_ROOT}/holds.n"
  fails="$(stub_rest holds-fail)"
  if (( n < ${fails:-0} )); then
    echo "protected_holds: cannot read the holds" >&2
    rc="$(stub_rest holds-rc)"; return "${rc:-1}"
  fi
  awk '$1 == "holds" { sub(/^holds /, ""); print }' "${CASE_ROOT}/stub"
}
board() { log "board $1"; ls "${BOARD}/stories"/*.md 2>/dev/null || true; }
get_fm() {
  local s="${1##*/}" rc
  log "get_fm $(rel "$1") $2"
  rc="$(stub_value heldfor-fail "${s%.md}")"
  [[ -z "${rc}" ]] || return "${rc}"
  sed -n "s/^$2: *//p" "$1" | head -1
}
is_escalated() { local s="${1##*/}"; log "escalated $(rel "$1")"; [[ -n "$(stub_value escalated "${s%.md}")" ]]; }
# produce <producer> — the producer's out lines, then its rc or die.
produce() {
  local rc
  awk -v p="$1" '$1 == "out" && $2 == p { sub(/^out [^ ]+ /, ""); print }' "${CASE_ROOT}/stub"
  rc="$(stub_value die "$1")"; [[ -z "${rc}" ]] || exit "${rc}"
  rc="$(stub_value rc "$1")"; return "${rc:-0}"
}
binary_run() { [[ "$1" == _review-lines ]] || return 99; log "review $(tr '\n' '|')"; produce review; }
idle_warned() {
  log "idle $*"
  if stub_has idle-fail; then echo "warning: the idle check failed (touches_rows.py --idle); $1" >&2; return 1; fi
  produce idle
}
no_agent_lines() { log "noagent $*"; produce noagent; }
stop_lines() { log stop; produce stop; }
review_idle_lines() { log review-idle; produce review-idle; }
plan_lines() { log plans; produce plans; }
pr_lines() { log "prs${STUCK_PRS}"; produce prs; }
queue_dropped_lines() { log queue-dropped; produce queue-dropped; }
restack_lines() { log restack; produce restack; }
main_red_lines() { log main-red; produce main-red; }
reported_lines() { log reported; produce reported; }
sign_blocked_lines() { log sign; produce sign; }
unpushed_lines() { log unpushed; produce unpushed; }
# The queue's stuck_lines: its out lines, with STUCK_PRS from stub_prs.
queue_stuck() {
  local u
  log stuck
  STUCK_PRS=""; u="$(stub_rest stuck-prs)"
  [[ -z "${u}" ]] || STUCK_PRS=" ${u}"
  produce stuck
}

# q <text> — <text> Go-quoted without its quotes.
q() {
  local v="$1"
  v="${v//\\/\\\\}"; v="${v//\"/\\\"}"; v="${v//$'\t'/\\t}"; v="${v//$'\n'/\\n}"; v="${v//$'\r'/\\r}"
  printf '%s' "${v}"
}

# run_case <function> <case> — the function over a copy of the case, as one row.
run_case() {
  local fn="$1" name="$2" rc=0 heads=- prs got err calls
  export CASE_ROOT="${tmp}/${name}" CALLS="${tmp}/${name}.calls"
  cp -R "${here}/${name}" "${CASE_ROOT}"
  [[ ! -d "${CASE_ROOT}/swarm" ]] || mv "${CASE_ROOT}/swarm" "${CASE_ROOT}/.swarm"
  : > "${CALLS}"
  BOARD="${CASE_ROOT}/board"; EVENTS_LOG="${CASE_ROOT}/.swarm/events.tsv"
  LEAD_DIR="${CASE_ROOT}/.swarm/lead"; LEAD_SEEN="${LEAD_DIR}/seen"; LEAD_PRS="${LEAD_DIR}/prs"
  LEAD_PR_HEADS="${LEAD_DIR}/pr-heads"
  STUCK_MINUTES="$(awk '$1 == "minutes" { print $2; exit }' "${CASE_ROOT}/stub")"; STUCK_MINUTES="${STUCK_MINUTES:-60}"
  STUCK_PRS=""
  LEAD_AGENTS=""; LEAD_AGENTS_READ=1
  LEAD_AGENTS_OK="$(awk '$1 == "agents-ok" { print 1; exit }' "${CASE_ROOT}/stub")"
  if [[ "${fn}" == lead_queue ]]; then
    # The queue's stuck_lines is a stub, in the subshell alone, so the stuck- cases run the real one.
    # shellcheck disable=SC2329 # lead_queue calls it
    ( stuck_lines() { queue_stuck; }; lead_queue > "${tmp}/out" 2> "${tmp}/err" ) || rc=$?
  else
    ( stuck_lines > "${tmp}/out" 2> "${tmp}/err"; printf '%s' "${STUCK_PRS}" > "${tmp}/prs" ) || rc=$?
  fi
  got="$(cat "${tmp}/out"; printf x)"; got="${got%x}"
  err="$(cat "${tmp}/err"; printf x)"; err="${err%x}"
  prs="$(cat "${tmp}/prs" 2>/dev/null || true)"; rm -f "${tmp}/prs"
  [[ ! -f "${LEAD_PR_HEADS}" ]] || { heads="$(cat "${LEAD_PR_HEADS}"; printf x)"; heads="${heads%x}"; }
  calls="$(LC_ALL=C sort "${CALLS}")"
  printf '%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\n' "${fn}" "${name}" "${rc}" "$(q "${got}")" "$(q "${err}")" \
    "$(q "${calls}")" "$(q "${heads}")" "$(q "${prs}")"
}

{
  for d in "${here}"/*/; do
    name="$(basename "${d}")"
    case "${name}" in
      stuck-*) run_case stuck_lines "${name}" ;;
      queue-*) run_case lead_queue "${name}" ;;
    esac
  done
} > "${out}"
