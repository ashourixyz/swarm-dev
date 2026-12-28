#!/usr/bin/env bash
# state_lock_test.sh — one board item's lock, across processes: while `swarm.sh _board-lock take` holds it
# for this test, a `swarm.sh _state-set --fm` on the item waits, writing nothing, and writes once
# `_board-lock release` lets it go. Two writers that wait on one lock, let go of at once, keep both their
# keys. What the writer's own hold of the lock looks like, and a wait that runs out, are held in process
# by cmd/swarm's TestStateSetHoldsTheItemsLockForItselfWhileItWrites and
# TestStateSetWaitsOnAHeldLockThenDiesNamingIt.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

REPO="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd -P)"
tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${tmp}" ] || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
trap 'stop_test_group; rm -rf "${ROOT}"' EXIT
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config"   # under its own root, as every test's is (sleep_scale_test.sh)
P="${ROOT}/proj"; S="${P}/docs/stories"; ST="${P}/.swarm/board-state/stories"
# HOLD_SECONDS: how long a writer is left waiting on the hold before the test looks; it must outlast
# swarm.sh's start, or a writer that ignores the lock has not written yet.
HOLD_SECONDS=3
# LOCK_WAIT: how long a writer waits for the lock, well past HOLD_SECONDS on a loaded machine.
LOCK_WAIT=60
mkdir -p "${S}" "${ST}" "${P}/.claude/swarm"; : > "${P}/.claude/swarm/config"
fails=0
check() { # <name> <want> <got>
  if [[ "$3" == "$2" ]]; then echo "ok   $1"; else echo "FAIL $1: want '$2', got '$3'"; fails=$((fails + 1)); fi
}

# item <slug> — a story file on ${P}'s board, with status blocked.
item() { printf -- '---\nstatus: blocked\n---\n\n# %s\n' "$1" > "${S}/$1.md"; }
# sw <arg>... — swarm.sh <arg>... in ${P}, exec'd, so the pid of a background one is swarm.sh's.
sw() { (cd "${P}" && exec env -u SWARM_PROJECT -u HERDR_ENV SWARM_LOCK_WAIT="${LOCK_WAIT}" bash "${REPO}/bin/swarm.sh" "$@"); }
# hold <slug>, let_go <slug> — take the item's lock for this test's pid, and let go of it.
hold() { sw _board-lock take "${ST}/$1.lock" 0 "$$" "the test's hold"; }
let_go() { sw _board-lock release "${ST}/$1.lock" "$$"; }
# key <slug> <key> — the key's line in the story's state file, without its key, or none.
key() { sed -n "s/^$2: //p" "${ST}/$1" 2>/dev/null || true; }
# left <slug> — what the writes left beside the story's state file: temp files, locks, .clear folders.
left() { (cd "${ST}" && ls -d "$1".* 2>/dev/null) | paste -sd' ' - || true; }
# running <pid> — "running" while <pid> runs, else "exited".
running() { if kill -0 "$1" 2>/dev/null; then echo running; else echo exited; fi; }

# --- A held lock makes the writer wait, writing nothing, until it is let go.
item a
hold a
sw _state-set --fm "${S}/a.md" status ready > "${ROOT}/a.out" 2>&1 & w=$!
sleep "${HOLD_SECONDS}"
held="$(running "${w}")|$(key a status)"
let_go a
rc=0; wait "${w}" || rc=$?
check "_state-set on a lock _board-lock holds: waits, writes nothing, then writes once it is let go" \
  "running||0|ready|" "${held}|${rc}|$(key a status)|$(left a)"

# --- Two _state-set writers wait on c's lock, let go of at once: each keeps the other's key.
item c
hold c
sw _state-set --fm "${S}/c.md" attempts 2 > "${ROOT}/c1.out" 2>&1 & w1=$!
sw _state-set --fm "${S}/c.md" held_for pause > "${ROOT}/c2.out" 2>&1 & w2=$!
sleep "${HOLD_SECONDS}"
held="$(running "${w1}")|$(running "${w2}")"
let_go c
rc=0; wait "${w1}" || rc=1; wait "${w2}" || rc=1
check "two _state-set writers released together: both wait, both succeed, both keys kept, nothing left" \
  "running|running|0|2|pause|" "${held}|${rc}|$(key c attempts)|$(key c held_for)|$(left c)"

if [[ ${fails} -gt 0 ]]; then echo "${fails} failed"; exit 1; fi
echo "all passed"
