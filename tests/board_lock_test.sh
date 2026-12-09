#!/usr/bin/env bash
# board_lock_test.sh — the board's lock (state_lock, through the binary's _board-lock), unblock's
# deadline, and unblock --startable's stacked-on mark, driven through swarm.sh. A lock left by a writer
# that died is broken and taken by the next write, with an events.tsv line naming the command that held
# it, as a take writes it in the holder file; one a running pid holds
# still makes the write wait and die. An unblock past its deadline stops with one stderr line and leaves
# no lock of its own, also when the deadline lands in a lock wait. A ready story whose depends_on names an open epic, and no open story, is startable with no
# (stacked on ...); one naming an open story is still stacked on it.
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

# item <proj> <stories|epics> <slug> <front matter line>... — a story or epic file of <proj>'s board.
item() {
  local d="$1/docs/$2" s="$3"; shift 3
  { echo ---; printf '%s\n' "$@"; printf -- '---\n\n# %s\n' "${s}"; } > "${d}/${s}.md"
}
# project <proj> — an empty swarm project at <proj> (board_dir docs) whose epic e1 is active and whose
# story free is blocked on a dependency that is gone, so unblock readies it: one state write.
project() {
  mkdir -p "$1/.claude/swarm" "$1/.swarm/board-state/stories" "$1/docs/stories" "$1/docs/epics" "$1/bin"
  git -C "$1" init -q
  : > "$1/.claude/swarm/config"
  printf '# the board\n' > "$1/docs/stories/README.md"
  item "$1" epics e1 "status: active"
  item "$1" stories free "status: blocked" "epic: e1" "depends_on: [gone-dep]"
}
# run <proj> <env>... -- <args>... — swarm.sh in <proj> with <proj>/bin first on PATH, outside any
# herdr, stdout to <proj>/out and stderr to <proj>/err; RC is its exit code.
run() {
  local p="$1" envs=(); shift
  while [[ "$1" != -- ]]; do envs+=("$1"); shift; done; shift
  RC=0
  ( cd "${p}" || exit 1 && env -u SWARM_PROJECT -u HERDR_ENV -u HERDR_PANE_ID -u HERDR_WORKSPACE_ID \
      PATH="${p}/bin:${PATH}" ${envs[@]+"${envs[@]}"} bash "${SWARM}" "$@" > "${p}/out" 2> "${p}/err" ) || RC=$?
}
# status <proj> <slug> — the story's status as its board state has it, or none when no write made one.
status() { sed -n 's/^status: //p' "$1/.swarm/board-state/stories/$2" 2>/dev/null || true; }
# locks <proj> — every lock folder left under <proj>'s board state, or none.
locks() { find "$1/.swarm/board-state/stories" -mindepth 1 -maxdepth 1 \( -name '*.lock' -o -name '*.clear' \) -exec basename {} \; | LC_ALL=C sort | paste -sd' ' -; }
# lock_line <proj> — the board-lock lines of <proj>'s events.tsv, without the time and pane columns.
lock_line() { awk -F'\t' '$2 == "board-lock" { sub(/ ~~ .*/, "", $5); print $2 " " $3 " " $5 }' "$1/.swarm/events.tsv" 2>/dev/null || true; }

# --- A lock left by a writer that died: the next state write breaks it, says so, logs it and takes it.
P="${ROOT}/dead"; project "${P}"
L="${P}/.swarm/board-state/stories/free.lock"
sleep 0 & dead=$!; wait "${dead}"
mkdir "${L}"; echo "${dead} 2026-12-08T09:08:00Z reconcile" > "${L}/holder"
run "${P}" SWARM_LOCK_WAIT=30 -- unblock
check "a lock whose holder died: unblock readies free at once, logs the break naming the holder's command, and leaves no lock" \
  "0|ready: free|ready|board-lock ${L} stale (pid ${dead}, swarm.sh reconcile)|" \
  "${RC}|$(cat "${P}/out")|$(status "${P}" free)|$(lock_line "${P}")|$(locks "${P}")"
check "a lock whose holder died: the break is said on stderr, with the holder's command" \
  "swarm: board-lock: removed ${L}, left by pid ${dead}, swarm.sh reconcile, which no longer runs, and took it" "$(cat "${P}/err")"

# --- An empty lock folder, as a writer killed before it wrote its holder file left it, older than the wait.
P="${ROOT}/empty"; project "${P}"
L="${P}/.swarm/board-state/stories/free.lock"
mkdir "${L}"; touch -t 202612080908 "${L}"
run "${P}" SWARM_LOCK_WAIT=5 -- unblock
check "an empty lock older than the wait: unblock breaks it with no pid, and readies free" \
  "0|ready|board-lock ${L} stale (no holder)|" "${RC}|$(status "${P}" free)|$(lock_line "${P}")|$(locks "${P}")"

