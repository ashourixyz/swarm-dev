# shellcheck shell=bash
# diff_fixtures_hook_stop.sh — tests/diff_run.sh's fixtures for hooks/lead-stop.sh on a Stop in the
# lead's session, run as hooks.json runs it with the event's JSON on stdin. The hook runs from a plugin
# copy of the tree (its hooks/ and .claude-plugin/plugin.json) whose bin/swarm.sh is a stub, so neither
# tree runs swarm.sh's own frame and the run times the hook alone. The stub logs each call it gets
# to ${ROOT}/swarm-calls, a file the run compares. With a cold cache the hook reads next's step and
# keeps it in .swarm/lead/stop-step. With a kept step it reads none: the step's builder running allows
# the stop, and none running blocks it. A story written after the kept step makes it read the step
# again. stop_hook_active allows the stop and calls nothing. So does a Stop in an agent's session, the
# early exit every agent's Stop takes. diff_run.sh sources this file by a glob; its header says what a
# fixture sets.
# shellcheck disable=SC2034,SC2016 # diff_run.sh reads the FX_ settings; sh expands the commands' $1 $2 $3

# stop_lead <next> [<agent>] — the lead's session in herdr on a project at ${ROOT}/proj with an empty
# config, a board dated 2020, and a builder pane in tab epic: the plugin copy, the stub swarm.sh whose
# _step prints <next>, a herdr stub whose agent list runs <agent> in that pane (none when it is not
# given), and the command, lead-stop.sh as hooks.json runs it on a Stop. CLAUDE_PROJECT_DIR names the
# project, as Claude Code sets it for each hook it runs. In a tree with _lead-stop's marker it first
# runs binary_path, which builds a git checkout's <tree>/swarm and in a tree with no .git checks make
# test's SWARMDEV_BIN, and hands the hook that binary in FX_ENV: the plugin copy holds none, and
# speed_run.sh passes on no SWARMDEV_BIN. A build that fails fails the fixture. An older tree builds
# nothing: its hook has no Go path. SWARM_SLEEP_SCALE=1 gives the hook its own 45 s deadline, which a
# slow machine's run never reaches. FX_TIMEOUT is hooks.json's 60 s for lead-stop.sh.
stop_lead() {
  local bin="" p="${ROOT}/plugin" agents=""
  if [[ -f "${TREE}/bin/ported/_lead-stop" ]]; then
    bin="$( [[ ! -e "${TREE}/.git" ]] || unset SWARMDEV_BIN; bash -c 'source "$1/bin/lib/binary.sh" && binary_path "$1"' _ "${TREE}" )"
  fi
  mkdir -p "${p}/hooks" "${p}/bin" "${p}/.claude-plugin" "${ROOT}/proj/.claude/swarm" "${ROOT}/proj/.swarm/state" \
    "${ROOT}/proj/docs/stories" "${ROOT}/proj/docs/epics"
  cp "${TREE}/hooks/lead-stop.sh" "${TREE}/hooks/lead-session.sh" "${p}/hooks/"
  # lead-session.sh's lead_project finds the binary with binary.sh's binary_find, in a tree that has _lead-project.
  [[ ! -f "${TREE}/bin/ported/_lead-project" ]] || { mkdir -p "${p}/bin/lib"; cp "${TREE}/bin/lib/binary.sh" "${p}/bin/lib/"; }
  cp "${TREE}/.claude-plugin/plugin.json" "${p}/.claude-plugin/"
  git -C "${ROOT}/proj" init -q
  : > "${ROOT}/proj/.claude/swarm/config"
  printf 'w1:p1 builder\n' > "${ROOT}/proj/.swarm/state/epic"
  printf '%s\n' "$1" > "${ROOT}/next"
  # The stub prints with builtins only, so it starts nothing the command could be charged for.
  cat > "${p}/bin/swarm.sh" <<STUB
#!/usr/bin/env bash
printf '%s\n' "\$*" >> "${ROOT}/swarm-calls"
case "\$1 \${2:-}" in
  "config lead_stop") echo on ;;
  "config board_dir") echo "${ROOT}/proj/docs" ;;
  "_step "*) IFS= read -r line < "${ROOT}/next"; printf '%s\nwhy\n' "\${line}" ;;
  *) exit 1 ;;
