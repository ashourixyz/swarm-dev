# shellcheck shell=bash
# diff_fixtures_reset.sh — tests/diff_run.sh's body fixture for reset: an escalated story s1 (kind: lead
# over its docs, escalated_from: docs, attempts: 3, and its escalated block) reset, so each of reset's
# four writes and the block's removal run. diff_fixtures_board_writers.sh's fx_reset fixtures run it
# through swarm.sh. A tree with bin/ported/reset runs the tree's binary directly, with the frame
# bin/swarm.sh's binary_run hands it, never through swarm.sh, whose own start runs awk (bin/swarm.sh's
# SWARM_SLEEP_SCALE check), so tests/nopy_list.txt can bar every program the bash reset and its writes
# started. An older tree runs bash's reset_story with its libraries sourced and binary_run's frame set as
# swarm.sh sets it. Neither logs an events.tsv line, as a run through swarm.sh does. Its FX_EXPECT is
# reset's line, which only a reset that ran prints. reader_plugin_bin (diff_fixtures_plugin.sh) finds the
# tree's binary. diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its
# header says what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# RESET_BODY_LINE: the line reset prints for fx_reset_body's story.
RESET_BODY_LINE='reset: s1 (kind: docs; no attempts:)'

fx_reset_body() {
  local p
  diff_empty_project
  p="$(cd "${ROOT}/proj" && pwd -P)"
  mkdir -p "${p}/docs/stories" "${p}/.swarm/board-state/stories" "${p}/.swarm/escalated"
  printf -- '---\nstatus: ready\nkind: docs\n---\n\n# s1\n' > "${p}/docs/stories/s1.md"
  printf '%s\n' "kind: lead" "kind@base: docs" "escalated_from: docs" "escalated_from@base:" "attempts: 3" "attempts@base:" \
    > "${p}/.swarm/board-state/stories/s1"
  printf 'the escalated block\n' > "${p}/.swarm/escalated/s1"
  : > "${p}/.swarm/events.tsv"
  FX_EXPECT="${RESET_BODY_LINE}"
  if ! tree_runs "${TREE}" reset; then
    # shellcheck disable=SC2016 # the inner bash expands its arguments
    FX_CMD=(bash -c 'SWARM_HOME="$1" PROJECT_DIR="$2" BOARD="$2/docs" CONFIG_KEYS="" BOARD_IN_REPO=0 DIE_FILE="" DIE_LEVEL=-1
      EVENTS_LOG="$2/.swarm/events.tsv" CALL_LINE="reset s1 split in two"
      export SWARMDEV_BIN="$3"; die() { echo "swarm: $*" >&2; exit 1; }; board_rel() { :; }
      . "$4" && . "$1/bin/lib/board.sh" && . "$1/bin/lib/agents.sh" && . "$1/bin/lib/lifecycle.sh" \
        && reset_story s1 "split in two"' _ "${TREE}" "${p}" "$(reader_plugin_bin)" "$(tree_binary_sh "${TREE}")")
    return 0
  fi
  FX_ENV=("SWARMDEV_HOME=${TREE}" "SWARMDEV_PROJECT=${p}" "SWARMDEV_BOARD=${p}/docs" "SWARMDEV_EVENTS_LOG=${p}/.swarm/events.tsv"
    "SWARMDEV_DIE_FILE=" "SWARMDEV_FIELDS_FILE=")
  FX_CMD=("$(reader_plugin_bin)" reset s1 split in two)
}
