#!/usr/bin/env bash
# upgrade_reads_test.sh — swarm.sh upgrade's first reads cannot hold its `will move:` line or its rounds
# for long. It prints `will move:` from herdr's list before the closed check reads Claude Code's list;
# a `claude agents --json` that hangs, or a `herdr agent list` that hangs, is cut off at
# SWARM_UPGRADE_READ_MS with a line naming it, and the run goes on; the closed check starts no more
# processes with more agents. claude and herdr are stubs on PATH (upgrade_fixture.sh).
# shellcheck disable=SC2034,SC2153,SC2154 # upgrade_fixture.sh runs SWARM, and sets rc, P and the rest
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

REPO="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
SWARM="${REPO}/bin/swarm.sh"
tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${tmp}" ] || { echo "mktemp -d failed" >&2; exit 1; }
H="$(cd "${tmp}" && pwd -P)"
trap 'stop_test_group; rm -rf "${H}"' EXIT
export CLAUDE_CONFIG_DIR="${H}/claude-config" CLAUDE_PROJECTS_DIR="${H}/claude-config/projects"
# shellcheck source=upgrade_fixture.sh disable=SC1091 # CI lints without -x; shellcheck -x lints it
. "$(dirname "${BASH_SOURCE[0]}")/upgrade_fixture.sh"

# READ_MS: each read's deadline here. A hung stub (upgrade_fixture.sh) logs a "woke" line if its
# 40-second sleep ever ends, so a read cut off at its deadline leaves none, whatever the machine's load.
READ_MS=2000
ENVV+=(SWARM_UPGRADE_READ_MS="${READ_MS}")
line_no() { grep -n -m1 -F -- "$1" "${H}/out" | cut -d: -f1; }

# --- Claude Code's list hangs at the closed check: will move: is out before it, the read is cut off
# at its deadline with a line naming it, and the run moves every agent. If will move: came after the
# closed check, its line would follow the cut's; if the read had no deadline, the stub would wake.
for n in conduct-e b1 b2; do echo 0.21.0 > "${P}/.swarm/versions/${n}"; done
claude_list idle idle idle; echo 1 > "${H}/claudehang"
upgrade e; rm -f "${H}/claudehang"
cut="claude agents --json did not answer within 2s, so the closed check skips no agent for a gone session"
check "a hung claude agents is cut off, said at once and in the summary, and the run moves all three" \
  "0|1|1|upgrade done: 3 moved, 0 left (exit 0)" \
  "${rc}|$(grep -cxF "${cut}" "${H}/out")|$(grep -cxF "Claude Code's list of its sessions did not answer within 2s before the first round, so the closed check skipped no agent for a gone session" "${H}/out")|$(tail -1 "${H}/out")"
check "will move: names the three before the cut's line" "will move: conduct-e b1 b2|yes" \
  "$(grep '^will move:' "${H}/out")|$(if [[ -n "$(line_no "${cut}")" && "$(line_no 'will move:')" -lt "$(line_no "${cut}")" ]]; then echo yes; else echo no; fi)"
check "the hung claude agents was killed at its deadline, never waking" "1|0" "$(grep -cx 'claude 1' "${LOG}")|$(grep -c 'woke' "${LOG}")"

# --- Claude Code's list hangs on a round's read of an agent's state, after the closed check: it is cut
# off with a line naming it, that state reads unknown, and a later read moves the agent. If that read
# had no deadline the stub would wake; if it said nothing, no line would name it.
for n in conduct-e b1 b2; do echo 0.21.0 > "${P}/.swarm/versions/${n}"; done
echo 2 > "${H}/claudehang"
upgrade e; rm -f "${H}/claudehang"
check "a round's hung claude agents is cut off and named, and the run still moves all three" \
  "0|1|0|upgrade done: 3 moved, 0 left (exit 0)" \
  "${rc}|$(grep -cxF "claude agents --json did not answer within 2s, so this read of an agent's state is unknown" "${H}/out")|$(grep -c 'woke' "${LOG}")|$(tail -1 "${H}/out")"

