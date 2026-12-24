# shellcheck shell=bash
# diff_fixtures_plan_unasked.sh — tests/diff_run.sh's body fixture for `swarm.sh plan-unasked`'s Go
# (cmd/swarm/planunasked.go, internal/planunasked): later epic lt marked planned unasked, so its
# status read and its unasked_plan: write run. It is for tests/nopy_test.sh, which bars every program
# the bash plan_unasked and its write started. It runs without swarm.sh, whose own start runs awk
# (bin/swarm.sh's SWARM_SLEEP_SCALE check), and so without main's events.tsv line, which stays bash and
# which diff_fixtures_board_writers.sh's fx_plan_unasked compares: a tree with bin/ported/plan-unasked
# runs the tree's binary directly with the frame bin/swarm.sh's binary_run hands it, and an older tree
# runs bash's plan_unasked with its libraries sourced and binary_run's frame set as swarm.sh sets it.
# Its FX_EXPECT is the line only a plan-unasked that wrote prints, today's date and all: <today>, as
# nopy_test.sh reads the kept stdout, where diff_run.sh masks the run's own day.
# reader_plugin_bin (diff_fixtures_plugin.sh) finds the tree's binary. diff_run.sh sources this file,
# and every other tests/diff_fixtures_*.sh, by a glob; its header says what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# The body: bw_epics's board (diff_fixtures_board_writers.sh), lt marked.
fx_plan_unasked_body() {
  local p
  bw_epics
  p="$(cd "${ROOT}/proj" && pwd -P)"
  FX_EXPECT="plan-unasked: lt, planned unasked on <today>"
  if [[ ! -f "${TREE}/bin/ported/plan-unasked" ]]; then
    # shellcheck disable=SC2016 # the inner bash expands its arguments
    FX_CMD=(bash -c 'SWARM_HOME="$1" PROJECT_DIR="$2" BOARD="$2/docs" CONFIG_KEYS="" BOARD_IN_REPO=0 DIE_FILE="" DIE_LEVEL=-1
      EVENTS_LOG="$2/.swarm/events.tsv" CALL_LINE="plan-unasked lt"
      export SWARMDEV_BIN="$3"; die() { echo "swarm: $*" >&2; exit 1; }; board_rel() { :; }
      . "$1/bin/lib/binary.sh" && . "$1/bin/lib/board.sh" && plan_unasked lt' _ "${TREE}" "${p}" "$(reader_plugin_bin)")
    return 0
  fi
  FX_ENV=("SWARMDEV_HOME=${TREE}" "SWARMDEV_PROJECT=${p}" "SWARMDEV_BOARD=${p}/docs" "SWARMDEV_EVENTS_LOG=${p}/.swarm/events.tsv"
    "SWARMDEV_DIE_FILE=" "SWARMDEV_FIELDS_FILE=")
  FX_CMD=("$(reader_plugin_bin)" plan-unasked lt)
}
