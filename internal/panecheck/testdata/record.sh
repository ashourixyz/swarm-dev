#!/usr/bin/env bash
# record.sh <agents.sh> — rewrites expected.tsv and quiet_expected.tsv from the bash the Go in check.go
# and quiet.go replaces: pane_check, stop_kind and pane_quiet, read out of <agents.sh>, a
# bin/lib/agents.sh that still has them (`git show <commit>:bin/lib/agents.sh > <file>`).
#
# It runs each line of steps.tsv and quiet_steps.tsv, each scene in a PANE_DIR and an events.tsv of its
# own. Stand-ins: pane_text reads the step's screen, agent_status gives its status, date +%s its now, and
# conductor_name and plugin_version fail, so no line has a version=. The lock is the real perl and find.
#
# An expected.tsv row: <scene>, stop_kind's word, pane_check's pane_kind, pane_at and pane_line, then the
# record it left, the lock folder after (there or gone) and the incidents it logged (their target and
# outcome columns, each ended by a newline), ~ for an empty field and the text Go-quoted without its
# quotes. A quiet_expected.tsv row: <case> and the state pane_quiet set, ~ when it failed.
#
# The recorded rows came from this script under bash 3.2 (macOS). Run it again only to add a step.
# Most names set here are read by the functions taken from <agents.sh>.
# shellcheck disable=SC2034,SC2154
set -uo pipefail

here="$(cd "$(dirname "$0")" && pwd)"
src="${1:?usage: record.sh <agents.sh>}"
tmp="$(mktemp -d)"
trap 'rm -rf "${tmp}"' EXIT

for f in pane_sum turn_ended; do eval "$(grep "^${f}() {" "${src}")"; done
body() { sed -n "/^$1() {/,/^}/p" "${src}"; }
# pane_check is quoted as port_locks_test.sh reads a bare name as a call that takes its lock.
for f in pane_stop stop_id "pane_check" stop_kind pane_quiet agent_fields record_incident append_event; do
  eval "$(body "${f}")"
done
eval "$(grep -E '^(record_event\(\) |EVENT_SEP=)' "${src}")"
EVENT_VERSION=""; EVENT_VERSION_READ=""
BUILDER_ROLES="code code-opus"; AGENT_NAME_MAX=32
AGENTS_LOG="${here}/agents.tsv"; BOARD="${tmp}/board"
CFG_stall_minutes=30

pane_text() { [[ "$1" == "~" ]] || cat "${here}/screens/$1.txt"; }
agent_status() { [[ "${STATUS}" == "~" ]] || echo "${STATUS}"; }
date() { if [[ "$*" == +%s ]]; then echo "${NOW}"; else command date "$@"; fi; }
conductor_name() { return 1; }
plugin_version() { return 1; }
bg_running() { [[ "${BG}" == 1 ]]; }
test_running() { [[ "${TESTING}" == 1 ]]; }

# q — stdin Go-quoted without the quotes, ~ for nothing.
q() { perl -0777 -ne 's/\\/\\\\/g; s/"/\\"/g; s/\t/\\t/g; s/\n/\\n/g; print; $n = length; END { print "~" unless $n }'; }
# none <field> — the field, empty for ~.
none() { [[ "$1" == "~" ]] || echo "$1"; }

steps() {
  local scene name screen started resumed seen seensum lock before lockdir sum kind
  while IFS=$'\t' read -r scene name screen STATUS NOW started resumed seen seensum lock; do
    [[ "${scene}" != \#* ]] || continue
    PROJECT_DIR="${tmp}/${scene}"; PANE_DIR="${PROJECT_DIR}/.swarm/panes"; EVENTS_LOG="${PROJECT_DIR}/.swarm/events.tsv"
    mkdir -p "${PROJECT_DIR}/.swarm"; touch "${EVENTS_LOG}"
    lockdir="${PANE_DIR}/${name}.lock"
    if [[ "${lock}" != "~" ]]; then
      mkdir -p "${lockdir}"
      perl -e '$t = time - $ARGV[1]; utime $t, $t, $ARGV[0]' "${lockdir}" "${lock}"
    fi
    SWARM_WAIT_STARTED="$(none "${started}")"
    pane_seen="$(none "${seen}")"; pane_sum=""
    [[ "${seensum}" == "~" ]] || pane_sum="$(pane_sum "${seensum}")"
    sum=""; [[ "${resumed}" == "~" ]] || sum="$(pane_sum "${resumed}")"
    kind="$(stop_kind "${name}" "${screen}")"
    before="$(wc -l < "${EVENTS_LOG}")"
    pane_check "${name}" "${screen}" "${sum}" 2>/dev/null
    printf '%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\n' "${scene}" "${kind:-~}" "${pane_kind:-~}" "${pane_at:-~}" \
      "$(printf '%s' "${pane_line}" | q)" "$(cat "${PANE_DIR}/${name}" 2>/dev/null | q)" \
      "$(if [[ -d "${lockdir}" ]]; then echo there; else echo gone; fi)" \
      "$(tail -n "+$((before + 1))" "${EVENTS_LOG}" | cut -f3,5 | q)"
  done < "${here}/steps.tsv"
}

quiets() {
  local name at
  while IFS=$'\t' read -r name at NOW BG TESTING; do
    [[ "${name}" != \#* ]] || continue
    pane_at="$(none "${at}")"; state=""
    pane_quiet story-a w1:p1 || state=""
    printf '%s\t%s\n' "${name}" "${state:-~}"
  done < "${here}/quiet_steps.tsv"
}

{ echo "# record.sh's rows for steps.tsv, from the bash before the port."; steps; } > "${here}/expected.tsv"
{ echo "# record.sh's rows for quiet_steps.tsv, from the bash before the port."; quiets; } > "${here}/quiet_expected.tsv"
