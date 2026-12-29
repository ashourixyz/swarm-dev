# shellcheck shell=bash
# diff_fixtures_review_body.sh — tests/diff_run.sh's body fixture for review: story s, ready on the board
# with no depends_on, put in review on its PR under merge = agent with no costs:, so the review sends no
# note and hands nothing over and reaches no bridged bash. It writes s's state and prints its review:
# line. A tree with bin/ported/review runs the tree's binary directly, with the frame bin/swarm.sh's
# binary_run hands it, never through swarm.sh, whose own start runs awk (bin/swarm.sh's
# SWARM_SLEEP_SCALE check), so tests/nopy_list.txt can bar every program the bash review started. An
# older tree runs bash's mark_review with its libraries sourced and binary_run's frame set as swarm.sh
# sets it. Neither logs an events.tsv line, as a run through swarm.sh does. Its FX_EXPECT is the review:
# line, which only a review that ran prints. diff_fixtures_review.sh's fixtures run review through
# swarm.sh. reader_plugin_bin (diff_fixtures_plugin.sh) finds the tree's binary. diff_run.sh sources this
# file, and every other tests/diff_fixtures_*.sh, by a glob; its header says what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# REVIEW_BODY_URL: the PR fx_review_body's story goes in review with.
REVIEW_BODY_URL=https://github.com/o/r/pull/7

fx_review_body() {
  local p
  diff_empty_project
  p="$(cd "${ROOT}/proj" && pwd -P)"
  mkdir -p "${p}/docs/stories"
  printf -- '---\nstatus: ready\nkind: code\n---\n\n# s\n' > "${p}/docs/stories/s.md"
  : > "${p}/.swarm/events.tsv"
  FX_EXPECT="review: s ${REVIEW_BODY_URL}"
  if ! tree_runs "${TREE}" review; then
    # shellcheck disable=SC2016 # the inner bash expands its arguments
    FX_CMD=(bash -c 'SWARM_HOME="$1" PROJECT_DIR="$2" BOARD="$2/docs" CONFIG_KEYS=merge CFG_merge=agent SRC_merge=fixture
      BOARD_IN_REPO=1 DIE_FILE="" DIE_LEVEL=-1 EVENTS_LOG="$2/.swarm/events.tsv" CALL_LINE="review s $4"
      export SWARMDEV_BIN="$3"; die() { echo "swarm: $*" >&2; exit 1; }; board_rel() { :; }; event_fields() { :; }
      . "$5" && . "$1/bin/lib/board.sh" && . "$1/bin/lib/agents.sh" && . "$1/bin/lib/build.sh" \
        && mark_review s "$4"' _ "${TREE}" "${p}" "$(reader_plugin_bin)" "${REVIEW_BODY_URL}" \
      "$(tree_binary_sh "${TREE}")")
    return 0
  fi
  FX_ENV=("SWARMDEV_HOME=${TREE}" "SWARMDEV_PROJECT=${p}" "SWARMDEV_BOARD=${p}/docs" "SWARMDEV_BOARD_IN_REPO=1"
    "SWARMDEV_EVENTS_LOG=${p}/.swarm/events.tsv" "SWARMDEV_DIE_FILE=" "SWARMDEV_FIELDS_FILE=" "SWARMDEV_CFG_merge=agent"
    "SWARM_CALL_LINE=review s ${REVIEW_BODY_URL}")
  FX_CMD=("$(reader_plugin_bin)" review s "${REVIEW_BODY_URL}")
}
