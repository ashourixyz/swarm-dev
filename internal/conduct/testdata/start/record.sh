#!/usr/bin/env bash
# record.sh <build.sh> — rewrites each <case>.want from the bash the Go in start.go replaces:
# start_conductor, read out of <build.sh>, a bin/lib/build.sh that still has it
# (`git show <commit>:bin/lib/build.sh > <file>`). Each step it calls that is not its own is a stub
# over the case's keys, as start_test.go's fakes are. The recorded files came from a0060f02's build.sh,
# under bash 3.2 (macOS).
#
# Each <case>.case is lines of <key><TAB><value>, # lines skipped, \n in a value a newline. The keys:
# arg (conduct's argument, e when there is none), epic (the epic file's front matter, none for no
# file), backlog_file (1: board/epics/backlog.md is there), stop (merge_rule_stop's line), claude
# (require_claude's refusal), env (epic_env's refusal), names (its names), free (free_agent_name's
# refusal), report (an old report's mtime, as touch -t takes it, in UTC), inbox (1: the conductor's
# five inbox files and a stale .lock folder are there), ws_err (epic_workspace's refusal), ws_herdr
# (what herdr's create said on stderr), placeholder (the new workspace's placeholder tab, t0 when
# there is none; none for a found workspace's), start (start_agent's die line) and set_err (set_fm's).
# agents and records are what start_test.go's FreeNameUnclashed reads for free: herdr's agent list and
# one tab record, <file><TAB><line>. The stub here dies with free.
#
# A <case>.want is the run's exit code, stdout, stderr, events.tsv's lines and the stubs' calls, each a
# line of <name> <content Go-quoted>, ~ for none; then each path under .swarm/ but events.tsv, state/
# and board-state/, sorted, as `dir <path>` or `file <path> <content>`; then `status <value>`, the epic's
# status: read back. The project's folder is /proj in it, and the backlog conductor's name BACKLOG.
# shellcheck disable=SC2034,SC2154
set -uo pipefail

here="$(cd "$(dirname "$0")" && pwd)"
src="${1:?usage: record.sh <build.sh>}"
tmp="$(mktemp -d)"
trap 'rm -rf "${tmp}"' EXIT

eval "$(sed -n '/^start_conductor() {/,/^}/p' "${src}")"
eval "$(grep -E '^(WORKSPACE_SEP|LEAD_AGENTS_LABEL)=' "${src}")"

die() { echo "swarm: $*" >&2; exit 1; }
call() { printf '%s\n' "$*" >> "${tmp}/calls"; }
key() { sed -n "s/^$2: *//p" "$1" 2>/dev/null | head -1; }
state_of() { echo "${BOARD_STATE_DIR}/epics/$(basename "$1" .md)"; }
fm_list() { key "$1" "$2"; }
get_fm() { if [[ -f "$(state_of "$1")" ]]; then key "$(state_of "$1")" "$2"; else key "$1" "$2"; fi; }
conductor_name() { if [[ "$1" == backlog ]]; then echo BACKLOG; else local n="conduct-$1"; echo "${n:0:32}"; fi; }
merge_rule_stop() { [[ -n "${C_stop}" ]] && echo "${C_stop}"; }
require_claude() { [[ -z "${C_claude}" ]] || die "${C_claude}"; }
epic_env() { if [[ -n "${C_env}" ]]; then echo "${C_env}"; return 1; fi; printf '%s' "${C_names}"; }
free_agent_name() { [[ -z "${C_free}" ]] || die "${C_free}"; }
conduct_brief() { printf 'brief for %s\n' "$1"; }
record_event() { printf '%s\t%s\t%s\n' "$1" "$2" "$3" >> "${tmp}/events"; }
epic_workspace() {
  call epic_workspace "$1"
  printf '%b' "${C_ws_herdr}" >&2
  if [[ -n "${C_ws_err}" ]]; then echo "${C_ws_err}"; return 1; fi
  printf 'w1\tproj%s%s\t%s\n' "${WORKSPACE_SEP}" "$1" "${C_placeholder}"
}
herdr() { call herdr "$@"; }
start_agent() {
  call start_agent "$@" "ws=${PANE_WORKSPACE:-}"
  if [[ -n "${C_start}" ]]; then echo "swarm: ${C_start}" >&2; exit 1; fi
  echo "$2 w:9 claude:opus:high"
}
conductor_inbox() { echo "${PROJECT_DIR}/.swarm/inbox/$1"; }
set_fm() {
  if [[ -n "${C_set_err}" ]]; then echo "swarm: ${C_set_err}" >&2; exit 1; fi
  mkdir -p "${BOARD_STATE_DIR}/epics"; echo "$2: $3" > "$(state_of "$1")"
}

