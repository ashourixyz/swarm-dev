#!/usr/bin/env bash
# state_lock_test.sh — one board item's lock, held by bash's state_lock and by the binary's _state-set
# (cmd/swarm/state.go), which set_fm and state_set run: while one holds it the other waits, each way,
# and writes once it is let go. Two _state-set writers that wait on one lock, let go of at once, keep
# both their keys. A set_fm that dies inside an `if`, in a function, stops the shell there, as die did,
# so nothing after it runs.
#
# Bash holds through state_lock and state_unlock, run from board.sh with binary_run's frame as swarm.sh
# sets it (bs). For the reverse, set_fm's _state-set is caught holding the lock and stopped (SIGSTOP)
# while bash's protected_record, a writer under state_lock, waits; a round that misses the hold, which
# lasts a moment, runs again, up to CATCH_ROUNDS. Its holder file then names the binary's own pid and the
# swarm.sh command set_fm hands over (CALL_LINE), as state_lock's names its.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

REPO="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd -P)"
tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${tmp}" ] || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
# G: a _state-set this test stopped, KILLed on the way out, as its TERM is ignored while it holds.
G=""
trap '[[ -z "${G}" ]] || kill -KILL "${G}" 2>/dev/null || true; stop_test_group; rm -rf "${ROOT}"' EXIT
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config"   # under its own root, as every test's is (sleep_scale_test.sh)
P="${ROOT}/proj"; S="${P}/docs/stories"; ST="${P}/.swarm/board-state/stories"
U=https://github.com/o/r/pull/5
# CATCH_ROUNDS: how many times the reverse case tries to catch a _state-set holding the lock.
CATCH_ROUNDS=10
# HOLD_SECONDS: how long a writer is left waiting on the other's hold before the test looks.
HOLD_SECONDS=1
mkdir -p "${S}" "${ST}"
fails=0
check() { # <name> <want> <got>
  if [[ "$3" == "$2" ]]; then echo "ok   $1"; else echo "FAIL $1: want '$2', got '$3'"; fails=$((fails + 1)); fi
}

# item <slug> <front matter line>... — a story file on ${P}'s board, with status blocked first.
item() { local s="$1"; shift; { echo ---; echo "status: blocked"; printf '%s\n' "$@"; printf -- '---\n\n# %s\n' "${s}"; } > "${S}/${s}.md"; }
# bs <function> <arg>... — a board.sh function on ${P}'s board, in a subshell, with what binary_run
# reads as swarm.sh sets it: the plugin root, no config keys and no die file (make test's SWARMDEV_BIN
# is the binary). Its $$ is this test's, so a lock one bs takes another lets go of.
# shellcheck source=/dev/null disable=SC2317,SC2329,SC2034   # die is board.sh's, called from there; binary_run reads the rest
bs() { (export BOARD="${P}/docs" PROJECT_DIR="${P}"; die() { echo "swarm: $*" >&2; exit 1; }
  SWARM_HOME="${REPO}"; CONFIG_KEYS=""; board_rel() { :; }; BOARD_IN_REPO=0; DIE_FILE=""; DIE_LEVEL=-1
  . "${REPO}/bin/lib/binary.sh"; . "${REPO}/bin/lib/board.sh"; "$@"); }
# key <slug> <key> — the key's line in the story's state file, without its key, or none.
key() { sed -n "s/^$2: //p" "${ST}/$1" 2>/dev/null || true; }
# left <slug> — what the writes left beside the story's state file: temp files, locks, .clear folders.
left() { (cd "${ST}" && ls -d "$1".* 2>/dev/null) | paste -sd' ' - || true; }
# running <pid> — "running" while <pid> runs, else "exited".
running() { if kill -0 "$1" 2>/dev/null; then echo running; else echo exited; fi; }

# --- bash's state_lock holds a's lock: set_fm (_state-set) waits, writing nothing, until state_unlock.
item a
bs state_lock "${ST}/a.lock"
bs set_fm "${S}/a.md" status ready > "${ROOT}/a.out" 2>&1 & w=$!
sleep "${HOLD_SECONDS}"
held="$(running "${w}")|$(key a status)"
bs state_unlock "${ST}/a.lock"
rc=0; wait "${w}" || rc=$?
check "set_fm on a lock bash's state_lock holds: waits, writes nothing, then writes once it is let go" \
  "running||0|ready|" "${held}|${rc}|$(key a status)|$(left a)"

