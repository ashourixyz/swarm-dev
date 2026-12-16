# shellcheck shell=bash
# diff_fixtures_dialog.sh — tests/diff_run.sh's body fixture for `swarm.sh dialog <slug> <result>`'s Go
# (cmd/swarm/dialog.go, internal/dialog). It is for tests/nopy_test.sh, which bars python3, awk, sed and
# perl for it. It runs the check without swarm.sh, whose own start runs awk (bin/swarm.sh's
# SWARM_SLEEP_SCALE check), and so without main's events.tsv line, which stays bash and which
# diff_fixtures_board_writers.sh's fx_dialog compares: a tree with bin/ported/dialog runs the tree's
# binary directly with the frame set here, and a tree without it runs bash's dialog_answered with
# board.sh sourced and the BOARD swarm.sh sets. Either prints the logged: line, which its FX_EXPECT
# names. reader_plugin_bin (diff_fixtures_plugin.sh) finds the tree's binary. diff_run.sh sources this
# file, and every other tests/diff_fixtures_*.sh, by a glob; its header says what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# The body: bw_dialog's board (diff_fixtures_board_writers.sh), s1 accepted.
fx_dialog_body() {
  local p
  bw_project
  bw_item "${ROOT}/proj/docs/stories" s1 "status: ready"
  p="$(cd "${ROOT}/proj" && pwd -P)"
  FX_EXPECT="logged: dialog s1 accepted"
  if [[ ! -f "${TREE}/bin/ported/dialog" ]]; then
    # shellcheck disable=SC2016 # the inner bash expands its arguments
    FX_CMD=(bash -c 'BOARD="$2/docs"; die() { echo "swarm: $*" >&2; exit 1; }
      . "$1/bin/lib/board.sh" && dialog_answered s1 accepted' _ "${TREE}" "${p}")
    return 0
  fi
  FX_ENV=("SWARMDEV_HOME=${TREE}" "SWARMDEV_PROJECT=${p}" "SWARMDEV_BOARD=${p}/docs")
  FX_CMD=("$(reader_plugin_bin)" dialog s1 accepted)
}
