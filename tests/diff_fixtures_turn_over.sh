# shellcheck shell=bash
# diff_fixtures_turn_over.sh — tests/diff_run.sh's fixtures for turn_over (bin/lib/lifecycle.sh): whether a
# Claude session's log ends on an assistant message that ended its turn. tell reads it through tell_state
# (bin/lib/agents.sh): an agent Claude Code lists busy is told at once when its turn is over (open
# background shells keep it busy), and its tell is queued otherwise. Each fixture runs
# `swarm.sh tell tob nudge <file>` to builder tob, which Claude Code (a claude stub) lists busy, over
# one session log, so what tell printed, the files it left and herdr's calls show turn_over's answer.
# A base tree's turn_over runs bin/lib/log_turn_over.py, a head's the binary's _turn-over entry.
# fx_turn_over_body runs `swarm.sh _turn-over` alone, for tests/nopy_list.txt.
# diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says
# what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# TURN_SESSION: the session id agents.tsv gives tob, and its log's name.
TURN_SESSION=aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee
# The log entries the fixtures build logs from, one line each.
TURN_ENDED='{"type":"assistant","message":{"model":"claude-opus-5-5","stop_reason":"end_turn","content":[{"type":"text","text":"The tests run in the background."}]}}'
TURN_TOOL='{"type":"assistant","message":{"model":"claude-opus-5-5","stop_reason":"tool_use","content":[{"type":"tool_use","id":"t1","name":"Bash","input":{}}]}}'
TURN_SYNTHETIC='{"type":"assistant","message":{"model":"<synthetic>","stop_reason":"end_turn","content":[{"type":"text","text":"No response requested."}]}}'
TURN_SIDECHAIN_TOOL='{"isSidechain":true,"type":"assistant","message":{"model":"claude-opus-5-5","stop_reason":"tool_use","content":[{"type":"tool_use","id":"t2","name":"Bash","input":{}}]}}'
TURN_PROMPT='{"type":"user","message":{"role":"user","content":"carry on"}}'
TURN_SYSTEM='{"type":"system","subtype":"turn_duration","isSidechain":false,"durationMs":0}'

# turn_project — a project with builder tob in pane w:p1 (herdr's pane state and agents.tsv), a nudge to
# tell it, the claude and herdr stubs, and the command: turn_tell.sh, which runs the tree's
# `swarm.sh tell tob nudge` from the lead's pane (w:lead). The claude stub lists tob's session busy.
# herdr lists tob working, reads its pane as empty (no API error), its agent idle, and takes a prompt
# as working. A fixture writes the log with turn_log. The tree's binary is built here, where a git
# checkout builds it, so the tell does not spend its time on the build.
turn_project() {
  P="${ROOT}/proj"
  mkdir -p "${P}/.claude/swarm" "${P}/docs/stories" "${P}/.swarm/state" "${ROOT}/claude-config/projects/proj" "${ROOT}/bin"
  git -C "${P}" init -q
  : > "${P}/.claude/swarm/config"
  printf 'w:p1 tob\n' > "${P}/.swarm/state/tab"
  printf '2026-12-07\tcode\ttob\tclaude\topus\thigh\t%s\n' "${TURN_SESSION}" > "${P}/.swarm/agents.tsv"
  printf 'Run the tests mapped to the change.\n' > "${ROOT}/nudge.md"
  printf '#!/bin/sh\necho %q\n' "[{\"sessionId\": \"${TURN_SESSION}\", \"status\": \"busy\"}]" > "${ROOT}/bin/claude"
  cat > "${ROOT}/herdr-stub" <<'STUB'
#!/bin/sh
case "$1 $2" in
  "agent list") echo '{"result":{"agents":[{"name":"tob","pane_id":"w:p1","agent_status":"working"}]}}' ;;
  "agent read") ;;
  "agent get") echo '{"result":{"agent":{"agent_status":"idle"}}}' ;;
  "agent prompt") echo '{"result":{"agent":{"agent_status":"working"}}}' ;;
  *) echo '{"result":{}}' ;;
esac
STUB
  chmod +x "${ROOT}/bin/claude" "${ROOT}/herdr-stub"
  bash -c 'source "$1/bin/lib/binary.sh" && binary_path "$1"' _ "${TREE}" > /dev/null 2>&1 || true
  turn_tell_script
  FX_CWD="${P}"; FX_HERDR="${ROOT}/herdr-stub"
  FX_ENV=("PATH=${ROOT}/bin:${PATH}" "CLAUDE_PROJECTS_DIR=${ROOT}/claude-config/projects" HERDR_ENV=1 HERDR_PANE_ID=w:lead)
  FX_CMD=(bash "${ROOT}/turn_tell.sh" "${TREE}/bin/swarm.sh" "${ROOT}/nudge.md")
  FX_CALLS=("herdr agent list")
}

