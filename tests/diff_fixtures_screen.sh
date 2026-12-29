# shellcheck shell=bash
# diff_fixtures_screen.sh — tests/diff_run.sh's fixtures for the two reads of one pane's screen:
# pane_clear (bin/lib/agents.sh), which tell runs on an agent listed waiting, and usage_state, which
# wait runs on an agent that settled. Each runs `swarm.sh tell b1 nudge <file>` or `swarm.sh wait b1 0`
# in a project with one Claude agent, b1 in pane w:9, under a claude stub (tests/claude_stub.sh) that
# lists its session waiting on a dialog, and a herdr stub that lists b1 blocked, gives a screen for
# its pane read, and takes every prompt and key. So the refusal tell prints for each why clause, the
# tell a clear box lets through, and the key wait sends the usage-limit dialog are compared between
# two trees: a base whose functions run their inline Python program, and a head that runs the
# binary's _pane-clear and _usage-limit entries. The screens are tests/fixtures/panes', with the
# waiting line and a suggestion in the box added here. diff_run.sh sources this file, and every other
# tests/diff_fixtures_*.sh, by a glob; its header says what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# SCREEN_FIXTURES: the pane screens written by hand from Claude Code's own text.
SCREEN_FIXTURES="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)/fixtures/panes"
# SCREEN_STUB: tests/claude_stub.sh, the claude every fixture here runs.
SCREEN_STUB="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)/claude_stub.sh"
# SCREEN_WAITING: Claude Code waiting out the limit by itself, after the dialog's second option.
SCREEN_WAITING='⏺ Working on it.\n\n⚠ Usage limit reached · limit resets 3pm\n  Continuing shortly\n'
# SCREEN_SUGGESTION: a suggestion Claude Code shows in an empty box, which reads as typed.
SCREEN_SUGGESTION='⏺ Done.\n\n────────\n> Try "carry on where you stopped"\n────────\n  ? for shortcuts\n'

# screen_project <screen> — the project, its agent b1, the stubs and the screen herdr gives for b1's
# pane: a file in tests/fixtures/panes, or printf text. The tree's binary is built here, where a git
# checkout builds it, so the command does not build it. A fixture then sets FX_CMD and FX_CALLS.
screen_project() {
  P="${ROOT}/proj"
  mkdir -p "${P}/.claude/swarm" "${P}/docs/stories" "${P}/.swarm/state" "${ROOT}/bin"
  git -C "${P}" init -q
  : > "${P}/.claude/swarm/config"
  echo "w:9 b1" > "${P}/.swarm/state/b1"
  printf '2026-10-27\tcode\tb1\tclaude\topus\thigh\tsb\n' > "${P}/.swarm/agents.tsv"
  echo 'carry on with the brief' > "${ROOT}/msg"
  echo '[{"sessionId": "sb", "status": "waiting", "waitingFor": "dialog open"}]' > "${ROOT}/claude.json"
  cp "${SCREEN_STUB}" "${ROOT}/bin/claude"
  # shellcheck disable=SC2059 # <screen> is printf text
  if [[ -f "${SCREEN_FIXTURES}/$1" ]]; then cp "${SCREEN_FIXTURES}/$1" "${ROOT}/screen"; else printf "$1" > "${ROOT}/screen"; fi
  { printf '#!/bin/sh\nF=%q\n' "${ROOT}"
    cat <<'STUB'
case "$1 $2" in
  "agent list") echo '{"result":{"agents":[{"name":"b1","agent_status":"blocked","pane_id":"w:9"}]}}' ;;
  "agent get") echo '{"result":{"agent":{"agent_status":"blocked"}}}' ;;
  "agent read") cat "$F/screen" ;;
  "agent prompt") echo '{"result":{"agent":{"agent_status":"working"}}}' ;;
  *) echo '{"result":{}}' ;;
esac
STUB
  } > "${ROOT}/herdr-stub"
  chmod +x "${ROOT}/herdr-stub" "${ROOT}/bin/claude"
  bash -c 'source "$2" && binary_path "$1"' _ "${TREE}" "$(tree_binary_sh "${TREE}")" > /dev/null 2>&1 || true
  FX_CWD="${P}"; FX_HERDR="${ROOT}/herdr-stub"
  FX_ENV=("PATH=${ROOT}/bin:${PATH}" "CLAUDE_STUB_AGENTS=${ROOT}/claude.json" HERDR_ENV=1)
}

