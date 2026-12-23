#!/usr/bin/env bash
# step_lock_mixed_test.sh — the four commands that take a story's step-up lock (.swarm/locks/step-up-<slug>):
# swarm.sh restart, step-up --resume, _ladder-step and _top-rung-hold. Each in turn holds the lock, stalled
# in its first herdr or gh read past the take, while each other is refused at once with its own text, or
# exit 5 (STEP_UP_BUSY) for _ladder-step. Once the holder ends, the next take succeeds. A lock whose pid is
# dead is taken over, and one whose pid file is empty is refused. A by-hand step-up takes no lock: it runs
# while another command holds it. The cases name commands, not code, so they hold whichever of the four
# runs in bash or in Go.
# herdr and gh are stubs on PATH: with ${ROOT}/hold, the first herdr agent list or gh pr list writes
# ${ROOT}/stalled and waits for ${ROOT}/release; every list fails, so a holder ends once released.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

SWARM="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)/bin/swarm.sh"
tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
trap 'touch "${ROOT}/release"; stop_test_group; rm -rf "${ROOT}"' EXIT
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config" TZ=UTC
STUB_BIN="${ROOT}/stub-bin"; mkdir -p "${STUB_BIN}"
GIT=(git -c user.name=t -c user.email=t@t -c init.defaultBranch=main -c commit.gpgsign=false)
fails=0
check() { # <name> <want> <got>
  if [[ "$3" == "$2" ]]; then echo "ok   $1"; else echo "FAIL $1: want '$2', got '$3'"; fails=$((fails + 1)); fi
}
has() { if grep -qF -- "$1" <<< "$2"; then echo yes; else echo "no, got: $2"; fi; }

printf '#!/bin/sh\nH="%s"\n' "${ROOT}" | tee "${STUB_BIN}/gh" > "${STUB_BIN}/herdr"
cat >> "${STUB_BIN}/herdr" <<'EOF'
echo "$*" >> "$H/calls.log"
case "$1 $2" in
  "--version ") echo "herdr 0.9.5" ;;
  "agent list") . "$H/stall.sh"; exit 1 ;;
  *) exit 1 ;;
esac
EOF
cat >> "${STUB_BIN}/gh" <<'EOF'
echo "$*" >> "$H/calls.log"
case "$1 $2" in
  "pr list") . "$H/stall.sh"; exit 1 ;;
  *) exit 1 ;;
esac
EOF
# Bounded at 60s, under each read's own bound, so a release the test never sends ends the holder anyway.
cat > "${ROOT}/stall.sh" <<'EOF'
if [ -e "$H/hold" ]; then
  rm -f "$H/hold"; touch "$H/stalled"; i=0
  while [ ! -e "$H/release" ] && [ "$i" -lt 600 ]; do sleep 0.1; i=$((i + 1)); done
fi
EOF
chmod +x "${STUB_BIN}/herdr" "${STUB_BIN}/gh"

# A project with s1 ready, its worktree on story/s1, its build started on sonnet under a ladder with opus
# above it, so each of the four gets past its own checks to its take.
P="${ROOT}/proj"
"${GIT[@]}" init -q --bare "${ROOT}/origin.git"
"${GIT[@]}" clone -q "${ROOT}/origin.git" "${P}" 2>/dev/null
mkdir -p "${P}/docs/stories" "${P}/.claude/swarm" "${P}/.swarm/briefs"
printf '%s\n' --- "status: ready" "kind: code" --- "" "# s1" "" "**Done when:**" "- it holds" > "${P}/docs/stories/s1.md"
echo "escalate_ladder = sonnet,opus" > "${P}/.claude/swarm/config"
"${GIT[@]}" -C "${P}" add -A && "${GIT[@]}" -C "${P}" commit -qm init && "${GIT[@]}" -C "${P}" push -q origin main
"${GIT[@]}" -C "${P}" worktree add -q -b story/s1 "${ROOT}/proj-wt/s1" origin/main
printf '2026-10-01\tcode\ts1\tclaude\tsonnet\thigh\tsess-s1\n' > "${P}/.swarm/agents.tsv"
printf '2026-10-01T09:00:00Z\tstory\ts1\tw:1\tok\n' > "${P}/.swarm/events.tsv"
echo "- a finding" > "${ROOT}/f.md"
LOCK="${P}/.swarm/locks/step-up-s1"
MARKER="${P}/.swarm/briefs/s1.step-up"

