# shellcheck shell=bash
# diff_fixtures_bg.sh — tests/speed_run.sh's fixtures for bg_running (bin/lib/agents.sh): whether a
# builder's Claude session waits on a background task of its own, read from its transcript, and
# the sign hold's cap (internal/stall's SignHeld). A base tree runs panes.py's bg_running in an inline Python program; a head tree with
# the binary's _bg-running entry (its marker under bin/ported/) runs that. Each wait fixture runs
# `swarm.sh wait --stall bg 1` on stall_scene's builder bg (tests/diff_fixtures_stall_scene.sh), 46
# minutes quiet: past stall_minutes (30, the default), so the wait asks bg_running. A task that counts
# keeps the builder busy (exit 1); with none it stalls (exit 3). git reads no global or system config,
# so the signer probe says clear and holds no stall. speed_run.sh sources this file, and every other
# tests/diff_fixtures_*.sh, by a glob; its header says what a fixture sets.
# shellcheck disable=SC2034 # speed_run.sh reads the FX_ settings
# shellcheck source=tests/diff_fixtures_stall_scene.sh
source "$(dirname "${BASH_SOURCE[0]}")/diff_fixtures_stall_scene.sh"

# bg_at <minutes> — that long ago as a transcript timestamp (UTC, Z).
bg_at() { perl -MPOSIX -e 'print strftime("%Y-%m-%dT%H:%M:%S.000Z", gmtime(time - 60 * shift))' "$1"; }

# bg_scene [<minutes quiet>] — stall_scene's builder bg, quiet 46 minutes unless given, and the wait on
# it. BG_TOOL is the scene's last own work, a tool call, which bg_log puts last in the session log.
bg_scene() {
  stall_scene "${ROOT}/s" bg "${1:-46}"
  BG_TOOL="$(cat "${SCENE_LOG}")"
  : > "${ROOT}/gitconfig"
  FX_HERDR="${SCENE_BIN}/herdr"
  FX_CWD="${SCENE_PROJ}"
  FX_ENV=("${SCENE_ENV[@]}" "PATH=${SCENE_BIN}:${PATH}" "GIT_CONFIG_GLOBAL=${ROOT}/gitconfig" GIT_CONFIG_NOSYSTEM=1)
  # The tree's binary is built here, where a git checkout builds it, so the command does not spend its
  # time, or a line on stderr, on the build.
  bash -c 'source "$2" && binary_path "$1"' _ "${TREE}" "$(tree_binary_sh "${TREE}")" > /dev/null 2>&1 || true
  # The wait, then the epoch second its pane record ends on becomes <epoch>, as it differs between runs.
  cat > "${ROOT}/wait.sh" <<'WAIT'
#!/usr/bin/env bash
rc=0; bash "$1" wait --stall bg 1 || rc=$?
perl -pi -e 's/\t\d+\t$/\t<epoch>\t/' .swarm/panes/bg
exit "${rc}"
WAIT
  FX_CMD=(bash "${ROOT}/wait.sh" "${TREE}/bin/swarm.sh")
  FX_CALLS=("herdr pane process-info --pane w:7")
}

# bg_log <line>... — the session log: these lines, then the scene's tool call.
bg_log() { printf '%s\n' "$@" "${BG_TOOL}" > "${SCENE_LOG}"; }

# bg_tool <tool_use id> <name> <minutes ago> — an assistant entry calling tool <name>.
bg_tool() {
  printf '{"type":"assistant","timestamp":"%s","message":{"content":[{"type":"tool_use","id":"%s","name":"%s","input":{}}]}}' \
    "$(bg_at "$3")" "$1" "$2"
}

# bg_result <tool_use id> <minutes ago> <toolUseResult JSON> — a tool result entry for it.
bg_result() {
  printf '{"type":"user","timestamp":"%s","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"%s","content":"ok"}]},"toolUseResult":%s}' \
    "$(bg_at "$2")" "$1" "$3"
}

# A Monitor's task launched 60 minutes ago with no end: it counts, so busy.
fx_bg_running_monitor() {
  bg_scene
  bg_log "$(bg_tool m2 Monitor 60)" "$(bg_result m2 60 '{"taskId":"mon2"}')"
}
