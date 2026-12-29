# shellcheck shell=bash
# diff_fixtures_state_drop.sh — tests/diff_run.sh's fixtures for dropping an item's board state:
# state_drop and delete_item (bin/lib/board.sh), which a tree with bin/ported/_state-drop runs as the
# binary's _state-drop and _state-drop --item. fx_state_drop runs swarm.sh drop of an escalated story
# on a board outside the repo, so delete_item moves its file into stories/done/ and drops its state
# file, its lock and its escalated block, and keeps another story's. fx_state_drop_gone runs swarm.sh
# reconcile on a board in the repo whose story file a commit deleted, so drop_gone_state drops that
# story's state, lock and block. The run compares what each left under .swarm/board-state/,
# .swarm/escalated/ and the board, and its output. fx_state_drop_body runs the drop without swarm.sh,
# whose own start runs awk, so tests/nopy_list.txt can bar every program bash's state_drop started: a
# tree with the marker runs the tree's binary directly with the frame set here, and a tree without it
# runs bash's state_drop with board.sh sourced and binary_run's frame set as swarm.sh sets it. It
# prints the state folder's names left after the drop, then `gone: s` once s's state file, lock and
# block are all gone, which its FX_EXPECT names. reader_plugin_bin (diff_fixtures_plugin.sh) finds the
# tree's binary. diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its
# header says what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# STATE_DROP_LINE: the line fx_state_drop_body prints once s's state, lock and block are gone.
STATE_DROP_LINE='gone: s'

# sd_state <project> <slug> — story <slug>'s board state as an escalated story has it: its state file
# (kind: lead, escalated_from: code, over the file's kind: code), its lock with a holder file in it as a
# writer leaves it, and its escalated block.
sd_state() {
  local s="$1/.swarm/board-state/stories/$2"
  mkdir -p "${s}.lock" "$1/.swarm/escalated"
  printf 'kind: lead\nkind@base: code\nescalated_from: code\nescalated_from@base:\n' > "${s}"
  printf '1 2026-12-01T10:00:00Z review %s\n' "$2" > "${s}.lock/holder"
  printf '**Escalated.** %s needs the lead.\n' "$2" > "$1/.swarm/escalated/$2"
}

# sd_story <file> — a ready story file, kind: code, as the board holds it before an escalation.
sd_story() { printf -- '---\nstatus: ready\nkind: code\n---\n\n# %s\n' "$(basename "$1" .md)" > "$1"; }

# An escalated story s on a board outside the repo: drop moves s.md to stories/done/s.md (status: done)
# and drops s's state, lock and block; story t's stay.
fx_state_drop() {
  local p="${ROOT}/proj" b="${ROOT}/board"
  mkdir -p "${p}/.claude/swarm" "${b}/stories" "${b}/epics"
  git -C "${p}" init -q
  printf 'board_dir = ../board\n' > "${p}/.claude/swarm/config"
  printf '# Stories\n' > "${b}/stories/README.md"
  sd_story "${b}/stories/s.md"; sd_story "${b}/stories/t.md"
  sd_state "${p}" s; sd_state "${p}" t
  FX_CWD="${p}"
  FX_CMD=(bash "${TREE}/bin/swarm.sh" drop s split into two stories)
}

# A board in the repo whose story g a commit deleted, its state left behind: reconcile's drop_gone_state
# drops g's state, lock and block. Story h, still on the board, keeps its state, and so does the block
# of a story never committed.
fx_state_drop_gone() {
  local p="${ROOT}/proj"
  diff_gate_git_env
  mkdir -p "${p}/.claude/swarm" "${p}/docs/stories" "${p}/docs/epics"
  git -C "${p}" init -q -b main
  : > "${p}/.claude/swarm/config"
  printf '.swarm/\n.claude/\n' > "${p}/.gitignore"
  printf '# Stories\n' > "${p}/docs/stories/README.md"
  sd_story "${p}/docs/stories/g.md"; sd_story "${p}/docs/stories/h.md"
  git -C "${p}" add -A && git -C "${p}" commit -qm board
  git -C "${p}" rm -q docs/stories/g.md && git -C "${p}" commit -qm 'g merged'
  sd_state "${p}" g; sd_state "${p}" h
  mkdir -p "${p}/.swarm/escalated" && printf 'a block\n' > "${p}/.swarm/escalated/never"
  FX_CWD="${p}"
  FX_CMD=(bash "${TREE}/bin/swarm.sh" reconcile)
}

# The body: story s's and story t's state, lock and block are there, and s's are dropped (its file
# gone, as reconcile drops it); the state folder's names left are printed, then gone: s.
fx_state_drop_body() {
  local p item dir list
  diff_empty_project
  p="$(cd "${ROOT}/proj" && pwd -P)"
  mkdir -p "${p}/docs/stories"
  item="${p}/docs/stories/s.md"
  sd_state "${p}" s; sd_state "${p}" t
  dir="${p}/.swarm/board-state/stories"
  FX_EXPECT="${STATE_DROP_LINE}"
  # shellcheck disable=SC2016 # the inner bash expands its arguments
  list='for f in "$1"/*; do echo "left: ${f##*/}"; done
    [[ -e "$1/s" || -e "$1/s.lock" || -e "$2/.swarm/escalated/s" ]] || echo "$3"'
  if ! tree_runs "${TREE}" _state-drop; then
    # shellcheck disable=SC2016 # the inner bash expands its arguments
    FX_CMD=(bash -c 'SWARM_HOME="$1" PROJECT_DIR="$2" BOARD="$2/docs" CONFIG_KEYS="" BOARD_IN_REPO=0 DIE_FILE="" DIE_LEVEL=-1
      export SWARMDEV_BIN="$3"; die() { echo "swarm: $*" >&2; exit 1; }; board_rel() { :; }
      escalated_file() { echo "${PROJECT_DIR}/.swarm/escalated/$1"; }
      . "$7" && . "$1/bin/lib/board.sh" && state_drop "$4" && set -- "$5" "$2" "$6" && '"${list}" \
      _ "${TREE}" "${p}" "$(reader_plugin_bin)" "${item}" "${dir}" "${STATE_DROP_LINE}" \
      "$(tree_binary_sh "${TREE}")")
    return 0
  fi
  FX_ENV=("SWARMDEV_HOME=${TREE}" "SWARMDEV_PROJECT=${p}" "SWARMDEV_BOARD=${p}/docs")
  # shellcheck disable=SC2016 # the inner bash expands its arguments
  FX_CMD=(bash -c '"$1" _state-drop "$2" && shift 2 && '"${list}" _ "$(reader_plugin_bin)" "${item}" "${dir}" "${p}" "${STATE_DROP_LINE}")
}
