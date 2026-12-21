#!/usr/bin/env bash
# record.sh <build.sh> <swarm binary> — rewrites each <case>.want from the bash the Go in start.go
# replaces: review_agent, review_start_failed and stop_back, read out of <build.sh>, a bin/lib/build.sh
# that still has them (`git show <commit>:bin/lib/build.sh > <file>`). start_unclear and
# start_retryable run the binary's _start-unclear and _start-retryable, as bash's binary_run lines do.
#
# Each <case>.case is lines of <key><TAB><value>, \n in a value a newline. The keys: try (SWARM_START_TRY,
# set when the line is there), slug, pr, status, epic, review_story (1: the board has review-<slug>),
# done (the Done when items), pass (1: review_pass is true), files (what .swarm/reviews/ holds first:
# findings, stop, findings.prev, stop.prev), pane_before (agent_field before any start), pane (after
# one), listed (0: herdr agent list fails), state (read_state's), tab_pane, took and expired (1: true),
# close (ok, herdr: close_pane fails and herdr's close works, no: both fail), and start<N>, try N's
# start: <exit code>|<stderr>|<writes>, where writes is findings and stop, comma-separated (a quick agent's).
#
# A <case>.want is the run's exit code, stdout, stderr, events.tsv's lines, the stubs' calls and the
# files under .swarm/reviews/ and the brief, each a line of <name> <content Go-quoted>, ~ for none. The
# project's folder is /proj in it. The recorded files came from this script under bash 3.2 (macOS).
# shellcheck disable=SC2034,SC2154
set -uo pipefail

here="$(cd "$(dirname "$0")" && pwd)"
src="${1:?usage: record.sh <build.sh> <swarm binary>}"
bin="${2:?usage: record.sh <build.sh> <swarm binary>}"
tmp="$(mktemp -d)"
trap 'rm -rf "${tmp}"' EXIT

body() { sed -n "/^$1() {/,/^}/p" "${src}"; }
for f in review_agent review_start_failed stop_back; do eval "$(body "${f}")"; done
eval "$(grep '^STARTS_PER_REVIEW=' "${src}")"
AGENT_NAME_MAX=32

die() { echo "swarm: $*" >&2; exit 1; }
record_event() { printf '%s\t%s\t%s\n' "$1" "$2" "$3" >> "${PROJECT_DIR}/.swarm/events.tsv"; }
call() { printf '%s\n' "$*" >> "${tmp}/calls"; }
fm() { sed -n "s/^$2: *//p" "$1" | head -1; }
agent_name() { local n; n=$(printf '%s' "$1" | tr '[:upper:]' '[:lower:]' | tr -c 'a-z0-9_-' '-'); printf '%s' "${n:0:${AGENT_NAME_MAX}}"; }
story_items() { printf '%s' "${C_done}"; }
review_at_head() { REVIEW_SRC=/src; REVIEW_WT=/src-wt; REVIEW_HEAD=abc123; }
review_pass() { [[ "${C_pass}" == 1 ]]; }
name_clash() { :; }
agent_field() { if [[ -s "${tmp}/starts" ]]; then echo "${C_pane}"; else echo "${C_pane_before}"; fi; }
require_trusted() { :; }
require_claude() { :; }
free_agent_name() { :; }
base_for() { echo main; }
review_round() { echo 1; }
review_brief() { printf '\n  Review %s on %s at %s, round %s.\nmore\n' "$1" "$3" "$5" "$6"; }
start_unclear() { "${bin}" _start-unclear "$1"; }
start_retryable() { "${bin}" _start-retryable "$@"; }
read_state() { echo "${C_state}"; }
tab_pane() { call tab_pane "$@"; echo "${C_tab_pane}"; }
session_took() { call took "$1" "$3"; [[ "${C_took}" == 1 ]]; }
login_expired() { [[ "${C_expired}" == 1 ]]; }
close_pane() { call close "$1" "$2"; [[ "${C_close}" == ok ]]; }
pane_closed() { call pane-closed "$1" "$2" "$4"; }
nap() { call nap "$1"; }
herdr() {
  case "$1 $2" in
    "agent list") [[ "${C_listed}" == 1 ]] ;;
    "pane close") [[ "${C_close}" == herdr ]] ;;
    *) return 9 ;;
  esac
}
start_agent() {
  local n spec code err writes
  echo x >> "${tmp}/starts"; n="$(wc -l < "${tmp}/starts" | tr -d ' ')"
  call start "$1" "$2" "$3" "$4" "${5##*/}" "outer=${OUTER_START_RETRY:-}" "try=${SWARM_START_TRY-unset}"
  eval "spec=\"\${C_start${n}:-0||}\""
  code="${spec%%|*}"; spec="${spec#*|}"; err="${spec%|*}"; writes="${spec##*|}"
  printf '%b' "${err}" >&2
  [[ ",${writes}," != *,findings,* ]] || echo "head: NEW" > "${PROJECT_DIR}/.swarm/reviews/${C_slug}.md"
  [[ ",${writes}," != *,stop,* ]] || echo "stopped: new" > "${PROJECT_DIR}/.swarm/reviews/${C_slug}.stop.md"
  return "${code}"
}

