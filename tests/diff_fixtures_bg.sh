# shellcheck shell=bash
# diff_fixtures_bg.sh — tests/diff_run.sh's fixtures for bg_running (bin/lib/agents.sh): whether a
# builder's Claude session waits on a background task of its own, read from its transcript, and
# the sign hold's cap (internal/stall's SignHeld). A base tree runs panes.py's bg_running in an inline Python program; a head tree with
# the binary's _bg-running entry (its marker under bin/ported/) runs that. Each wait fixture runs
# `swarm.sh wait --stall bg 1` on stall_scene's builder bg (tests/diff_fixtures_stall_scene.sh), 46
# minutes quiet: past stall_minutes (30, the default), so the wait asks bg_running. A task that counts
# keeps the builder busy (exit 1); with none it stalls (exit 3). git reads no global or system config,
# so the signer probe says clear and holds no stall. diff_run.sh sources this file, and every other
# tests/diff_fixtures_*.sh, by a glob; its header says what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings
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

# bg_call <tool_use id> <minutes ago> <command> — a Bash tool call run in the background.
bg_call() {
  printf '{"type":"assistant","timestamp":"%s","message":{"content":[{"type":"tool_use","id":"%s","name":"Bash","input":{"command":"%s","run_in_background":true}}]}}' \
    "$(bg_at "$2")" "$1" "$3"
}

# bg_launch <tool_use id> <task id> <minutes ago> [<output file>] — its launch result, as Claude Code
# logs it; with <output file>, its text names it.
bg_launch() {
  local text="Command running in background with ID: $2"
  [[ -z "${4:-}" ]] || text+=". Output is being written to: $4. You will be notified when it completes"
  printf '{"type":"user","timestamp":"%s","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"%s","content":"%s"}]},"toolUseResult":{"stdout":"","backgroundTaskId":"%s"}}' \
    "$(bg_at "$3")" "$1" "${text}" "$2"
}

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

# A background test run that a notification with a status ended: no task, so the builder stalls.
fx_bg_running_notified() {
  bg_scene
  bg_log "$(bg_call t2 60 'make test JOBS=4')" "$(bg_launch t2 b2 60)" \
    "$(printf '{"type":"user","timestamp":"%s","message":{"role":"user","content":"<task-notification>\\n<task-id>b2</task-id>\\n<status>completed</status>\\n</task-notification>"}}' "$(bg_at 50)")"
}

# One with no notification whose output file the command's own shell holds open: it counts, so busy.
fx_bg_running_held() {
  bg_scene
  mkdir -p "${ROOT}/tasks"; : > "${ROOT}/tasks/b2.output"
  bg_log "$(bg_call t2 60 'make test JOBS=4')" "$(bg_launch t2 b2 60 "${ROOT}/tasks/b2.output")"
  # The shell holds the file on fd 9 while the wait runs, and the wait itself gets it closed.
  # shellcheck disable=SC2016 # the bash -c script expands these, not this shell
  FX_CMD=(bash -c 'exec 9>> "$1"; shift; "$@" 9>&-; rc=$?; exec 9>&-; exit "${rc}"' _ "${ROOT}/tasks/b2.output" "${FX_CMD[@]}")
}

# The same task with no process holding its output file: it has ended unnotified, so the builder stalls.
fx_bg_running_unheld() {
  bg_scene
  mkdir -p "${ROOT}/tasks"; : > "${ROOT}/tasks/b2.output"
  bg_log "$(bg_call t2 60 'make test JOBS=4')" "$(bg_launch t2 b2 60 "${ROOT}/tasks/b2.output")"
}

# An async subagent launched 60 minutes ago with no end: it counts, so busy.
fx_bg_running_async() {
  bg_scene
  bg_log "$(bg_tool a2 Task 60)" "$(bg_result a2 60 '{"status":"async_launched","agentId":"ag2"}')"
}

# A Monitor's task launched 60 minutes ago with no end: it counts, so busy.
fx_bg_running_monitor() {
  bg_scene
  bg_log "$(bg_tool m2 Monitor 60)" "$(bg_result m2 60 '{"taskId":"mon2"}')"
}

# A task-list tool's taskId (TaskUpdate) gets no notification and is no task: the builder stalls.
fx_bg_running_task_update() {
  bg_scene
  bg_log "$(bg_tool u2 TaskUpdate 60)" "$(bg_result u2 60 '{"taskId":"7","success":true}')"
}

# A background swarm.sh watch launched 200 minutes ago, past 3 x stall_minutes: a wait counts at any
# age, so busy.
fx_bg_running_wait_past_cap() {
  bg_scene
  bg_log "$(bg_call t2 200 'unset GITHUB_TOKEN; swarm.sh watch --epic e1 2>&1')" "$(bg_launch t2 b2 200)"
}

# Any other task launched 95 minutes ago, past 3 x stall_minutes (90): it no longer counts, so the
# builder stalls.
fx_bg_running_old() {
  bg_scene
  bg_log "$(bg_call t2 95 'node server.js')" "$(bg_launch t2 b2 95)"
}

# A launch on a sidechain entry (a subagent's own) is not the session's: the builder stalls.
fx_bg_running_sidechain() {
  bg_scene
  bg_log "$(bg_call t2 60 'make test JOBS=4' | sed 's/^{/{"isSidechain":true,/')" \
    "$(bg_launch t2 b2 60 | sed 's/^{/{"isSidechain":true,/')"
}

# The sign hold's cap: bg is 100 minutes quiet, between 3 and 4 x stall_minutes, with no background task,
# and its worktree holds work its ssh signer cannot sign (ssh-add, a stub first on PATH, lists no key).
# Past 3 x stall_minutes the probe is not asked, so the builder stalls; were the cap 4 it would be
# asked, say blocked, and hold the stall.
fx_bg_running_sign_cap() {
  bg_scene 100
  bg_log
  git -C "${SCENE_WT}" config commit.gpgsign true
  git -C "${SCENE_WT}" config gpg.format ssh
  git -C "${SCENE_WT}" config user.signingkey 'key::ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIBuilderBuilderBuilderBuilderBuilderBuilder0'
  printf '#!/bin/sh\nexit 1\n' > "${SCENE_BIN}/ssh-add"
  chmod +x "${SCENE_BIN}/ssh-add"
}

# For tests/nopy_list.txt: `swarm.sh _bg-running` on a transcript with a background swarm.sh wait past
# the cap, with stdout, stderr and the exit status dropped. A tree with no bin/ported/_bg-running runs
# nothing, so both trees match; tests/nopy_test.sh reads that the entry starts no python3.
fx_bg_running_body() {
  bg_scene
  bg_log "$(bg_call t2 200 'swarm.sh watch --epic e1')" "$(bg_launch t2 b2 200)"
  if tree_runs "${TREE}" _bg-running; then
    FX_CMD=(bash -c '"$@" > /dev/null 2>&1; exit 0' _ bash "${TREE}/bin/swarm.sh" _bg-running \
      "${SCENE_PROJ}/.swarm/agents.tsv" bg "${ROOT}/s/projects" 30)
  else
    FX_CMD=(true)
  fi
  FX_CALLS=()
}
