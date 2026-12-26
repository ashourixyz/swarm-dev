# shellcheck shell=bash
# diff_fixtures_hook_idle.sh — tests/diff_run.sh's fixtures for hooks/agent-state.sh idle in a
# builder's pane, run as hooks.json runs it with the event's JSON on stdin. Each is decided by the
# swarm binary's _agent-idle. A Stop of the pane's own session reports idle to herdr in the
# background. A Stop of a nested session reports nothing. A cleared session's SessionStart, with the
# marker its SessionEnd left, moves the argv to the new session, which reports idle. Two more run the
# Stop with no binary and with a stale one (no _agent-idle), which report nothing and exit 0.
# diff_run.sh sources this file by a glob; its header says what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# idle_agent <json> — a builder's pane whose resume argv names session sess-1, a herdr stub that takes
# every call, and the command: agent-state.sh idle as hooks.json runs it, <json> its stdin. It sets
# CLAUDE_PLUGIN_ROOT itself, as speed_run.sh sets none. In a tree with _agent-idle's marker it first
# runs binary_path: a git checkout builds <tree>/swarm, which its hook finds itself, and a tree with no
# .git only checks make test's SWARMDEV_BIN, which the hook is then handed in FX_ENV, since speed_run.sh
# passes on none. A build that fails fails the fixture. An older tree (a base from before the marker, or
# v0.31.2, the stage run's, which has no bin/lib/binary.sh) builds nothing: its hook has no Go path.
# FX_TIMEOUT is hooks.json's 30 s for agent-state.sh.
idle_agent() {
  local bin=""
  if [[ -f "${TREE}/bin/ported/_agent-idle" ]]; then
    bin="$( [[ ! -e "${TREE}/.git" ]] || unset SWARMDEV_BIN; bash -c 'source "$1/bin/lib/binary.sh" && binary_path "$1"' _ "${TREE}" )"
  fi
  printf 'claude\n--resume\nsess-1\n--name\nbuilder a\n' > "${ROOT}/resume.argv"
  printf '#!/bin/sh\nexit 0\n' > "${ROOT}/herdr-stub"; chmod +x "${ROOT}/herdr-stub"
  printf '%s\n' "$1" > "${ROOT}/hook.json"
  FX_STDIN="${ROOT}/hook.json" FX_HERDR="${ROOT}/herdr-stub" FX_TIMEOUT=30
  FX_ENV=("CLAUDE_PLUGIN_ROOT=${TREE}" SWARM_AGENT=builder-a HERDR_PANE_ID=w1:p1 "SWARM_RESUME=${ROOT}/resume.argv")
  [[ -z "${bin}" || -e "${TREE}/.git" ]] || FX_ENV+=("SWARMDEV_BIN=${bin}")
  # shellcheck disable=SC2016 # sh expands CLAUDE_PLUGIN_ROOT, as Claude Code's own sh does
  FX_CMD=(sh -c '"${CLAUDE_PLUGIN_ROOT}/hooks/agent-state.sh" idle')
}

fx_hook_idle() {
  idle_agent '{"hook_event_name": "Stop", "session_id": "sess-1", "stop_hook_active": false}'
  FX_CALLS=("herdr pane report-agent")
}
fx_hook_idle_nested() { idle_agent '{"hook_event_name": "Stop", "session_id": "nested-9", "stop_hook_active": false}'; }
fx_hook_idle_cleared() {
  idle_agent '{"hook_event_name": "SessionStart", "source": "clear", "session_id": "sess-2"}'
  printf 'sess-1\n' > "${ROOT}/resume.clearing"
  FX_CALLS=("herdr pane report-agent")
}
# No binary, or a stale one, reports nothing: fx_hook_idle's report is no call these must make.
fx_hook_idle_no_binary() { fx_hook_idle; FX_CALLS=(); FX_ENV+=("SWARMDEV_BIN=${ROOT}/no-such-swarm"); }
# A binary from before _agent-idle: it says so on stderr and exits 2, as cmd/swarm's run does.
fx_hook_idle_stale() {
  fx_hook_idle
  FX_CALLS=()
  cat > "${ROOT}/stale-swarm" <<'STALE'
#!/bin/sh
echo "swarm: the binary has no command '$1'" >&2
exit 2
STALE
  chmod +x "${ROOT}/stale-swarm"
  FX_ENV+=("SWARMDEV_BIN=${ROOT}/stale-swarm")
}
