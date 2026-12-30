# shellcheck shell=bash
# diff_fixtures_tell.sh — tests/speed_run.sh's fixtures for `swarm.sh tell` (tell_agent, bin/lib/agents.sh),
# its queue's check (`swarm.sh _tell-queue-check`, tell_queue_check) and a note's wake (note_wake). A
# base and a head that port tell must print the same lines (told, queued:, replaced:, noted and each
# refusal), exit the same way, write the same files (the queue under .swarm/tells, the inbox, events.tsv)
# and make the same herdr calls, the check's and the note's later wake among them as steps of their own.
# Each runs in a project with builder b1 in pane w:9 (session sb) and conductor conduct-e in w:7, under a
# herdr stub that keeps its state in ROOT/h and a claude stub (tests/claude_stub.sh) that logs each call
# to ROOT/h/claude.log. The queue's born, a .sent's born, the check's token and the epoch seconds in
# .woke and .later are masked by speed_run.sh. speed_run.sh sources this file, and every other
# tests/diff_fixtures_*.sh, by a glob; its header says what a fixture sets.
# shellcheck disable=SC2034,SC2016 # speed_run.sh reads the FX_ settings; each command (a bash -c) expands its own names

# TELL_PANES: tests/fixtures/panes, the screens herdr gives for a pane read.
TELL_PANES="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)/fixtures/panes"
# TELL_CLAUDE: tests/claude_stub.sh, the claude every fixture here runs.
TELL_CLAUDE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)/claude_stub.sh"

# tell_herdr_stub — write ROOT/herdr-stub, a herdr over ROOT/h (H):
#   agent list        H/agents' "<name> <pane> <status>" lines; exit 1 with H/nolist
#   agent get         the status H/agents gives the pane
#   agent read        H/screen
#   agent prompt      refused as agent_blocked once with H/refuse (taken away); else Claude Code lists
#                     sb busy (H/claude.json) and, for a /goal, sb's log gets its goal_status entry
#   anything else     {"result":{}}
tell_herdr_stub() {
  { printf '#!/bin/sh\nH=%q; L=%q\n' "${ROOT}/h" "${ROOT}/claude-config/projects/proj/sb.jsonl"
    cat <<'STUB'
case "$1 $2" in
  "agent list") [ ! -f "$H/nolist" ] || exit 1
    awk 'BEGIN { printf "{\"result\":{\"agents\":[" } { printf "%s{\"name\":\"%s\",\"pane_id\":\"%s\",\"agent_status\":\"%s\"}", (NR > 1 ? "," : ""), $1, $2, $3 }
      END { print "]}}" }' "$H/agents" ;;
  "agent get") printf '{"result":{"agent":{"agent_status":"%s"}}}\n' "$(awk -v p="$3" '$2 == p { print $3 }' "$H/agents")" ;;
  "agent read") cat "$H/screen" ;;
  "agent prompt")
    if [ -f "$H/refuse" ]; then rm -f "$H/refuse"; echo '{"error":{"code":"agent_blocked","message":"agent is blocked"}}' >&2; exit 1; fi
    [ "$3" != w:9 ] || echo '[{"sessionId": "sb", "status": "busy"}]' > "$H/claude.json"
    case "$4" in "/goal "*) c=$(printf '%s' "${4#/goal }" | sed 's/\\/\\\\/g; s/"/\\"/g' | awk 'NR > 1 { printf "\\n" } { printf "%s", $0 }')
      printf '{"type":"attachment","timestamp":"2099-01-01T00:00:00.000Z","attachment":{"type":"goal_status","met":false,"sentinel":true,"condition":"%s"}}\n' "$c" >> "$L" ;;
    esac
    echo '{"result":{"agent":{"agent_status":"working"}}}' ;;
  *) echo '{"result":{}}' ;;
esac
STUB
  } > "${ROOT}/herdr-stub"
  chmod +x "${ROOT}/herdr-stub"
}