# --- A lock a running pid holds: the write waits SWARM_LOCK_WAIT, then dies naming it, as before.
P="${ROOT}/live"; project "${P}"
L="${P}/.swarm/board-state/stories/free.lock"
mkdir "${L}"; echo "$$ 2026-12-01T00:00:00Z" > "${L}/holder"; touch -t 202612010000 "${L}" "${L}/holder"
run "${P}" SWARM_LOCK_WAIT=1 -- unblock
check "a week-old lock a running pid holds: unblock waits, dies naming it, leaves it as it was and writes no state for free" \
  "1|yes|||$$ 2026-12-01T00:00:00Z|free.lock" \
  "${RC}|$(grep -qF "swarm: board state: ${L%.lock} is locked (${L} is still there after 1s)" "${P}/err" && echo yes)|$(status "${P}" free)|$(lock_line "${P}")|$(cat "${L}/holder")|$(locks "${P}")"
rm -rf "${L}"

# --- An unblock past its deadline, hung while it holds free's lock (its state write's mv): it stops with
# one line naming the story it was at, lets go of the lock, and its hung read goes too.
P="${ROOT}/hung"; project "${P}"
# shellcheck disable=SC2016 # expanded when the stub runs
printf '#!/bin/bash\ncase "${2:-}" in */board-state/stories/free) exec sleep 37.%s ;; esac\nexec %s "$@"\n' "$$" "$(command -v mv)" > "${P}/bin/mv"
chmod +x "${P}/bin/mv"
L="${P}/.swarm/board-state/stories/free.lock"
# While the walk hangs under free's lock, a copy of the holder file its take wrote.
( for _ in $(seq 100); do if [[ -s "${L}/holder" ]]; then cp "${L}/holder" "${P}/holder.seen"; break; fi; sleep 0.05; done ) & watch=$!
start="$(date +%s)"
run "${P}" SWARM_UNBLOCK_SECONDS=2 -- unblock
took=$(( $(date +%s) - start ))
wait "${watch}" || true
# seen <file> — yes when <file> is a holder line naming a pid, a time and the command unblock, else what it holds.
seen() {
  if grep -qE '^[0-9]+ 20[0-9]{2}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}Z unblock$' "$1" 2>/dev/null; then echo yes
  else cat "$1" 2>/dev/null || echo "no holder file seen"; fi
}
check "a take writes the holder's pid, its start time and its swarm.sh command in the holder file" yes "$(seen "${P}/holder.seen")"
check "an unblock hung under a lock: exits 1 with the stopped line, no lock left, no state written for free" \
  "1|yes||" \
  "${RC}|$(grep -qxF "swarm: unblock: stopped after 2s at ${P}/docs/stories/free.md" "${P}/err" && echo yes)|$(locks "${P}")|$(status "${P}" free)"
check "an unblock hung under a lock: stops within the deadline and its KILL margin" yes "$([[ ${took} -lt 12 ]] && echo yes)"
check "an unblock hung under a lock: logs the stop as its outcome" yes \
  "$(grep -qF "unblock: stopped after 2s at ${P}/docs/stories/free.md" <<< "$(awk -F'\t' '$2 == "unblock"' "${P}/.swarm/events.tsv")" && echo yes)"
check "an unblock hung under a lock: nothing it started is left running" "" "$(pgrep -f "sleep 37[.]$$\$" || true)"

# --- An unblock whose deadline lands while its take waits on a lock a running pid holds: the take ignores
# the TERM and waits out SWARM_LOCK_WAIT, longer than the KILL margin, and the walk still stops with its
# line, after it, leaving that lock to its holder.
P="${ROOT}/waiting"; project "${P}"
L="${P}/.swarm/board-state/stories/free.lock"
mkdir "${L}"; echo "$$ 2026-12-08T09:08:00Z" > "${L}/holder"
start="$(date +%s)"
run "${P}" SWARM_UNBLOCK_SECONDS=2 SWARM_LOCK_WAIT=20 -- unblock
took=$(( $(date +%s) - start ))
check "an unblock past its deadline in a lock wait: exits 1 with the stopped line once the wait ends, the lock still its holder's" \
  "1|yes|yes|$$ 2026-12-08T09:08:00Z" \
  "${RC}|$(grep -qxF "swarm: unblock: stopped after 2s at ${P}/docs/stories/free.md" "${P}/err" && echo yes)|$([[ ${took} -ge 19 && ${took} -lt 40 ]] && echo yes || echo "took ${took}s")|$(cat "${L}/holder")"
rm -rf "${L}"

# --- unblock --startable: an open epic in depends_on is no stack parent; an open story is.
P="${ROOT}/stacked"; project "${P}"
git -C "${P}" remote add origin https://github.com/o/r.git
printf '#!/bin/sh\nexit 1\n' > "${P}/bin/gh"; chmod +x "${P}/bin/gh"
item "${P}" epics ep "status: active"
item "${P}" stories par "status: ready" "epic: e1"
item "${P}" stories on-epic "status: ready" "epic: e1" "depends_on: [ep]"
item "${P}" stories on-story "status: ready" "epic: e1" "depends_on: [par]"
item "${P}" stories on-both "status: ready" "epic: e1" "depends_on: [ep, par]"
run "${P}" -- unblock --startable e1
check "unblock --startable: no (stacked on) for an open epic, and an open story still stacks" \
  "0|startable: free|startable: on-both (stacked on par)|startable: on-epic|startable: on-story (stacked on par)|startable: par" \
  "${RC}|$(grep '^startable:' "${P}/out" | LC_ALL=C sort | paste -sd'|' -)"

[[ "${fails}" -eq 0 ]] || { echo "${fails} failed"; exit 1; }
echo "all passed"