# q — stdin Go-quoted without the quotes, ~ for nothing.
q() { perl -0777 -ne 's/\\/\\\\/g; s/"/\\"/g; s/\t/\\t/g; s/\n/\\n/g; print; $n = length; END { print "~" unless $n }'; }

# tree — each path under .swarm but events.tsv, state and board-state, as the .want lists them.
tree() {
  local p
  (cd "${PROJECT_DIR}/.swarm" && find . -mindepth 1 \( -path ./state -o -path ./board-state -o -path ./events.tsv \) -prune -o -print) \
    | sed 's#^\./##' | LC_ALL=C sort | while IFS= read -r p; do
      if [[ -d "${PROJECT_DIR}/.swarm/${p}" ]]; then echo "dir ${p}"; else echo "file ${p} $(q < "${PROJECT_DIR}/.swarm/${p}")"; fi
    done
}

run_case() {
  local c="$1" k v rc epic name i
  C_arg=e C_epic="status: active" C_backlog_file="" C_stop="" C_claude="" C_env="" C_names="" C_free="" C_report=""
  C_inbox="" C_ws_err="" C_ws_herdr="" C_placeholder=t0 C_start="" C_set_err=""
  while IFS=$'\t' read -r k v; do
    [[ -n "${k}" && "${k}" != \#* && "${k}" != agents && "${k}" != records ]] || continue
    printf -v "C_${k}" '%b' "${v}"
  done < "${c}"
  [[ "${C_placeholder}" != none ]] || C_placeholder=""
  epic="${C_arg}"; [[ "${epic}" != --backlog ]] || epic=backlog
  name="$(conductor_name "${epic}")"
  PROJECT_DIR="${tmp}/proj"; BOARD="${PROJECT_DIR}/board"; BOARD_STATE_DIR="${PROJECT_DIR}/.swarm/board-state"
  rm -rf "${PROJECT_DIR}" "${tmp}/calls" "${tmp}/events"; mkdir -p "${BOARD}/epics" "${PROJECT_DIR}/.swarm"
  : > "${tmp}/calls"; : > "${tmp}/events"
  [[ "${C_epic}" == none || "${epic}" == backlog ]] || printf -- '---\n%s\n---\n' "${C_epic}" > "${BOARD}/epics/${epic}.md"
  [[ -z "${C_backlog_file}" ]] || printf -- '---\nstatus: active\n---\n' > "${BOARD}/epics/backlog.md"
  if [[ -n "${C_report}" ]]; then echo "old report" > "${PROJECT_DIR}/.swarm/conduct-${epic}.report.md"; TZ=UTC0 touch -t "${C_report}" "${PROJECT_DIR}/.swarm/conduct-${epic}.report.md"; fi
  if [[ -n "${C_inbox}" ]]; then
    mkdir -p "${PROJECT_DIR}/.swarm/inbox/${name}.lock"
    for i in .md .reading.md .woke .later .upgrade; do echo "old ${i}" > "${PROJECT_DIR}/.swarm/inbox/${name}${i}"; done
  fi
  (set -euo pipefail; start_conductor "${C_arg}") > "${tmp}/out" 2> "${tmp}/err"; rc=$?
  {
    echo "rc ${rc}"
    echo "stdout $(q < "${tmp}/out")"
    echo "stderr $(q < "${tmp}/err")"
    echo "events $(q < "${tmp}/events")"
    echo "calls $(q < "${tmp}/calls")"
    tree
    if [[ -f "${BOARD}/epics/${epic}.md" ]]; then echo "status $(get_fm "${BOARD}/epics/${epic}.md" status | q)"; else echo "status ~"; fi
  } | sed "s#${PROJECT_DIR}#/proj#g" > "${c%.case}.want"
  echo "${c##*/}: rc ${rc}"
}

for c in "${here}"/*.case; do run_case "${c}"; done
