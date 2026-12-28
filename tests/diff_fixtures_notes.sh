# shellcheck shell=bash
# diff_fixtures_notes.sh — tests/diff_run.sh's body fixture for the binary's _conductor-note entry
# (cmd/swarm/conductor_note.go, internal/conductornote), which bash's conductor_note (bin/lib/merge.sh)
# runs. It is for tests/nopy_test.sh, which bars python3, awk, sed and perl for it: the tree's binary,
# run straight, with the SWARMDEV_ frame set here and never through swarm.sh, whose frame starts awk.
# SWARMDEV_HOME names a stub plugin root for the same reason: its swarm.sh answers the bash read a note
# makes, _conduct-epic (e). The conductor's state is read in process: herdr lists its session, which
# Claude Code (notes_claude) reads as waiting, so it is busy, no prompt goes and no later wake runs.
# A tree with no bin/ported/_conductor-note makes the same herdr calls and prints CN_LINES;
# tests/merge_note_test.sh and tests/handover_note_test.sh hold the command itself.
# diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says
# what a fixture sets. config_bin is tests/diff_fixtures_config.sh's.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# CN_NOTED: the told line, and the body's FX_EXPECT.
CN_NOTED="noted conduct-e"
# CN_LINES: what the body prints: the told line, what the inbox holds under its dated header, and the
# line for epic f, which no conductor runs for.
CN_LINES="${CN_NOTED}"$'\nThe PR merged.\nfinish: epic e has no agent work left\nready now: s2 (of epic f); no conductor runs for it yet'

# CN_BODY: the body's program, in builtins but for rm: $1 the binary, $2 the note.
# shellcheck disable=SC2016 # the inner bash expands its own names
CN_BODY='NOTE_FINISH=1 "$1" _conductor-note e "$2" || exit 1
while IFS= read -r line; do case "${line}" in ""|"From the lead ("*) ;; *) printf "%s\n" "${line}" ;; esac; done < .swarm/inbox/conduct-e.md
"$1" _conductor-note f "$2" s2 || exit 1
rm -rf .swarm/inbox .swarm/state/watch-seen'

# notes_claude — ${ROOT}/bin/claude, whose agents --json lists session sc waiting: a word State reads
# as busy with no further read. tests/diff_fixtures_story_note.sh and diff_fixtures_ready_tell.sh take
# it too.
notes_claude() {
  mkdir -p "${ROOT}/bin"
  printf '%s\n' '#!/bin/sh' "echo '[{\"sessionId\": \"sc\", \"status\": \"waiting\"}]'" > "${ROOT}/bin/claude"
  chmod +x "${ROOT}/bin/claude"
}

