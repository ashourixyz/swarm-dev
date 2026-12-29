# shellcheck shell=bash
# diff_fixtures_agent_state.sh — tests/diff_run.sh's fixtures for the paths of hooks/agent-state.sh that
# tests/diff_fixtures_hooks.sh (working, idle) and tests/diff_fixtures_hook_idle.sh (idle's Stop, a
# nested Stop, a cleared SessionStart with its marker, no binary, a stale one) leave out: blocked on a
# permission Notification, SessionEnd's clear (the pane's own session leaves the marker, a nested one
# leaves none) and its release (on logout and prompt_input_exit, none on another reason), a clear with
# no marker, a state word the hook does not know, a SWARM_RESUME that is no file, input that is no JSON,
# a resume file whose last line has no LF, and padded fields, which the hook's read strips: each
# reports as its unpadded twin. Each runs as hooks.json runs the hook (through sh, its JSON on stdin)
# in a builder's pane, built by idle_agent (tests/diff_fixtures_hook_idle.sh), so each tree's hook
# finds the binary as it does there. After the hook, the command prints the argv file and whether the
# .clearing marker is there, with builtins only, so a move of --resume and a left marker are in the
# streams. The herdr call is the hook's own `&` job, so a fixture that makes it names it in FX_CALLS.
# diff_run.sh sources this file by a glob; its header says what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# state_agent <state> <json> — idle_agent's pane with the hook run as `agent-state.sh <state>`, then
# the argv file's lines and marker (or no-marker) printed by the same sh.
state_agent() {
  idle_agent "$2"
  # shellcheck disable=SC2016 # sh expands these, as Claude Code's own sh does
  FX_CMD=(sh -c '"${CLAUDE_PLUGIN_ROOT}/hooks/agent-state.sh" "$1"
if [ -f "${SWARM_RESUME}" ]; then
  while IFS= read -r l || [ -n "${l}" ]; do printf "argv %s\n" "${l}"; done < "${SWARM_RESUME}"
fi
if [ -e "${SWARM_RESUME%.argv}.clearing" ]; then echo marker; else echo no-marker; fi' _ "$1")
}

# state_end <reason> [json event] [json session] — a SessionEnd of reason <reason>, released as hooks.json's
# `release` runs it. state_start <source> likewise for a SessionStart of session sess-2.
state_end() { state_agent release "{\"hook_event_name\": \"${2:-SessionEnd}\", \"session_id\": \"${3:-sess-1}\", \"reason\": \"$1\"}"; }
state_start() { state_agent idle "{\"hook_event_name\": \"SessionStart\", \"session_id\": \"sess-2\", \"source\": \"$1\"}"; }

fx_state_blocked() {
  state_agent blocked '{"hook_event_name": "Notification", "session_id": "sess-1", "notification_type": "permission_prompt"}'
  FX_CALLS=("herdr pane report-agent")
  hook_reported blocked
}
fx_state_end_clear() { state_end clear; FX_EXPECT=marker; }
fx_state_end_clear_nested() { state_end clear SessionEnd nested-9; }
fx_state_start_clear_no_marker() { state_start clear; }
fx_state_release_logout() { state_end logout; FX_CALLS=("herdr pane release-agent"); }
fx_state_release_prompt_input_exit() { state_end prompt_input_exit; FX_CALLS=("herdr pane release-agent"); }
fx_state_release_other() { state_end other; }
fx_state_unknown_word() { state_agent bogus '{"hook_event_name": "Stop", "session_id": "sess-1"}'; }
fx_state_resume_not_file() {
  state_agent idle '{"hook_event_name": "Stop", "session_id": "sess-1"}'
  FX_ENV+=("SWARM_RESUME=${ROOT}/no-such.argv")
}
fx_state_not_json() { state_agent idle 'this is not json'; }
fx_state_resume_no_lf() {
  state_agent idle '{"hook_event_name": "Stop", "session_id": "sess-1"}'
  printf 'claude\n--resume\nsess-1' > "${ROOT}/resume.argv"
  FX_CALLS=("herdr pane report-agent")
}

# Padded fields, as JSON text, so the \t is the JSON escape for a tab: the hook's read strips them.
fx_state_padded_id() { state_end logout SessionEnd ' sess-1 '; FX_CALLS=("herdr pane release-agent"); }
fx_state_padded_event() { state_end clear '\tSessionEnd\t'; }
fx_state_padded_source() {
  state_start '\tclear\t'
  printf 'sess-1\n' > "${ROOT}/resume.clearing"
  FX_CALLS=("herdr pane report-agent")
  FX_EXPECT="argv sess-2"
}
fx_state_padded_reason() { state_end '\tlogout\t'; FX_CALLS=("herdr pane release-agent"); }
