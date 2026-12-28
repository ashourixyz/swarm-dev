# shellcheck shell=bash
# diff_fixtures_state.sh — tests/diff_run.sh's fixture for the board's state writer: set_fm, state_set
# and state_write (bin/lib/board.sh). fx_state_body runs three writes to one story's state file, then
# cats it: set_fm's status, state_set's prs and kind in one write, and state_write's protected:, as
# protected_record makes it under the item's lock. A tree with bin/ported/_state-set runs them as the
# binary's _state-set (--fm for set_fm) and _state-write, the tree's binary run directly with the frame
# set here, never through swarm.sh, whose own start runs awk (bin/swarm.sh's SWARM_SLEEP_SCALE check),
# so tests/nopy_list.txt can bar every program the bash writers started. A tree without it runs bash's
# set_fm, state_set and state_write, with board.sh sourced and binary_run's frame set as swarm.sh sets
# it, so the run compares the state file each tree's writers left. Its line order is the writers' own
# rule, kept keys in the file's order and then the pairs in theirs (the awk walks both by index, never
# with for-in), so the run compares it as it is. reader_plugin_bin
# (diff_fixtures_plugin.sh) finds the tree's binary. diff_run.sh sources this file, and every other
# tests/diff_fixtures_*.sh, by a glob; its header says what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# STATE_BODY_LINE: the line set_fm writes, which the command's stdout, the state file, must hold.
STATE_BODY_LINE='status: ready'
# STATE_BODY_PROTECTED: the protected: entry state_write writes, as protected_record would: a PR, its
# head, a fixed time and what holds it.
STATE_BODY_PROTECTED='https://github.com/o/r/pull/1 abc 1765000000 held for a test'

# The body: story s (status blocked, kind code, one PR) gets status ready (set_fm), then prs cleared
# and kind lead in one write (state_set), then a protected: entry (state_write), and its state file is
# printed.
fx_state_body() {
  local p item pairs="protected"$'\t'"${STATE_BODY_PROTECTED}"$'\n'
  diff_empty_project
  p="$(cd "${ROOT}/proj" && pwd -P)"
  mkdir -p "${p}/docs/stories"
  item="${p}/docs/stories/s.md"
  printf -- '---\nstatus: blocked\nkind: code\nprs: https://github.com/o/r/pull/1\n---\n\n# s\n' > "${item}"
  FX_EXPECT="${STATE_BODY_LINE}"
  if ! tree_runs "${TREE}" _state-set; then
    # shellcheck disable=SC2016 # the inner bash expands its arguments
    FX_CMD=(bash -c 'SWARM_HOME="$1" PROJECT_DIR="$2" BOARD="$2/docs" CONFIG_KEYS="" BOARD_IN_REPO=0 DIE_FILE="" DIE_LEVEL=-1
      export SWARMDEV_BIN="$3"; die() { echo "swarm: $*" >&2; exit 1; }; board_rel() { :; }
      . "$7" && . "$1/bin/lib/board.sh" &&
      set_fm "$4" status ready && state_set "$4" prs "" kind lead && state_write "$4" "$5" "$6" && cat "$5"' \
      _ "${TREE}" "${p}" "$(reader_plugin_bin)" "${item}" "${p}/.swarm/board-state/stories/s" "${pairs}" \
      "$(tree_binary_sh "${TREE}")")
    return 0
  fi
  FX_ENV=("SWARMDEV_HOME=${TREE}" "SWARMDEV_PROJECT=${p}" "SWARMDEV_BOARD=${p}/docs")
  # shellcheck disable=SC2016 # the inner bash expands its arguments
  FX_CMD=(bash -c '"$1" _state-set --fm "$2" status ready && "$1" _state-set "$2" prs "" kind lead &&
    "$1" _state-write "$2" "$3" "$4" && cat "$3"' _ "$(reader_plugin_bin)" "${item}" "${p}/.swarm/board-state/stories/s" "${pairs}")
}
