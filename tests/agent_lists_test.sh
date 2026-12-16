#!/usr/bin/env bash
# agent_lists_test.sh — bin/lib/agents.sh reads the agents' environment lists (AGENT_ENV, AGENT_PREFIXES,
# AGENT_SET, HERDR_PANE_ENV, ZDOT_ENV and ZDOT_PROFILE) from internal/agentenv/lists.txt when it is
# sourced (agent_lists), with builtins only: sourced with an empty PATH, so no program can run, it holds
# the file's six values as written. A copy of agents.sh beside a lists.txt with a fault stops, naming
# the file and the line: none there, a key missing, doubled, empty or unknown, or a list that is not
# names with one space between each, where an empty prefix or a regex character in AGENT_PREFIXES would
# pass every variable to an agent. tests/env_allowlist_test.sh's closed list checks what an agent gets.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

REPO="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
ROOT="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
trap 'rm -rf "${ROOT}"' EXIT
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config"   # under its own root, as every test file
fails=0
check() { # <name> <want> <got>
  if [[ "$3" == "$2" ]]; then echo "ok   $1"; else echo "FAIL $1: want '$2', got '$3'"; fails=$((fails + 1)); fi
}

# source_six <bin/lib folder> — agents.sh from that folder, sourced with an empty PATH: its six values,
# one NAME=value line each in name order, or what it printed when it stopped.
source_six() {
  # shellcheck disable=SC2016 # the child bash expands them
  env -i PATH= HOME="${ROOT}" PROJECT_DIR="${ROOT}" "${BASH}" -c '. "$1/agents.sh" &&
    for v in AGENT_ENV AGENT_PREFIXES AGENT_SET HERDR_PANE_ENV ZDOT_ENV ZDOT_PROFILE; do printf "%s=%s\n" "${v}" "${!v}"; done' \
    _ "$1" 2>&1 || true
}
check "agents.sh, sourced with an empty PATH, holds lists.txt's six values as written" \
  "$(grep -v '^#' "${REPO}/internal/agentenv/lists.txt" | grep . | LC_ALL=C sort)" "$(source_six "${REPO}/bin/lib" | LC_ALL=C sort)"

# lists_read <case> [text] — a copy of agents.sh under ${ROOT}/<case>, beside a lists.txt holding [text]
# (none without it), sourced with an empty PATH: its six values, or what it printed when it stopped.
# lists_at <case> — that lists.txt's path, as agents.sh names it.
lists_at() { printf '%s' "${ROOT}/$1/bin/lib/../../internal/agentenv/lists.txt"; }
lists_read() {
  mkdir -p "${ROOT}/$1/bin/lib" "${ROOT}/$1/internal/agentenv"; cp "${REPO}/bin/lib/agents.sh" "${ROOT}/$1/bin/lib/"
  [[ $# -lt 2 ]] || printf '%s\n' "$2" > "${ROOT}/$1/internal/agentenv/lists.txt"
  source_six "${ROOT}/$1/bin/lib"
}
GOOD=$'AGENT_ENV=PATH HOME\nAGENT_PREFIXES=LC_\nAGENT_SET=SHELL\nHERDR_PANE_ENV=HERDR_PANE_ID\nZDOT_ENV=a "$b"\nZDOT_PROFILE=c'
KEYS="AGENT_ENV AGENT_PREFIXES AGENT_SET HERDR_PANE_ENV ZDOT_ENV ZDOT_PROFILE"
check "beside a lists.txt with a comment and a blank line, it takes each value as written" "${GOOD}" \
  "$(lists_read good "# a comment"$'\n\n'"${GOOD}")"
check "with no lists.txt, it stops, naming the file" "swarm: $(lists_at none): it cannot be read" "$(lists_read none)"
check "with a key missing, it stops" "swarm: $(lists_at missing): ZDOT_PROFILE is missing" "$(lists_read missing "${GOOD%$'\n'*}")"
check "with a key doubled, it stops at the second" "swarm: $(lists_at doubled):7: AGENT_PREFIXES is set twice" \
  "$(lists_read doubled "${GOOD}"$'\nAGENT_PREFIXES=LC_ CODEX_')"
check "with a key empty, it stops" "swarm: $(lists_at empty):2: AGENT_PREFIXES is empty" \
  "$(lists_read empty "${GOOD/AGENT_PREFIXES=LC_/AGENT_PREFIXES=}")"
check "with two keys before one =, it stops" "swarm: $(lists_at twokeys):1: not one of ${KEYS}=<value>: AGENT_ENV AGENT_PREFIXES=LC_" \
  "$(lists_read twokeys "AGENT_ENV AGENT_PREFIXES=LC_"$'\n'"${GOOD}")"
check "with AGENT_PREFIXES ending in a space, an empty prefix that would pass every variable, it stops" \
  "swarm: $(lists_at space):2: AGENT_PREFIXES is not names with one space between each: LC_ " \
  "$(lists_read space "${GOOD/AGENT_PREFIXES=LC_/AGENT_PREFIXES=LC_ }")"
check "with a regex character in AGENT_PREFIXES, which launch_file's grep -E would read, it stops" \
  "swarm: $(lists_at regex):2: AGENT_PREFIXES is not names with one space between each: LC_.*" \
  "$(lists_read regex "${GOOD/AGENT_PREFIXES=LC_/AGENT_PREFIXES=LC_.*}")"

[[ ${fails} -eq 0 ]] || { echo "${fails} failed"; exit 1; }
echo "all passed"