# tell_project <b1's status> <sb's status> — the project ROOT/proj (P): b1 a story's builder in w:9 and
# conduct-e epic e's conductor in w:7, herdr listing them with <b1's status> and idle, Claude Code
# listing sb as <sb's status>, b1's pane an empty box, and sb's resume command on record. The command,
# from P, runs ROOT/msg's text through `swarm.sh tell b1 <kind>` or a fixture's own.
# The tree's binary is built here, where a git checkout builds it, so the command does not build it.
tell_project() {
  local r="${ROOT}/claude-config/swarm-dev/resume"
  P="${ROOT}/proj" H="${ROOT}/h"
  mkdir -p "${P}/.claude/swarm" "${P}/docs/stories" "${P}/docs/epics" "${P}/.swarm/state" "${H}" "${ROOT}/bin" "${r}" \
    "${ROOT}/claude-config/projects/proj"
  git -C "${P}" init -q
  : > "${P}/.claude/swarm/config"
  printf '%s\n' --- "status: building" "kind: code" "epic: e" --- "" "# b1" > "${P}/docs/stories/b1.md"
  printf '%s\n' --- "status: active" --- "" "# e" > "${P}/docs/epics/e.md"
  printf 'w:9 b1\nw:7 conduct-e\n' > "${P}/.swarm/state/tab"
  printf '2026-12-17\tcode\tb1\tclaude\topus\thigh\tsb\n' > "${P}/.swarm/agents.tsv"
  printf '%s\n' python3 -I "${r}/sb.py" claude --resume sb --model opus > "${r}/sb.argv"
  : > "${ROOT}/claude-config/projects/proj/sb.jsonl"
  printf 'b1 w:9 %s\nconduct-e w:7 idle\n' "$1" > "${H}/agents"
  echo "[{\"sessionId\": \"sb\", \"status\": \"$2\"}]" > "${H}/claude.json"
  cp "${TELL_PANES}/empty-box.txt" "${H}/screen"
  printf 'Fix the flaky test: seed 1234567890123456789 failed.\n' > "${ROOT}/msg"
  cp "${TELL_CLAUDE}" "${ROOT}/bin/claude"; chmod +x "${ROOT}/bin/claude"
  tell_herdr_stub
  ( [[ ! -e "${TREE}/.git" ]] || unset SWARMDEV_BIN; bash -c 'source "$2" && binary_path "$1"' _ "${TREE}" "$(tree_binary_sh "${TREE}")" ) \
    > /dev/null 2>&1 || true
  FX_CWD="${P}"; FX_HERDR="${ROOT}/herdr-stub"
  FX_ENV=("PATH=${ROOT}/bin:${PATH}" HERDR_ENV=1 "CLAUDE_STUB_AGENTS=${H}/claude.json" "CLAUDE_STUB_LOG=${H}/claude.log"
    "CLAUDE_PROJECTS_DIR=${ROOT}/claude-config/projects" SWARM_NOTE_WAKE_SECS=1 SWARM_PROMPT_TIMEOUT_MS=5000 SWARM_SLEEP_SCALE=0.01)
  FX_CALLS=("herdr agent list")
}

# TELL_CHECK_GONE: [after] for a fixture whose check must not deliver: the check's token in b1.later is
# taken (as a new check's would be), under the queue's lock, so the check ends at its first look.
TELL_CHECK_GONE='mkdir "$q/b1.lock"; echo "$(date +%s) $$.1 -" > "$q/b1.later"; rmdir "$q/b1.lock"'
# TELL_UNTIL_GONE: [after] that waits (20 s at most) for b1's check to end: it removes b1.later.
TELL_UNTIL_GONE='for i in $(seq 100); do [ -e "$q/b1.later" ] || break; sleep 0.2; done'

# TELL_API_STOP: a pane whose last turn ended on an API error.
TELL_API_STOP='⏺ Running the tests.
⏺ API Error: 529 Overloaded'

# TELL_LATER_GONE: [after] that waits (20 s at most) for the note's later check to end.
TELL_LATER_GONE='for i in $(seq 100); do [ -e "$q/conduct-e.later" ] || break; sleep 0.2; done'
# TELL_TWO_SECS: the wake's minute for the fixtures of two notes. The second note must land inside it: one that
# lands after it finds the later check gone and starts another, which makes calls of its own, so a short minute
# makes the number of calls depend on the machine. TELL_TWO_GONE waits (40 s at most) for that check to end.
TELL_TWO_SECS=15
TELL_TWO_GONE='for i in $(seq 200); do [ -e .swarm/inbox/conduct-e.later ] || break; sleep 0.2; done'