# conduct-e runs in w:7 for epic e, which has no story left, so its note ends with the finish: line;
# epic f has no conductor.
fx_conductor_note_body() {
  local p="${ROOT}/proj" home="${ROOT}/stub-home"
  mkdir -p "${p}/docs/epics" "${p}/docs/stories" "${p}/.swarm/state" "${home}/bin"
  git -C "${p}" init -q
  printf '%s\n' --- "status: active" --- > "${p}/docs/epics/e.md"
  echo "w:7 conduct-e" > "${p}/.swarm/state/e"
  echo "The PR merged." > "${ROOT}/note"
  # shellcheck disable=SC2016 # the stub's own bash expands $1 and $*
  printf '%s\n' 'case "$1" in _conduct-epic) echo e ;;' \
    '  *) echo "stub swarm.sh: no answer for $*" >&2; exit 1 ;; esac' > "${home}/bin/swarm.sh"
  # shellcheck disable=SC2016 # the stub's own sh expands $1 and $2
  printf '%s\n' '#!/bin/sh' '[ "$1 $2" = "agent list" ] || exit 1' \
    'echo "{\"result\":{\"agents\":[{\"name\":\"conduct-e\",\"pane_id\":\"w:7\",\"agent_status\":\"working\",\"agent_session\":{\"value\":\"sc\"}}]}}"' > "${ROOT}/herdr-stub"
  notes_claude
  chmod +x "${ROOT}/herdr-stub"
  FX_CWD="${p}"; FX_HERDR="${ROOT}/herdr-stub"; FX_CALLS=("herdr agent list"); FX_EXPECT="${CN_NOTED}"
  if [[ ! -f "${TREE}/bin/ported/_conductor-note" ]]; then
    # shellcheck disable=SC2016 # the inner bash expands $1
    FX_CMD=(bash -c 'for _ in 1 2 3 4 5 6; do herdr agent list; done > /dev/null
printf "%s\n" "$1"' _ "${CN_LINES}")
    return 0
  fi
  FX_ENV=("PATH=${ROOT}/bin:${PATH}" "SWARMDEV_HOME=${home}" "SWARMDEV_PROJECT=${p}" "SWARMDEV_BOARD=${p}/docs" "SWARMDEV_STATE_DIR=${p}/.swarm/state"
    "SWARMDEV_AGENTS_LOG=${p}/.swarm/agents.tsv" "SWARMDEV_EVENTS_LOG=${p}/.swarm/events.tsv"
    "SWARMDEV_AGENT_KINDS=code docs" SWARM_NOTE_HERDR_WAIT=20)
  FX_CMD=(bash -c "${CN_BODY}" _ "$(config_bin)" "${ROOT}/note")
}

# _note-wake, a note's later check, on conduct-e, whose session Claude Code lists busy: its log ends the
# turn, then has a check-in on a background task, so only the between read finds it between turns and the
# prompt goes. The base reads that through `_next-reads between`, and the head in process.
# nwk_project <last log line> — the project, and the command through swarm.sh, with --herdr-wait 20.
nwk_project() {
  local p="${ROOT}/proj"
  mkdir -p "${p}/.claude/swarm" "${p}/docs/epics" "${p}/docs/stories" "${p}/.swarm/state" "${p}/.swarm/inbox" "${ROOT}/projects/p" "${ROOT}/bin"
  : > "${p}/.claude/swarm/config"
  git -C "${p}" init -q
  printf '%s\n' --- "status: active" --- > "${p}/docs/epics/e.md"
  echo "w:7 conduct-e" > "${p}/.swarm/state/e"
  echo "The PR merged." > "${p}/.swarm/inbox/conduct-e.md"
  printf '2026-12-01\tconduct\tconduct-e\tclaude\topus\thigh\tsc\n' > "${p}/.swarm/agents.tsv"
  printf '%s\n' '{"type":"assistant","message":{"model":"claude-opus-5-5","stop_reason":"end_turn","content":[{"type":"text","text":"Waiting."}]}}' \
    "$1" > "${ROOT}/projects/p/sc.jsonl"
  printf '%s\n' '#!/bin/sh' "echo '[{\"sessionId\": \"sc\", \"status\": \"busy\"}]'" > "${ROOT}/bin/claude"
  # shellcheck disable=SC2016 # the stub's own sh expands $1 and $2
  printf '%s\n' '#!/bin/sh' 'case "$1 $2" in' \
    '  "agent list") echo "{\"result\":{\"agents\":[{\"name\":\"conduct-e\",\"pane_id\":\"w:7\",\"agent_status\":\"idle\"}]}}" ;;' \
    '  "agent prompt") echo "{\"result\":{\"agent\":{\"agent_status\":\"working\"}}}" ;;' \
    '  *) echo "{\"result\":{}}" ;; esac' > "${ROOT}/herdr-stub"
  chmod +x "${ROOT}/bin/claude" "${ROOT}/herdr-stub"
  FX_CWD="${p}"; FX_HERDR="${ROOT}/herdr-stub"
  FX_ENV=("PATH=${ROOT}/bin:${PATH}" "CLAUDE_PROJECTS_DIR=${ROOT}/projects" HERDR_ENV=1 HERDR_PANE_ID=w:lead SWARM_NOTE_WAKE_SECS=0)
  FX_CMD=(bash "${TREE}/bin/swarm.sh" _note-wake --herdr-wait 20 conduct-e "${p}/.swarm/inbox/conduct-e" 1.2)
}
# Between turns: the wake prompt goes to w:7.
fx_note_wake_between() {
  nwk_project '{"type":"user","message":{"content":"<task-notification>\n<task-id>bw</task-id>\n</task-notification>"}}'
  FX_CALLS=("herdr agent list" "herdr agent prompt w:7")
}
# A prompt followed the turn's end, so a turn is under way: no wake.
fx_note_wake_busy() {
  nwk_project '{"type":"user","message":{"content":"From the lead: go"}}'
  FX_CALLS=("herdr agent list")
}