esac
STUB
  chmod +x "${p}/bin/swarm.sh"
  [[ -z "${2:-}" ]] || agents="{\"name\": \"$2\", \"pane_id\": \"w1:p1\", \"agent_status\": \"working\"}"
  printf '#!/bin/sh\necho %s\n' "'{\"result\": {\"agents\": [${agents}]}}'" > "${ROOT}/herdr-stub"
  chmod +x "${ROOT}/herdr-stub"
  touch -t 202001010000 "${ROOT}/proj/docs/stories" "${ROOT}/proj/docs/epics"
  stop_json false
  FX_HERDR="${ROOT}/herdr-stub" FX_CWD="${ROOT}/proj" FX_TIMEOUT=60
  FX_ENV=(HERDR_ENV=1 SWARM_SLEEP_SCALE=1 "CLAUDE_PROJECT_DIR=${ROOT}/proj")
  [[ -z "${bin}" ]] || FX_ENV+=("SWARMDEV_BIN=${bin}")
  FX_CMD=(sh -c '"$1/hooks/lead-stop.sh"' _ "${p}")
}

# stop_json <stop_hook_active> — the Stop event's JSON, the command's stdin.
stop_json() {
  printf '{"hook_event_name": "Stop", "session_id": "sess-1", "cwd": "%s", "stop_hook_active": %s}\n' \
    "${ROOT}/proj" "$1" > "${ROOT}/hook.json"
  FX_STDIN="${ROOT}/hook.json"
}

# stop_kept <line> — keep <line> as the step read just now: the command writes .swarm/lead/stop-step
# with sh's printf, a builtin, right before the hook runs, so the kept step is fresh however long ago
# the fixture was built (speed_run.sh copies a root with its times).
stop_kept() {
  mkdir -p "${ROOT}/proj/.swarm/lead"
  FX_CMD=(sh -c 'printf "%s\n" "$2" > "$3" && exec "$1/hooks/lead-stop.sh"' _ "${ROOT}/plugin" "$1" \
    "${ROOT}/proj/.swarm/lead/stop-step")
}

# stop_block <line> — the block decision naming <line>, the line a blocked fixture's stdout holds.
stop_block() {
  FX_EXPECT="{\"decision\": \"block\", \"reason\": \"next says: $1. Start it now, or tell the user why it cannot start.\"}"
}

# A cold cache: no kept step, so the hook reads next's step, keeps it, and blocks, as no builder runs.
fx_hook_stop() {
  stop_lead "story s1"
  stop_block "story s1"
  FX_CALLS=("herdr agent list")
}
# A kept step whose builder runs: the hook reads no step and allows the stop.
fx_hook_stop_kept() {
  stop_lead "plan-epic not-read" s1
  stop_kept "story s1"
  FX_CALLS=("herdr agent list")
}
# A kept step whose builder does not run: the hook reads no step and blocks on the kept one.
fx_hook_stop_kept_blocked() {
  stop_lead "plan-epic not-read"
  stop_kept "story s1"
  stop_block "story s1"
  FX_CALLS=("herdr agent list")
}
# A story written after the kept step: the hook reads next's step again and blocks on the new one.
fx_hook_stop_board_newer() {
  stop_lead "story s2"
  stop_kept "story s1"
  printf -- '---\nstatus: ready\n---\n' > "${ROOT}/proj/docs/stories/s2.md"
  touch -t 209901010000 "${ROOT}/proj/docs/stories/s2.md"
  stop_block "story s2"
  FX_CALLS=("herdr agent list")
}
# stop_hook_active: the turn was blocked once already, so the hook allows the stop and calls nothing.
fx_hook_stop_active() {
  stop_lead "story s1"
  stop_json true
}
# An agent's session (SWARM_AGENT): no lead, so the hook allows the stop and calls nothing.
fx_hook_stop_agent() {
  stop_lead "story s1"
  FX_ENV+=(SWARM_AGENT=builder-s1)
}
