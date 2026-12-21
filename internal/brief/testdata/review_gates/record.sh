#!/usr/bin/env bash
# record.sh — records what bin/lib/build.sh's review_round_line, codex_loop_gate, follow_moved and
# review_brief's gate choice print, one <case>.txt file per case beside this script, for internal/brief's
# review_gates_test.go to compare its Go with. Run it from a checkout whose build.sh still has them
# (recorded at main 6fe4206a): bash internal/brief/testdata/review_gates/record.sh
# Its cases and settings match review_gates_test.go's, name for name.
# The gate choice is review_brief's own lines (build.sh:1199-1208), copied into review_gate below, as
# review_brief does much more around them. binary_run runs the real swarm.sh in a scratch project, so the
# _review-gate texts are what the binary prints.
# shellcheck disable=SC2034 # the CFG_ settings are read by the sourced functions
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
root="$(cd "${here}/../../../.." && pwd)"
scratch="$(mktemp -d)"
trap 'rm -rf "${scratch}"' EXIT
unset SWARM_PROJECT
export SWARM_HOME=/plugins/swarm-dev/0.48.5 PROJECT_DIR="/work/my project" BOARD="${scratch}/board"
# shellcheck source=/dev/null
source "${root}/bin/lib/board.sh"
# shellcheck source=/dev/null
source "${root}/bin/lib/build.sh"

proj="${scratch}/proj"
mkdir -p "${proj}/.claude/swarm" "${proj}/docs/stories"
git -C "${proj}" init -q
printf 'codex_minutes = 7\n' > "${proj}/.claude/swarm/config"
binary_run() { SWARM_PROJECT="${proj}" "${root}/bin/swarm.sh" "$@"; }

mkdir -p "${BOARD}/stories"
printf -- '---\nkind: code\nrisk: high\n---\n' > "${BOARD}/stories/high.md"
printf -- '---\nkind: code\nrisk: low\n---\n' > "${BOARD}/stories/plain.md"
CAP_ROUND=2 CFG_codex_minutes=7
URL=https://github.com/o/r/pull/7

# review_gate <slug> <PR URL> <head> <nudge file> — review_brief's gate, as build.sh:1199-1208 sets it.
review_gate() {
  local gate sw nudge="$4"
  sw="$(printf 'SWARM_PROJECT=%q %q' "${PROJECT_DIR}" "${SWARM_HOME}/bin/swarm.sh")"
  builder_codex_off
  if [[ -n "${CODEX_OFF}" ]]; then
    gate="$(binary_run _review-gate bot "$2" "$3" "${sw}" "${CODEX_OFF_FOR}" "${CODEX_OFF}")"
  else
    gate="$(codex_loop_gate "$1" "$2" "${nudge}")"
  fi
  gate+=$'\n'"$(binary_run _review-gate threads "$2" "${sw}")"
  printf '%s' "${gate}"
}

rec() { local name="$1"; shift; "$@" > "${here}/${name}.txt"; }
set_codex() { CFG_codex="$1" CFG_builder_codex="$2" CFG_review_verify="$3" CFG_demote_kinds="$4"; }

set_codex on on ci ""
rec round-on-ci-1 review_round_line 1
rec round-on-ci-2 review_round_line 2
set_codex on on full ""
rec round-on-full-1 review_round_line 1
rec round-on-full-2 review_round_line 2
set_codex off on ci ""
rec round-codex-off-1 review_round_line 1
set_codex on off ci ""
rec round-builder-off-1 review_round_line 1
set_codex on on ci duplicate-code,efficiency
rec round-demote-1 review_round_line 1
rec round-demote-2 review_round_line 2
set_codex on on ci ""
rec loop-plain codex_loop_gate plain "${URL}" "/work/my project/.swarm/reviews/plain.nudge.md"
rec loop-high codex_loop_gate high "${URL}" "/work/my project/.swarm/reviews/high.nudge.md"
rec follow-moved follow_moved plain "${URL}" 'SWARM_PROJECT=/work/my\ project /plugins/swarm-dev/0.48.5/bin/swarm.sh'
rec gate-on review_gate plain "${URL}" abc123 "/work/my project/.swarm/reviews/plain.nudge.md"
set_codex off on ci ""
rec gate-codex-off review_gate plain "${URL}" abc123 "/work/my project/.swarm/reviews/plain.nudge.md"
set_codex on off ci ""
rec gate-builder-off review_gate plain "${URL}" abc123 "/work/my project/.swarm/reviews/plain.nudge.md"
