#!/usr/bin/env bash
# record_lock_test.sh — a start's agents.tsv line goes under agents.tsv's lock, which bash's start_rung
# takes too (state_lock, through the binary's _board-lock) to read the log and replace it. The bash holds
# it while the Go's start (_start-agent, its record in cmd/swarm/record_agent.go) waits, and the Go holds
# it while the bash waits: either way the line is written only by the holder, and the waiter goes on once
# the lock is let go of. A lock still held once the wait is over stops the start with state_lock's line,
# writing nothing. To hold the Go mid-append, agents.tsv is a FIFO: its append blocks, the lock held,
# until the test opens the FIFO to read. Each start runs on tests/diff_fixtures_start.sh's herdr and
# claude stubs, outside any herdr pane.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

SWARM="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)/bin/swarm.sh"
tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${tmp}" ] || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
trap 'stop_test_group; rm -rf "${ROOT}"' EXIT
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config"   # under its own root, as every test's is (sleep_scale_test.sh)
fails=0

check() { # <name> <want> <got>
  if [[ "$3" == "$2" ]]; then echo "ok   $1"; else echo "FAIL $1: want '$2', got '$3'"; fails=$((fails + 1)); fi
}

# A swarm project, outside any herdr.
P="${ROOT}/proj"
mkdir -p "${P}/.claude/swarm" "${P}/.swarm" "${P}/docs/stories"
git -C "${P}" init -q
: > "${P}/.claude/swarm/config"
printf '# the board\n' > "${P}/docs/stories/README.md"
LOG="${P}/.swarm/agents.tsv"; LOCK="${LOG}.lock"; VERS="${P}/.swarm/versions"
SESSION=00000000-0000-4000-8000-000000000001
LINE=$'\tcode\ts1-builder\tclaude\topus\thigh\t'"${SESSION}"
# shellcheck source=tests/diff_fixtures_start.sh
source "$(dirname "${BASH_SOURCE[0]}")/diff_fixtures_start.sh"
mkdir -p "${ROOT}/bin" "${ROOT}/h"
start_herdr_stub "${ROOT}/bin/herdr" "${ROOT}/h"
start_claude_stub "${ROOT}/bin"
printf 'Build story s1.\n' > "${ROOT}/brief.md"

# sw <args>... — swarm.sh in the project, its stdout and stderr together.
sw() { ( cd "${P}" || exit 1 && env -u SWARM_PROJECT -u HERDR_ENV -u HERDR_PANE_ID -u HERDR_WORKSPACE_ID "$@" ); }
# record [env]... — the Go's start of s1-builder, role code (claude opus high), as bash's start_agent runs
# it, its session pinned: the record comes after herdr has started and reported it. herdr's list is
# emptied first, so the name is free and no read of agents.tsv (a FIFO below) comes before the record.
record() {
  : > "${ROOT}/h/agents"
  sw "$@" PATH="${ROOT}/bin:${PATH}" HERDR_WORKSPACE_ID=w SWARM_SLEEP_SCALE=0.01 "SWARM_SESSION_PIN=${SESSION}" \
    bash "${SWARM}" _start-agent "" "" "" "" t s1-builder "${P}" code "${ROOT}/brief.md"
}
# bash_take <pid> — bash's take of the lock for <pid>, as start_rung's state_lock runs it.
bash_take() { sw bash "${SWARM}" _board-lock take "${LOCK}" 30 "$1" "drop-rung"; }
bash_release() { sw bash "${SWARM}" _board-lock release "${LOCK}" "$1"; }
# until_gone <pid> <tries> — wait up to <tries> tenths of a second for <pid> to end.
until_gone() { local i=0; while kill -0 "$1" 2>/dev/null && [[ ${i} -lt $2 ]]; do sleep 0.1; i=$((i + 1)); done; }
# lines — how many of s1-builder's lines agents.tsv holds: 0 while there is no agents.tsv.
lines() { [[ -e "${LOG}" ]] || { echo 0; return; }; grep -c "${LINE}" "${LOG}" || true; }

