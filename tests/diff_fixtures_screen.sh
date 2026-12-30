# shellcheck shell=bash
# diff_fixtures_screen.sh — tests/speed_run.sh's fixtures for the two reads of one pane's screen:
# pane_clear (bin/lib/agents.sh), which tell runs on an agent listed waiting, and usage_state, which
# wait runs on an agent that settled. Each runs `swarm.sh tell b1 nudge <file>` or `swarm.sh wait b1 0`
# in a project with one Claude agent, b1 in pane w:9, under a claude stub (tests/claude_stub.sh) that
# lists its session waiting on a dialog, and a herdr stub that lists b1 blocked, gives a screen for
# its pane read, and takes every prompt and key. So the refusal tell prints for each why clause, the
# tell a clear box lets through, and the key wait sends the usage-limit dialog are compared between
# two trees: a base whose functions run their inline Python program, and a head that runs the
# binary's _pane-clear and _usage-limit entries. The screens are tests/fixtures/panes', with the
# waiting line and a suggestion in the box added here. speed_run.sh sources this file, and every other
# tests/diff_fixtures_*.sh, by a glob; its header says what a fixture sets.
# shellcheck disable=SC2034 # speed_run.sh reads the FX_ settings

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

fx_screen_tell_typed() { screen_tell typed-box.txt; }
