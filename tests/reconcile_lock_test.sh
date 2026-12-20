#!/usr/bin/env bash
# reconcile_lock_test.sh — reconcile holds .swarm/reconcile.lock, taken as bash takes a board lock: a mkdir with a
# holder file naming a running pid. While a mkdir of this test's holds it, the binary's reconcile reads nothing,
# and goes on once it is freed; past SWARM_RECONCILE_WAIT it dies with the lock's line. Two reconciles at once run
# one at a time. A TERM to the one that holds it, or to the swarm.sh that runs it, kills its gh read and frees the
# lock, so the next takes it at once, with no stale lock to break.
# gh is a stub on PATH: the project's one story is in review with an open PR, so each reconcile reads it once.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

SWARM="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)/bin/swarm.sh"
ROOT="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${ROOT}" ] || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${ROOT}" && pwd -P)"
trap 'stop_groups "${ROOT}/groups"; stop_test_group; rm -rf "${ROOT}"' EXIT
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config"   # under its own root, so parallel runs share no ~/.claude
P="${ROOT}/proj"; LOCK="${P}/.swarm/reconcile.lock"
WAITS=300   # tenths of a second each wait for a step may take
fails=0

check() { # <name> <want> <got>
  if [[ "$3" == "$2" ]]; then echo "ok   $1"; else echo "FAIL $1: want '$2', got '$3'"; fails=$((fails + 1)); fi
}

# gh logs each call's start and end, so two reads at once show as two starts in a row. While ROOT/hang is there
# it writes its pid to ROOT/hung and hangs; otherwise it takes half a second and says the PR is open.
mkdir -p "${ROOT}/bin" "${P}/.claude/swarm" "${P}/docs/stories" "${P}/.swarm"
cat > "${ROOT}/bin/gh" <<STUB
#!/usr/bin/env bash
echo start >> "${ROOT}/reads"
if [[ -e "${ROOT}/hang" ]]; then echo "\$\$" > "${ROOT}/hung"; exec sleep 600; fi
sleep 0.5
echo end >> "${ROOT}/reads"
echo '{"state":"OPEN"}'
STUB
chmod +x "${ROOT}/bin/gh"
: > "${P}/.claude/swarm/config"; echo .swarm/ > "${P}/.gitignore"
printf '%s\n' --- "status: review" "kind: code" "prs: https://github.com/o/r/pull/1" --- "" "# s" > "${P}/docs/stories/s.md"
GIT=(git -c user.name=t -c user.email=t@t -c init.defaultBranch=main)
"${GIT[@]}" init -q "${P}"; "${GIT[@]}" -C "${P}" add -A; "${GIT[@]}" -C "${P}" commit -qm board

# start <name> [NAME=value...] — swarm.sh reconcile in a group of its own, its output in ROOT/<name>; its pid in PID.
start() {
  local out="${ROOT}/$1"; shift
  (cd "${P}" && in_new_group env -u HERDR_ENV -u SWARM_PROJECT PATH="${ROOT}/bin:${PATH}" "$@" bash "${SWARM}" reconcile > "${out}" 2>&1) &
  PID=$!
  group_record "${PID}" "${ROOT}/groups"
}
# ended <pid> — wait for it; its exit code in RC. Never in a $( ), whose shell has no such child.
ended() { RC=0; wait "$1" 2>/dev/null || RC=$?; }
# until_true <command...> — poll it until it is true, for WAITS tenths of a second at most; prints yes or no.
until_true() {
  local i
  for ((i = 0; i < WAITS; i++)); do
    if "$@" > /dev/null 2>&1; then echo yes; return; fi
    sleep 0.1
  done
  echo no
}
reads() { paste -sd, - < "${ROOT}/reads"; }
gone() { [[ ! -e "$1" ]]; }
dead() { ! kill -0 "$1"; }

# --- A mkdir holds the lock, its holder file naming this test, which runs.
: > "${ROOT}/reads"
mkdir "${LOCK}"; echo "$$ 2026-12-08T09:08:00Z" > "${LOCK}/holder"
start waits
check "with the lock held by a mkdir, the binary's reconcile starts" yes "$(until_true pgrep -g "${PID}" -f 'swarm reconcile')"
sleep 1
check "  ... waits, and reads nothing" "running||$$" \
  "$(kill -0 "${PID}" 2>/dev/null && echo running || echo ended)|$(reads)|$(cut -d' ' -f1 "${LOCK}/holder")"
rm "${LOCK}/holder"; rmdir "${LOCK}"
ended "${PID}"
check "  ... and runs once the lock is freed, letting go of it at its end" "0|start,end|yes" \
  "${RC}|$(reads)|$(until_true gone "${LOCK}")"

# --- Held past SWARM_RECONCILE_WAIT.
: > "${ROOT}/reads"
mkdir "${LOCK}"; echo "$$ 2026-12-08T09:08:00Z" > "${LOCK}/holder"
start held SWARM_RECONCILE_WAIT=1; ended "${PID}"
check "past SWARM_RECONCILE_WAIT, reconcile dies with the lock's line, having read nothing" \
  "1|swarm: board state: ${LOCK%.lock} is locked (${LOCK} is still there after 1s); if no swarm.sh is writing it, remove ${LOCK} and run this again|" \
  "${RC}|$(cat "${ROOT}/held")|$(reads)"
check "  ... and leaves the lock to its holder" "$$" "$(cut -d' ' -f1 "${LOCK}/holder")"
rm "${LOCK}/holder"; rmdir "${LOCK}"

# --- Two at once.
: > "${ROOT}/reads"
start one; one="${PID}"; start two
ended "${one}"; one="${RC}"; ended "${PID}"
check "two reconciles at once both run, one at a time" "0|0|start,end,start,end" "${one}|${RC}|$(reads)"

# --- A TERM while it holds the lock, in a gh read that hangs: to the binary, then to the swarm.sh that runs it.
# The next reconcile waits for no lock (SWARM_RECONCILE_WAIT=0) and finds no stale one.
for to in "the binary" "its swarm.sh"; do
  : > "${ROOT}/reads"; : > "${ROOT}/hang"; rm -f "${ROOT}/hung"
  start stopped
  check "a reconcile in a gh read holds the lock (TERM to ${to})" "yes|yes" "$(until_true test -s "${ROOT}/hung")|$([[ -s "${LOCK}/holder" ]] && echo yes)"
  if [[ "${to}" == "the binary" ]]; then
    kill -TERM "$(cut -d' ' -f1 "${LOCK}/holder")"; want="143|1"
  else
    kill -TERM "${PID}"; want="143|-"
  fi
  ended "${PID}"
  # A swarm.sh that was stopped is gone before its reconcile has said so.
  said="$(grep -c '^swarm: reconcile: stopped by SIGTERM$' "${ROOT}/stopped" || true)"; [[ "${to}" == "the binary" ]] || said=-
  check "  ... a TERM to ${to} stops it, frees the lock and kills the gh read" "${want}|yes|yes" \
    "${RC}|${said}|$(until_true gone "${LOCK}")|$(until_true dead "$(cat "${ROOT}/hung")")"
  rm "${ROOT}/hang"; : > "${ROOT}/reads"
  start next SWARM_RECONCILE_WAIT=0; ended "${PID}"
  check "  ... and the next runs at once, with no stale lock to break" "0|start,end|0" \
    "${RC}|$(reads)|$(grep -c 'board-lock' "${ROOT}/next" || true)"
done

[[ ${fails} -eq 0 ]] || { echo "${fails} failed"; exit 1; }
echo "all passed"