# --- The bash holds the lock: the Go waits, writing nothing, until the bash lets go.
sleep 300 & holder=$!
bash_take "${holder}"
record SWARM_LOCK_WAIT=30 > "${ROOT}/go.out" 2>&1 & go=$!
sleep 3
check "the bash holds the lock: the Go waits and has written no line" "running|0" \
  "$(kill -0 "${go}" 2>/dev/null && echo running || echo ended)|$(lines)"
bash_release "${holder}"
until_gone "${go}" 300
rc=0; wait "${go}" || rc=$?
check "the bash lets go: the Go writes its line, then the version, lets go of the lock and starts the agent" \
  "0|1|no lock|s1-builder w:1 claude:opus:high" \
  "${rc}|$(lines)|$([[ -e "${LOCK}" ]] && echo lock || echo no lock)|$(cat "${ROOT}/go.out")"
check "the Go's line is dated today, as date +%F gives it" "$(date +%F)${LINE}" "$(cat "${LOG}")"
check "the Go writes the plugin version the agent starts on" \
  "$(sed -n 's/^ *"version": *"\(.*\)",*$/\1/p' "$(dirname "${SWARM}")/../.claude-plugin/plugin.json")" "$(cat "${VERS}/s1-builder")"

# --- Still held once the wait is over: the Go dies with state_lock's line and writes nothing.
bash_take "${holder}"
rc=0; out="$(record SWARM_LOCK_WAIT=1 2>&1)" || rc=$?
check "held past the wait: the start exits 1 with state_lock's line, and writes no line" \
  "1|swarm: board state: ${LOG} is locked (${LOCK} is still there after 1s); if no swarm.sh is writing it, remove ${LOCK} and run this again|1" \
  "${rc}|${out}|$(lines)"
bash_release "${holder}"
kill "${holder}" 2>/dev/null || true; wait "${holder}" 2>/dev/null || true

# --- The Go holds the lock, blocked in its append to a FIFO: the bash waits until the Go lets go.
rm -f "${LOG}"; mkfifo "${LOG}"
record SWARM_LOCK_WAIT=30 > "${ROOT}/go.out" 2>&1 & go=$!
i=0; until [[ -e "${LOCK}" || ${i} -ge 300 ]]; do sleep 0.1; i=$((i + 1)); done
check "the Go, blocked in its append, holds the lock" "held" "$([[ -d "${LOCK}" ]] && echo held || echo free)"
sleep 300 & waiter=$!
bash_take "${waiter}" > "${ROOT}/bash.out" 2>&1 & bashed=$!
sleep 3
check "the Go holds the lock: the bash's take waits, and the lock is not the bash's" "running|not the bash's" \
  "$(kill -0 "${bashed}" 2>/dev/null && echo running || echo ended)|$([[ "$(cut -d' ' -f1 "${LOCK}/holder" 2>/dev/null)" == "${waiter}" ]] && echo "the bash's" || echo "not the bash's")"
cat "${LOG}" > "${ROOT}/fifo.out" & reader=$!
wait "${reader}" || true
# The brief's send reads agents.tsv once more: a writer that opens and closes the FIFO gives it none.
: > "${LOG}" & writer=$!
until_gone "${go}" 300; until_gone "${bashed}" 300
rc=0; wait "${go}" || rc=$?; brc=0; wait "${bashed}" || brc=$?; wait "${writer}" || true
check "the Go lets go: its line was written, and the bash's take then has the lock" "0|1|0|${waiter}" \
  "${rc}|$(grep -c "${LINE}" "${ROOT}/fifo.out" || true)|${brc}|$(cut -d' ' -f1 "${LOCK}/holder" 2>/dev/null)"
bash_release "${waiter}"
kill "${waiter}" 2>/dev/null || true; wait "${waiter}" 2>/dev/null || true

[[ ${fails} -eq 0 ]] || { echo "${fails} check(s) failed"; exit 1; }
echo "all record_lock checks passed"