# turn_tell_script — write ${ROOT}/turn_tell.sh <swarm.sh> <file>: run `<swarm.sh> tell tob nudge <file>`
# in the cwd and exit as it did. First it stands in for a live check of tob's queue (.swarm/tells/tob.later,
# naming its own pid, as tell_check_live reads it), so a queued tell starts no _tell-queue-check that
# would outlive the run. After, it removes that file, and writes as <born> each 19-digit time.time_ns()
# a tell leaves in .swarm/tells/ (a queued tell's line, the .sent of one sent at once).
turn_tell_script() {
  cat > "${ROOT}/turn_tell.sh" <<'TELL'
#!/usr/bin/env bash
mkdir -p .swarm/tells
echo "$(date +%s) fixture $$" > .swarm/tells/tob.later
rc=0
bash "$1" tell tob nudge "$2" || rc=$?
rm -f .swarm/tells/tob.later
find .swarm/tells -type f -exec perl -pi -e 's/\b\d{19}\b/<born>/g' {} +
exit "${rc}"
TELL
}

# turn_log <line>... — tob's session log, one entry a line.
turn_log() { printf '%s\n' "$@" > "${ROOT}/claude-config/projects/proj/${TURN_SESSION}.jsonl"; }

# The log ends on an assistant message that ended its turn, system entries after it: told at once.
fx_turn_over_ended() {
  turn_project; turn_log "${TURN_PROMPT}" "${TURN_ENDED}" "${TURN_SYSTEM}"
  FX_CALLS+=("herdr agent prompt w:p1")
}
# A tool call waits on its result: queued.
fx_turn_over_tool_use() { turn_project; turn_log "${TURN_ENDED}" "${TURN_TOOL}"; }
# A user prompt after the end of the turn: queued.
fx_turn_over_prompt() { turn_project; turn_log "${TURN_ENDED}" "${TURN_PROMPT}"; }
# Claude Code's own synthetic message after a tool call, with end_turn: queued.
fx_turn_over_synthetic() { turn_project; turn_log "${TURN_TOOL}" "${TURN_SYNTHETIC}"; }
# A Task subagent's tool call after the end of the turn is not the session's: told at once.
fx_turn_over_sidechain() {
  turn_project; turn_log "${TURN_ENDED}" "${TURN_SIDECHAIN_TOOL}"
  FX_CALLS+=("herdr agent prompt w:p1")
}
# The end of the turn lies before the log's last megabyte, with lines that are no JSON after it: queued.
fx_turn_over_past_tail() {
  turn_project; turn_log "${TURN_ENDED}"
  head -c $(( (1 << 20) + 1 )) /dev/zero | tr '\0' x >> "${ROOT}/claude-config/projects/proj/${TURN_SESSION}.jsonl"
  echo >> "${ROOT}/claude-config/projects/proj/${TURN_SESSION}.jsonl"
}
# No log for the session: queued.
fx_turn_over_no_log() { turn_project; }
# The log's path is a folder, which no read can open: queued.
fx_turn_over_unreadable() { turn_project; mkdir -p "${ROOT}/claude-config/projects/proj/${TURN_SESSION}.jsonl"; }

# `swarm.sh _turn-over <projects> <session>` alone, on a log that ends its turn, with its stdout, stderr
# and exit status dropped, for tests/nopy_list.txt to bar python3 from it. A tree with no
# bin/ported/_turn-over has no such command, so it runs nothing there, and both trees match.
fx_turn_over_body() {
  diff_empty_project
  mkdir -p "${ROOT}/claude-config/projects/proj"
  printf '%s\n' "${TURN_ENDED}" > "${ROOT}/claude-config/projects/proj/${TURN_SESSION}.jsonl"
  bash -c 'source "$1/bin/lib/binary.sh" && binary_path "$1"' _ "${TREE}" > /dev/null 2>&1 || true
  if [[ -f "${TREE}/bin/ported/_turn-over" ]]; then
    # shellcheck disable=SC2016 # the inner bash expands $1 and $2
    FX_CMD=(bash -c 'bash "$1" _turn-over "$2" '"${TURN_SESSION}"' > /dev/null 2>&1 || true' _ "${TREE}/bin/swarm.sh" "${ROOT}/claude-config/projects")
  else
    FX_CMD=(true)
  fi
}