run() { (cd "${P}" && env -u SWARM_PROJECT HERDR_ENV=1 HERDR_WORKSPACE_ID=w HERDR_PANE_ID=w:lead SWARM_RESTART_READ_WAIT=90 PATH="${STUB_BIN}:${PATH}" bash "${SWARM}" "$@" 2>&1); }
# take <name> — run one taker's command, by name.
take() {
  case "$1" in
    restart) run restart s1 ;;
    resume) run step-up --resume s1 ;;
    ladder) run _ladder-step s1 no-pr ;;
    top) run _top-rung-hold s1 "${ROOT}/f.md" 2 ;;
  esac
}
# refusal <name> — what each says when the lock is held; _ladder-step says nothing and exits 5.
refusal() {
  case "$1" in
    restart) echo "restart: a step-up, restart or top-rung hold of s1 is running" ;;
    resume) echo "step-up --resume: another step-up of s1 is running; nothing was started" ;;
    ladder) echo "exit 5" ;;
    top) echo "tell: s1 was not told: a step-up, restart or hold of it is running" ;;
  esac
}
# refused <name> <out> <rc> — yes when the output and exit are that taker's lock refusal.
refused() {
  if [[ "$1" == ladder && "$3" == 5 ]] || [[ "$1" != ladder && "$3" != 0 && "$2" == *"$(refusal "$1")"* ]]; then echo yes
  else echo "no, exit $3: $2"; fi
}
# The marker step-up --resume needs, and restart and _ladder-step must not see before their take.
marker() { printf 'no-pr sonnet opus code\npid 1\nclosed\n' > "${MARKER}"; }
# hold <name> — start <name> in the background (HOLDER its pid), stalled past its take: HELD is yes once
# the stub says it stalled with the lock's pid written. Run in this shell, never in $( ), so HOLDER is its.
HOLDER="" HELD=""
hold() {
  local i=0
  rm -f "${ROOT}/stalled" "${ROOT}/release"; touch "${ROOT}/hold"
  if [[ "$1" == resume ]]; then marker; else rm -f "${MARKER}"; fi
  take "$1" > "${ROOT}/holder.out" 2>&1 &
  HOLDER=$!
  while [[ ! -e "${ROOT}/stalled" ]] && (( i < 300 )) && kill -0 "${HOLDER}" 2>/dev/null; do sleep 0.1; i=$((i + 1)); done
  if [[ -e "${ROOT}/stalled" && -s "${LOCK}/pid" ]]; then HELD=yes; else HELD="no: $(cat "${ROOT}/holder.out")"; fi
}
# release — let the holder's read go on (it fails), and wait for the holder to end.
release() { touch "${ROOT}/release"; wait "${HOLDER}" || true; HOLDER=""; }

ALL=(restart resume ladder top)
prev=""
for h in "${ALL[@]}" restart; do
  hold "${h}"
  check "${h} takes the lock${prev:+ once ${prev} has ended}, and holds it" yes "${HELD}"
  if [[ -z "${prev}" || "${h}" != restart ]]; then
    marker   # so step-up --resume gets as far as its take
    for t in "${ALL[@]}"; do
      [[ "${t}" != "${h}" ]] || continue
      out="$(take "${t}")" && rc=0 || rc=$?
      check "while ${h} holds the lock, ${t} is refused at once" yes "$(refused "${t}" "${out}" "${rc}")"
    done
    # A by-hand step-up takes no lock: it gets past the top of step_up to its own read of the PRs.
    if [[ "${h}" == restart ]]; then
      : > "${ROOT}/calls.log"
      out="$(run step-up s1 no-pr)" || true
      check "while restart holds the lock, a by-hand step-up runs, reading s1's PRs" "yes|yes" \
        "$(has "could not list the PRs on story/s1" "${out}" | cut -c1-3)|$(has "pr list" "$(cat "${ROOT}/calls.log")" | cut -c1-3)"
    fi
  fi
  release
  check "once ${h} ends, the lock is gone" no "$(test -e "${LOCK}" && echo yes || echo no)"
  prev="${h}"
done

# A lock whose pid is dead is taken over; one whose pid file is empty (a take still writing it) is refused.
sh -c 'exit 0' & dead=$!; wait "${dead}" || true
for t in "${ALL[@]}"; do
  mkdir -p "${LOCK}"; echo "${dead}" > "${LOCK}/pid"; marker
  out="$(take "${t}")" && rc=0 || rc=$?
  got="taken"; [[ "$(refused "${t}" "${out}" "${rc}")" != yes ]] || got="refused: ${out}"
  check "${t} takes over a lock whose pid is dead" taken "${got}"
  check "${t} frees the lock it took over" no "$(test -e "${LOCK}" && echo yes || echo no)"
  rm -rf "${LOCK}"; mkdir -p "${LOCK}"; : > "${LOCK}/pid"; marker
  out="$(take "${t}")" && rc=0 || rc=$?
  check "${t} is refused by a lock whose pid file is empty" yes "$(refused "${t}" "${out}" "${rc}")"
  check "and leaves that lock as it was" "yes|" "$(test -d "${LOCK}" && echo yes)|$(cat "${LOCK}/pid")"
  rm -rf "${LOCK}"
done

[[ ${fails} -eq 0 ]] || { echo "${fails} failed"; exit 1; }
echo "all passed"
