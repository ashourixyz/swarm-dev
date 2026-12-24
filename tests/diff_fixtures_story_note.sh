# shellcheck shell=bash
# diff_fixtures_story_note.sh — tests/diff_run.sh's body fixture for the binary's _story-note entry
# (cmd/swarm/story_note.go, internal/conductornote), which bash's story_note (bin/lib/merge.sh) runs.
# It is for tests/nopy_test.sh, which bars python3, awk, sed and perl for it: the tree's binary, run
# straight, with the SWARMDEV_ frame set here and never through swarm.sh, whose frame starts awk.
# SWARMDEV_HOME names a stub plugin root for the same reason, and the conductor's state is read busy
# through notes_claude's claude, as in tests/diff_fixtures_notes.sh.
# A tree with no bin/ported/_story-note makes the same herdr calls and prints SN_LINES;
# tests/merge_note_test.sh and tests/epic_finish_test.sh hold the command itself.
# diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says
# what a fixture sets. config_bin is tests/diff_fixtures_config.sh's.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# SN_READY: the ready now: line for epic f, which no conductor runs for, and the body's FX_EXPECT.
SN_READY="ready now: s3 h (held) (of epic f); no conductor runs for it yet"
# SN_LINES: what the body prints: the told line of each note to conduct-e, the ready now: line, then
# what the inbox holds less its dated headers.
SN_LINES="noted conduct-e"$'\n'"noted conduct-e"$'\n'"${SN_READY}"'
The PR u7 of story s just merged, and these stories of epic e are ready now: s2. Start them now, within your builder limits, rather than on your next pass.
The PR u7 of story s just merged, but CI on main is red.'

# SN_BODY: the body's program, in builtins but for rm: $1 the binary.
# shellcheck disable=SC2016 # the inner bash expands its own names
SN_BODY='"$1" _story-note u7 s e "" || exit 1
"$1" _story-note u7 s e "CI on main is red." || exit 1
"$1" _story-note u7 s f "" || exit 1
while IFS= read -r line; do case "${line}" in ""|"From the lead ("*) ;; *) printf "%s\n" "${line}" ;; esac; done < .swarm/inbox/conduct-e.md
rm -rf .swarm/inbox .swarm/state/watch-seen'

# conduct-e runs in w:7 for epic e, where s2 waited on s; epic f has no conductor, s3 and h waited on
# s there, and h is held with its worktree kept.
fx_story_note_body() {
  local p="${ROOT}/proj" home="${ROOT}/stub-home" e
  mkdir -p "${p}/docs/epics" "${p}/docs/stories" "${p}/.swarm/state" "${home}/bin" "${ROOT}/proj-wt/h"
  git -C "${p}" init -q
  for e in e f; do printf '%s\n' --- "status: active" --- > "${p}/docs/epics/${e}.md"; done
  printf '%s\n' --- "status: blocked" "depends_on: [s]" "epic: e" --- > "${p}/docs/stories/s2.md"
  printf '%s\n' --- "status: blocked" "depends_on: [s]" "epic: f" --- > "${p}/docs/stories/s3.md"
  printf '%s\n' --- "status: blocked" "depends_on: [s]" "epic: f" "held_by: s" --- > "${p}/docs/stories/h.md"
  echo "w:7 conduct-e" > "${p}/.swarm/state/e"
  # shellcheck disable=SC2016 # the stub's own bash expands $1 and $*
  printf '%s\n' 'case "$1" in _conduct-epic) echo e ;;' \
    '  *) echo "stub swarm.sh: no answer for $*" >&2; exit 1 ;; esac' > "${home}/bin/swarm.sh"
  # shellcheck disable=SC2016 # the stub's own sh expands $1 and $2
  printf '%s\n' '#!/bin/sh' '[ "$1 $2" = "agent list" ] || exit 1' \
    'echo "{\"result\":{\"agents\":[{\"name\":\"conduct-e\",\"pane_id\":\"w:7\",\"agent_status\":\"working\",\"agent_session\":{\"value\":\"sc\"}}]}}"' > "${ROOT}/herdr-stub"
  notes_claude
  chmod +x "${ROOT}/herdr-stub"
  FX_CWD="${p}"; FX_HERDR="${ROOT}/herdr-stub"; FX_CALLS=("herdr agent list"); FX_EXPECT="${SN_READY}"
  if [[ ! -f "${TREE}/bin/ported/_story-note" ]]; then
    # shellcheck disable=SC2016 # the inner bash expands $1
    FX_CMD=(bash -c 'for _ in 1 2 3 4 5 6 7 8 9 10 11; do herdr agent list; done > /dev/null
printf "%s\n" "$1"' _ "${SN_LINES}")
    return 0
  fi
  FX_ENV=("PATH=${ROOT}/bin:${PATH}" "SWARMDEV_HOME=${home}" "SWARMDEV_PROJECT=${p}" "SWARMDEV_BOARD=${p}/docs" "SWARMDEV_STATE_DIR=${p}/.swarm/state"
    "SWARMDEV_AGENTS_LOG=${p}/.swarm/agents.tsv" "SWARMDEV_EVENTS_LOG=${p}/.swarm/events.tsv"
    "SWARMDEV_AGENT_KINDS=code docs" SWARM_NOTE_HERDR_WAIT=20)
  FX_CMD=(bash -c "${SN_BODY}" _ "$(config_bin)")
}
