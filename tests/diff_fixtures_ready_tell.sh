# shellcheck shell=bash
# diff_fixtures_ready_tell.sh — tests/diff_run.sh's body fixture for the binary's _ready-tell entry
# (cmd/swarm/ready_tell.go, internal/conductornote's ReadyTell), which merge --board runs once its PR has
# landed. It is for tests/nopy_test.sh, which bars python3, awk, sed and perl for it: the tree's binary,
# run straight, with the SWARMDEV_ frame set here and never through swarm.sh, whose frame starts awk.
# SWARMDEV_HOME names a stub plugin root for the same reason, as in tests/diff_fixtures_story_note.sh:
# its swarm.sh answers, in builtins, the bash reads a note and conduct_ready make, and the conductor's
# state is read in process, busy (tests/diff_fixtures_notes.sh's notes_claude). reconcile runs in the
# entry's process and finds nothing to do: no item in review, and a checkout level with its upstream, so
# no pull, restack or close-idle start. A tree with no bin/ported/_ready-tell makes the same herdr calls
# and prints RT_LINES; tests/merge_board_note_test.sh holds the command itself.
# diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says
# what a fixture sets. config_bin is tests/diff_fixtures_config.sh's.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# RT_URL: the board PR that merged.
RT_URL=https://github.com/o/r/pull/9
# RT_NOTED: the told line, and the body's FX_EXPECT.
RT_NOTED="noted conduct-e"
# RT_LINES: what the body prints: the told line, conduct_ready's line for epic e, whose conductor runs,
# then what conduct-e's inbox holds less its dated header.
RT_LINES="${RT_NOTED}"'
no conductor started: conduct-e runs already
The board PR '"${RT_URL}"' just merged, and these stories of epic e are ready now: s. Start them now, within your builder limits, rather than on your next pass.'

# RT_BODY: the body's program, in builtins but for rm: $1 the binary, $2 the merge commit, $3 the commit
# before it.
# shellcheck disable=SC2016 # the inner bash expands its own names
RT_BODY='"$1" _ready-tell --pid "$$" '"${RT_URL}"' "$2" docs/stories/s.md "" "$3" || exit 1
while IFS= read -r line; do case "${line}" in ""|"From the lead ("*) ;; *) printf "%s\n" "${line}" ;; esac; done < .swarm/inbox/conduct-e.md
rm -rf .swarm/inbox .swarm/state/watch-seen'

# The PR set story s of epic e ready, and conduct-e runs in w:7 for e. The checkout is at the PR's merge
# commit, as is origin's main.
fx_ready_tell_body() {
  local p="${ROOT}/proj" home="${ROOT}/stub-home" prev oid
  local g=(git -C "${p}" -c user.name=t -c user.email=t@t -c commit.gpgsign=false)
  mkdir -p "${p}/docs/epics" "${p}/docs/stories" "${p}/.swarm/state" "${home}/bin"
  git init -q --bare "${ROOT}/origin.git"
  git -C "${p}" init -q -b main
  echo ".swarm/" > "${p}/.gitignore"
  printf '%s\n' --- "status: active" --- > "${p}/docs/epics/e.md"
  printf '%s\n' --- "status: blocked" "kind: code" "epic: e" --- > "${p}/docs/stories/s.md"
  "${g[@]}" add -A && "${g[@]}" commit -qm before
  printf '%s\n' --- "status: ready" "kind: code" "epic: e" --- > "${p}/docs/stories/s.md"
  "${g[@]}" commit -qam ready
  prev="$("${g[@]}" rev-parse HEAD^)"; oid="$("${g[@]}" rev-parse HEAD)"
  "${g[@]}" remote add origin "${ROOT}/origin.git"
  "${g[@]}" push -q -u origin main
  echo "w:7 conduct-e" > "${p}/.swarm/state/e"
  # The stub's reads: conduct-e's epic; and for a base tree's binary, conduct_ready's fields of each name
  # (working in w:7, for e) and stop of conduct-e (none, after the pane read the head makes in process). A tell reads conduct-e busy in process, through notes_claude's claude.
  # shellcheck disable=SC2016 # the stub's own bash expands $1, $n and $*
  printf '%s\n' 'case "$1 $2" in "_conduct-epic "*) echo e ;;' \
    '  "_next-reads fields") shift 2; for n in "$@"; do printf "name\t%s\npane\tw:7\nstatus\tworking\nepic\te\n" "${n}"; done ;;' \
    '  "_next-reads stop") herdr agent read "$4" --source recent-unwrapped > /dev/null 2>&1; printf "stop\t\nclaude-exit\t0\n" ;;' \
    '  *) echo "stub swarm.sh: no answer for $*" >&2; exit 1 ;; esac' > "${home}/bin/swarm.sh"
  # shellcheck disable=SC2016 # the stub's own sh expands $1 and $2
  printf '%s\n' '#!/bin/sh' '[ "$1 $2" = "agent list" ] || exit 1' \
    'echo "{\"result\":{\"agents\":[{\"name\":\"conduct-e\",\"pane_id\":\"w:7\",\"agent_status\":\"working\",\"agent_session\":{\"value\":\"sc\"}}]}}"' > "${ROOT}/herdr-stub"
  notes_claude
  chmod +x "${ROOT}/herdr-stub"
  FX_CWD="${p}"; FX_HERDR="${ROOT}/herdr-stub"; FX_CALLS=("herdr agent list"); FX_EXPECT="${RT_NOTED}"
  if [[ ! -f "${TREE}/bin/ported/_ready-tell" ]]; then
    # shellcheck disable=SC2016 # the inner bash expands $1
    FX_CMD=(bash -c 'for _ in 1 2 3 4 5 6; do herdr agent list; done > /dev/null
printf "%s\n" "$1"' _ "${RT_LINES}")
    return 0
  fi
  FX_ENV=("PATH=${ROOT}/bin:${PATH}" "SWARMDEV_HOME=${home}" "SWARMDEV_PROJECT=${p}" "SWARMDEV_BOARD=${p}/docs" "SWARMDEV_BOARD_REL=docs/"
    SWARMDEV_BOARD_IN_REPO=1 "SWARMDEV_STATE_DIR=${p}/.swarm/state" "SWARMDEV_PANE_DIR=${p}/.swarm/panes"
    "SWARMDEV_RETIRED_LOG=${p}/.swarm/retired.tsv" SWARMDEV_AGENT_NAME_MAX=32
    "SWARMDEV_BOARD_PATHS=docs/stories/"$'\n'"docs/epics/"$'\n'"docs/hld/"$'\n'"docs/Board.base"$'\n'"docs/.obsidian/"$'\n'"docs/retros/*.md"
    "SWARMDEV_AGENTS_LOG=${p}/.swarm/agents.tsv" "SWARMDEV_EVENTS_LOG=${p}/.swarm/events.tsv"
    "SWARMDEV_AGENT_KINDS=code docs" SWARM_NOTE_HERDR_WAIT=20)
  FX_CMD=(bash -c "${RT_BODY}" _ "$(config_bin)" "${oid}" "${prev}")
}