# q — stdin Go-quoted without the quotes, ~ for nothing.
q() { perl -0777 -ne 's/\\/\\\\/g; s/"/\\"/g; s/\t/\\t/g; s/\n/\\n/g; print; $n = length; END { print "~" unless $n }'; }

run_case() {
  local c="$1" k v f rc slug
  unset SWARM_START_TRY
  C_slug=s1 C_pr=https://github.com/o/r/pull/7 C_status=ready C_epic="" C_review_story="" C_done="- (1) it works"
  C_pass="" C_files="" C_pane_before="" C_pane="" C_listed=1 C_state=none C_tab_pane="" C_took="" C_expired="" C_close=ok
  for v in $(compgen -v C_start); do unset "${v}"; done
  while IFS=$'\t' read -r k v; do
    [[ -n "${k}" && "${k}" != \#* ]] || continue
    if [[ "${k}" == try ]]; then export SWARM_START_TRY="${v}"; else printf -v "C_${k}" '%s' "${v}"; fi
  done < "${c}"
  slug="${C_slug}"
  PROJECT_DIR="${tmp}/proj"; BOARD="${PROJECT_DIR}/board"
  rm -rf "${PROJECT_DIR}" "${tmp}/calls" "${tmp}/starts"; mkdir -p "${BOARD}/stories" "${PROJECT_DIR}/.swarm/reviews"
  : > "${PROJECT_DIR}/.swarm/events.tsv"; : > "${tmp}/calls"
  { echo ---; echo "status: ${C_status}"; [[ -z "${C_epic}" ]] || echo "epic: ${C_epic}"; echo ---; } > "${BOARD}/stories/s1.md"
  [[ -z "${C_review_story}" ]] || touch "${BOARD}/stories/review-s1.md"
  for f in ${C_files//,/ }; do
    case "${f}" in
      findings) echo "head: OLD" > "${PROJECT_DIR}/.swarm/reviews/s1.md" ;;
      stop) echo "stopped: old" > "${PROJECT_DIR}/.swarm/reviews/s1.stop.md" ;;
      findings.prev) echo "head: OLDER" > "${PROJECT_DIR}/.swarm/reviews/s1.md.prev" ;;
      stop.prev) echo "stopped: older" > "${PROJECT_DIR}/.swarm/reviews/s1.stop.md.prev" ;;
    esac
  done
  (set -euo pipefail; review_agent "${slug}" "${C_pr}") > "${tmp}/out" 2> "${tmp}/err"; rc=$?
  {
    echo "rc ${rc}"
    echo "stdout $(q < "${tmp}/out")"
    echo "stderr $(q < "${tmp}/err")"
    echo "events $(q < "${PROJECT_DIR}/.swarm/events.tsv")"
    echo "calls $(q < "${tmp}/calls")"
    for f in reviews/s1.md reviews/s1.md.prev reviews/s1.stop.md reviews/s1.stop.md.prev reviews/s1.head briefs/review-s1.md; do
      echo "${f} $(cat "${PROJECT_DIR}/.swarm/${f}" 2>/dev/null | q)"
    done
  } | sed "s#${PROJECT_DIR}#/proj#g" > "${c%.case}.want"
}

for c in "${here}"/*.case; do run_case "${c}"; done
