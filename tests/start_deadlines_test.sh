#!/usr/bin/env bash
# start_deadlines_test.sh — `swarm.sh agent` with one read hung at a time ends within that read's bound:
# claude agents --json (require_listed, 30 s), herdr agent list (name_clash's 30 s, then
# require_claude's 10 s) and, for the lead's own start, herdr workspace list (the lead-agents
# workspace's 5 s). The hung stub writes its pid and then runs `exec sleep 600`, so the process the
# context kills is the stub itself. Each case checks that the start exits non-zero no sooner than the
# bound (the read was cut, not skipped) and no later than the bound plus 5 s, and that every hung stub's
# pid is gone afterwards. A start still running past that is killed, and the case fails.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

SWARM="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)/bin/swarm.sh"
tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${tmp}" ] || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
trap 'stop_test_group; rm -rf "${ROOT}"' EXIT
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config" CLAUDE_PROJECTS_DIR="${ROOT}/projects"
fails=0
check() { # <name> <want> <got>
  if [[ "$3" == "$2" ]]; then echo "ok   $1"; else echo "FAIL $1: want '$2', got '$3'"; fails=$((fails + 1)); fi
}

# The stubs read ROOT/hang, which names the one call that hangs, and ROOT/hangs, how many of its next
# calls hang; they log each call in ROOT/calls and each hung pid in ROOT/pids.
BIN="${ROOT}/bin"; mkdir -p "${BIN}" "${ROOT}/home"
cat > "${BIN}/herdr" <<EOF
#!/bin/sh
H="${ROOT}"
EOF
cat >> "${BIN}/herdr" <<'EOF'
# hang — while ROOT/hangs is over 0, take one from it, log this pid and become sleep 600.
hang() {
  k=$(cat "$H/hangs"); [ "$k" -gt 0 ] || return 0
  echo $((k - 1)) > "$H/hangs"; echo "$$" >> "$H/pids"; exec sleep 600
}
echo "$(date +%s) herdr $*" >> "$H/calls"
if [ "$1 $2" = "$(cat "$H/hang")" ]; then hang; fi
case "$1 $2" in
  "--version ") echo "herdr 0.9.5" ;;
  "agent list") echo '{"result":{"agents":[{"name":"lead","pane_id":"w:lead","agent_session":{"value":"sess-1"}}]}}' ;;
  "workspace list") echo '{"result":{"workspaces":[]}}' ;;
  "pane list") echo '{"result":{"panes":[]}}' ;;
  *) echo "herdr stub: no $*" >&2; exit 1 ;;
esac
EOF
cat > "${BIN}/claude" <<EOF
#!/bin/sh
H="${ROOT}"
EOF
cat >> "${BIN}/claude" <<'EOF'
# hang — while ROOT/hangs is over 0, take one from it, log this pid and become sleep 600.
hang() {
  k=$(cat "$H/hangs"); [ "$k" -gt 0 ] || return 0
  echo $((k - 1)) > "$H/hangs"; echo "$$" >> "$H/pids"; exec sleep 600
}
echo "$(date +%s) claude $*" >> "$H/calls"
if [ "claude $*" = "$(cat "$H/hang")" ]; then hang; fi
case "$*" in
  --version) echo "2.1.296 (Claude Code)" ;;
  "agents --json") echo '[{"sessionId":"sess-1"}]' ;;
  *) echo "claude stub: no $*" >&2; exit 1 ;;
esac
EOF
chmod +x "${BIN}/herdr" "${BIN}/claude"

P="${ROOT}/proj"
mkdir -p "${P}/.claude/swarm"; : > "${P}/.claude/swarm/config"
git -C "${P}" init -q
echo "brief" > "${ROOT}/brief.md"
# herdr's socket, for the lead's own start, bound by a relative name: its absolute path may pass the 104
# bytes a socket's path may have.
( cd "${ROOT}" || exit 1 && python3 -c 'import socket; socket.socket(socket.AF_UNIX).bind("sock")' )

# hung <name> <call> <n> <bound> [env...] — `swarm.sh agent t <name>` as a conductor, from the project
# in herdr pane w:lead, with the first <n> calls of <call> hung. Checks its exit, its time against
# <bound> and the hung pids.
hung() {
  local name="$1" call="$2" bound="$4" pid rc=0 start took p left=""
  echo "${call}" > "${ROOT}/hang"; echo "$3" > "${ROOT}/hangs"; : > "${ROOT}/pids"; : > "${ROOT}/calls"; shift 4
  start="${SECONDS}"
  ( cd "${P}" || exit 1 && exec env -u SWARM_PROJECT HERDR_ENV=1 HERDR_WORKSPACE_ID=w HERDR_PANE_ID=w:lead \
      PATH="${BIN}:${PATH}" HOME="${ROOT}/home" SWARM_SLEEP_SCALE=0.01 "$@" \
      bash "${SWARM}" agent t "${name}" "${P}" conduct "${ROOT}/brief.md" > "${ROOT}/${name}.out" 2>&1 ) &
  pid=$!
  while ps -p "${pid}" > /dev/null 2>&1 && ((SECONDS - start <= bound + 5)); do sleep 0.2; done
  if ps -p "${pid}" > /dev/null 2>&1; then
    kill "${pid}" 2>/dev/null || true
    rc=running
  fi
  local waited=0
  wait "${pid}" 2>/dev/null || waited=$?
  [[ "${rc}" == running ]] || rc="${waited}"
  took=$((SECONDS - start))
  check "${call} hung: swarm.sh agent exits non-zero" nonzero "$([[ "${rc}" != 0 && "${rc}" != running ]] && echo nonzero || echo "${rc}")"
  check "${call} hung: it ends within ${bound} s plus 5 s, and not before ${bound} s" yes \
    "$( ((took >= bound - 1 && took <= bound + 5)) && echo yes || echo "no, took ${took} s")"
  check "${call} hung: the stub was started" yes "$([[ -s "${ROOT}/pids" ]] && echo yes || echo no)"
  while read -r p; do
    if ps -p "${p}" > /dev/null 2>&1; then left+=" ${p}"; kill "${p}" 2>/dev/null || true; fi
  done < "${ROOT}/pids"
  check "${call} hung: every hung stub's pid is gone afterwards" "" "${left}"
  [[ ${fails} -eq 0 ]] || sed "s/^/    /" "${ROOT}/${name}.out" "${ROOT}/calls"
}

# require_listed's read of the lead pane's session: cut at 30 s, and the start dies on it.
hung listed "claude agents --json" 1 30
# name_clash's list (30 s), which reads as none, then require_claude's (10 s), which skips the session
# check; the later lists answer, and the stub's refusal of tab create ends the start.
hung clash "agent list" 2 40
# The lead's own start: its workspace label's list, before the entry (SWARM_LEAD_HERDR_WAIT, 5 s), then the
# lead-agents workspace's (5 s), so the pane opens in w instead; the stub's refusal of tab create ends
# the start.
hung leadstart "workspace list" 2 10 HERDR_SOCKET_PATH="${ROOT}/sock"

[[ ${fails} -eq 0 ]] || { echo "${fails} failed"; exit 1; }
echo "all passed"