# --- The reverse: set_fm's _state-set holds b's lock, stopped, while bash's protected_record waits on it.
# CALL: the swarm.sh command the write runs for (CALL_LINE, which main sets), which the holder file names.
CALL="review b ${U}"
# held_write — set_fm on b for CALL, as a swarm.sh running it would.
# shellcheck disable=SC2317,SC2329,SC2034 # bs calls it, and set_fm reads CALL_LINE
held_write() { CALL_LINE="${CALL}"; set_fm "${S}/b.md" status ready; }
# catch <lock> <pid> — in bs's subshell: let go of <lock>, which a _state-set in <pid>'s bs waits on, spin
# on builtins until a holder file is in it again (or <pid> has exited), then STOP the pid it names and
# print that pid.
# shellcheck disable=SC2317,SC2329 # bs calls it
catch() {
  local g=""
  state_unlock "$1"
  until [[ -s "$1/holder" ]] || ! kill -0 "$2" 2>/dev/null; do :; done
  read -r g _ < "$1/holder" 2>/dev/null || return 0
  kill -STOP "${g}" 2>/dev/null && echo "${g}"
}
# A long body, so the hold lasts long enough to catch.
item b; awk 'BEGIN { for (i = 0; i < 20000; i++) print "a line of the body, so a read of it takes a moment" }' >> "${S}/b.md"
caught=no
for ((round = 1; round <= CATCH_ROUNDS; round++)); do
  rm -f "${ST}/b"
  bs state_lock "${ST}/b.lock"
  bs held_write > "${ROOT}/b.out" 2>&1 & w=$!
  sleep 0.3
  G="$(bs catch "${ST}/b.lock" "${w}")"
  holder=""; [[ -z "${G}" ]] || holder="$(cat "${ST}/b.lock/holder" 2>/dev/null || true)"
  # Caught when the pid stopped still holds the lock: its holder file names it, and it runs _state-set.
  if [[ -n "${holder}" && "${holder%% *}" == "${G}" && "$(ps -o args= -p "${G}" 2>/dev/null)" == *" _state-set "* ]]; then caught=yes; break; fi
  [[ -z "${G}" ]] || kill -CONT "${G}" 2>/dev/null || true
  wait "${w}" || true; G=""
done
check "set_fm's _state-set is caught holding b's lock within ${CATCH_ROUNDS} rounds" yes "${caught}"
if [[ "${caught}" == yes ]]; then
  read -r _ taken by <<< "${holder}"
  check "the holder file names the binary's own pid (not this shell's), when it took the lock and the swarm.sh command"     "yes|yes|${CALL}" "$([[ "${G}" != "$$" && "${G}" != "${w}" ]] && echo yes)|$([[ "${taken}" =~ ^20[0-9]{2}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}Z$ ]] && echo yes)|${by}"
  bs protected_record "${S}/b.md" "${U}" abc "held for a test" > "${ROOT}/pr.out" 2>&1 & p=$!
  sleep "${HOLD_SECONDS}"
  held="$(running "${p}")|$(key b protected)"
  kill -CONT "${G}"; G=""
  wrc=0; wait "${w}" || wrc=$?
  rc=0; wait "${p}" || rc=$?
  v="$(key b protected)"
  check "protected_record on a lock _state-set holds: waits, writes nothing, then both writes land" \
    "running||0|0|ready|yes|" "${held}|${wrc}|${rc}|$(key b status)|$([[ "${v}" == "${U} abc "*" held for a test" ]] && echo yes)|$(left b)"
fi

# --- Two _state-set writers wait on c's lock, held by bash, let go of at once: each keeps the other's key.
item c
bs state_lock "${ST}/c.lock"
bs set_fm "${S}/c.md" attempts 2 > "${ROOT}/c1.out" 2>&1 & w1=$!
bs set_fm "${S}/c.md" held_for pause > "${ROOT}/c2.out" 2>&1 & w2=$!
sleep "${HOLD_SECONDS}"
held="$(running "${w1}")|$(running "${w2}")"
bs state_unlock "${ST}/c.lock"
rc=0; wait "${w1}" || rc=1; wait "${w2}" || rc=1
check "two set_fm writers released together: both wait, both succeed, both keys kept, nothing left" \
  "running|running|0|2|pause|" "${held}|${rc}|$(key c attempts)|$(key c held_for)|$(left c)"

# --- set_fm on a locked item inside `if`, in a function that echoes after it: the die stops the shell.
# guarded — set_fm on d inside an if, saying which way it went, then after.
# shellcheck disable=SC2317,SC2329 # bs calls it
guarded() { if set_fm "${S}/d.md" status ready; then echo set; else echo "not set"; fi; echo after; }
item d
bs state_lock "${ST}/d.lock"
rc=0; (export SWARM_LOCK_WAIT=0; bs guarded > "${ROOT}/d.out" 2> "${ROOT}/d.err") || rc=$?
bs state_unlock "${ST}/d.lock"
check "set_fm dying inside an if in a function: exits 1, prints nothing after its die, writes nothing" \
  "1||swarm: board state: ${ST}/d is locked (${ST}/d.lock is still there after 0s); if no swarm.sh is writing it, remove ${ST}/d.lock and run this again|" \
  "${rc}|$(cat "${ROOT}/d.out")|$(cat "${ROOT}/d.err")|$(key d status)"

if [[ ${fails} -gt 0 ]]; then echo "${fails} failed"; exit 1; fi
echo "all passed"