# --- herdr's list hangs at the first read: it is cut off with a line naming it, will move: says the
# agents are not known, and the next round's read moves them. If the read had no deadline, the stub
# would wake.
for n in conduct-e b1 b2; do echo 0.21.0 > "${P}/.swarm/versions/${n}"; done
touch "${H}/listhang"
upgrade e; rm -f "${H}/listhang"
check "a hung herdr agent list is cut off and named, and a later read moves the agents" \
  "1|will move: not known, as herdr's agent list could not be read before the first round|upgrade done: 3 moved, 0 left (exit 0)" \
  "$(grep -cxF "herdr agent list did not answer within 2s, so this read of it failed" "${H}/out")|$(grep '^will move:' "${H}/out")|$(tail -1 "${H}/out")"
check "the hung herdr agent list was killed at its deadline, never waking" "0" "$(grep -c 'woke' "${LOG}")"

# --- The closed check reads each list once for every agent: with 9 more agents it starts no more
# processes than with 1, where bash read each agent's session and record with several. Every program
# it could start is a shim on PATH that logs "proc <name>" in herdr's log, the binary too; the check's
# window runs from Claude Code's read (the claude stub's "claude 1") to herdr's next agent list. Every
# agent is on this version already, so the run moves none and only the closed check grows with them.
[[ -n "${SWARMDEV_BIN:-}" ]] || { echo "FAIL upgrade_reads_test.sh needs SWARMDEV_BIN, which make test sets"; exit 1; }
mkdir -p "${H}/shim"
for p in python3 awk tr sed grep cat cut sort head tail wc perl cksum basename dirname mktemp; do
  printf '#!/bin/sh\necho "proc %s" >> "%s"\nexec "%s" "$@"\n' "${p}" "${LOG}" "$(command -v "${p}")" > "${H}/shim/${p}"
done
# shellcheck disable=SC2016 # $1 and $@ are the shim's own
printf '#!/bin/sh\necho "proc swarm $1" >> "%s"\nexec "%s" "$@"\n' "${LOG}" "${SWARMDEV_BIN}" > "${H}/shim/swarm"
chmod +x "${H}/shim/"*
cp "${P}/.swarm/agents.tsv" "${H}/agents.tsv.base"; cp "${H}/agents" "${H}/agents.base"
many() { # <n> — the fixture's agents and n more, each alive and on this version; then the window's count in ${H}/count.
  local i j='[{"sessionId":"sc","status":"idle"},{"sessionId":"s1","status":"idle"},{"sessionId":"s2","status":"idle"},{"sessionId":"sx","status":"idle"}'   # vacuous-test: ok, the list opens here and many() closes it
  cp "${H}/agents.tsv.base" "${P}/.swarm/agents.tsv"; cp "${H}/agents.base" "${H}/agents"; : > "${P}/.swarm/state/many"
  for ((i = 1; i <= $1; i++)); do
    printf '2026-10-20\tcode\ta%s\tclaude\tsonnet\thigh\tsa%s\n' "${i}" "${i}" >> "${P}/.swarm/agents.tsv"
    echo "a${i} w:a${i} sa${i}" >> "${H}/agents"; echo "w:a${i} a${i}" >> "${P}/.swarm/state/many"
    j+=",{\"sessionId\":\"sa${i}\",\"status\":\"idle\"}"
  done
  echo "${j}]" > "${H}/claude.json"
  for n in conduct-e b1 b2 x1 $(seq -f 'a%g' 1 "$1"); do echo "${NEW}" > "${P}/.swarm/versions/${n}"; done
  ENVV_SAVE=("${ENVV[@]}"); ENVV+=(SWARMDEV_BIN="${H}/shim/swarm" PATH="${H}/shim:${H}/bin:${PATH}")
  upgrade; ENVV=("${ENVV_SAVE[@]}")
  awk '/^claude 1$/ { w = 1; next } w && /^agent list/ { exit } w && /^proc / { n++ } END { print n + 0 }' "${LOG}" > "${H}/count"
}
many 1; few="$(cat "${H}/count")"; few_rc="${rc}"
many 9; lots="$(cat "${H}/count")"; lots_rc="${rc}"
echo "     the closed check started ${few} processes with 1 more agent, ${lots} with 9 more"
check "both runs end with nothing to move" "0|0|upgrade done: 0 moved, 0 left (exit 0)" "${few_rc}|${lots_rc}|$(tail -1 "${H}/out")"
check "the closed check's processes do not grow with the agents" "yes" \
  "$(if ((few > 0 && lots - few < 8)); then echo yes; else echo "no: ${few} with 1 more agent, ${lots} with 9 more"; fi)"

[[ ${fails} -eq 0 ]] || { cat "${H}/out"; exit 1; }
echo "all upgrade reads tests passed"