# screen_tell <screen> — tell b1 a nudge over <screen>: refused with what the pane shows, or told. A
# tell that went leaves its time in nanoseconds in .swarm/tells/b1.nudge.sent, which differs between
# two runs: the command writes it as <ns>, keeping tell's exit.
screen_tell() {
  screen_project "$1"
  # shellcheck disable=SC2016 # the inner bash expands $1 and $2
  FX_CMD=(bash -c 'rc=0; bash "$1" tell b1 nudge "$2" || rc=$?; f=.swarm/tells/b1.nudge.sent
[ ! -f "$f" ] || echo "<ns>" > "$f"; exit "${rc}"' _ "${TREE}/bin/swarm.sh" "${ROOT}/msg")
  FX_CALLS=("herdr agent list" "herdr agent read w:9")
}

# screen_wait <screen> — wait on b1 with no time left: settle takes its waiting session at once, so
# wait reads the pane once for the usage limit and ends.
screen_wait() {
  screen_project "$1"
  FX_CMD=(bash "${TREE}/bin/swarm.sh" wait b1 0)
  FX_CALLS=("herdr agent read w:9")
}

# Each why clause tell's refusal gives: a prompt or dialog, a login stop, an API error stop, manual
# mode, a running command, no input box, and text in the input box (typed, or a suggestion).
fx_screen_tell_prompt() { screen_tell prompt.txt; }
fx_screen_tell_framed_dialog() { screen_tell framed-dialog.txt; }
fx_screen_tell_login() { screen_tell login.txt; }
fx_screen_tell_api_error() { screen_tell api-error.txt; }
fx_screen_tell_model_error() { screen_tell model-error.txt; }
fx_screen_tell_manual() { screen_tell manual.txt; }
fx_screen_tell_mid_command() { screen_tell mid-command-manual.txt; }
fx_screen_tell_no_box() { screen_tell reply-after-menu.txt; }
fx_screen_tell_usage_dialog() { screen_tell usage-dialog.txt; }
fx_screen_tell_typed() { screen_tell typed-box.txt; }
fx_screen_tell_suggestion() { screen_tell "${SCREEN_SUGGESTION}"; }
# An empty box under the turn: clear, so the nudge is sent.
fx_screen_tell_clear() { screen_tell empty-box.txt; FX_CALLS+=("herdr agent prompt w:9"); }

# The live usage-limit dialog: wait sends its "Wait here, then continue automatically" option (2) once,
# logs one usage-limit event, and ends on usage-limit with no time left.
fx_screen_wait_dialog() { screen_wait usage-dialog.txt; FX_CALLS+=("herdr pane send-keys w:9 2"); }
# The waiting line: no key, one usage-limit event, and usage-limit.
fx_screen_wait_waiting() { screen_wait "${SCREEN_WAITING}"; }
# A clear box: no limit, so wait returns waiting.
fx_screen_wait_clear() { screen_wait empty-box.txt; }

# screen_body <entry> <screen> — the entry alone, `swarm.sh <entry>` with <screen> on stdin and its
# stdout, stderr and exit dropped, for tests/nopy_list.txt to bar python3 from. A tree with no
# bin/ported/<entry> runs nothing, since its swarm.sh has no such command, so the two trees match.
screen_body() {
  local runs=""
  screen_project "$2"
  FX_STDIN="${ROOT}/screen"
  ! tree_runs "${TREE}" "$1" || runs=yes
  # shellcheck disable=SC2016 # the inner bash expands $1 to $3
  FX_CMD=(bash -c '[ -n "$1" ] || exit 0; bash "$2/bin/swarm.sh" "$3" > /dev/null 2>&1; exit 0' _ "${runs}" "${TREE}" "$1")
  FX_CALLS=()
}
fx_pane_clear_body() { screen_body _pane-clear typed-box.txt; }
fx_usage_limit_body() { screen_body _usage-limit usage-dialog.txt; }
