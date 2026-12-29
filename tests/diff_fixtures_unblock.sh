# shellcheck shell=bash
# diff_fixtures_unblock.sh — tests/diff_run.sh's body fixture for unblock: `unblock --startable e1` on
# diff_fixtures_board_writers.sh's rules board (bw_unblock_board), whose gh stub answers the open PR
# reads. A tree with bin/ported/unblock runs the tree's binary directly, with the frame bin/swarm.sh's
# binary_run hands it and the PATH and gh shim settings swarm.sh exports, never through swarm.sh, whose
# own start runs awk (bin/swarm.sh's SWARM_SLEEP_SCALE check), so tests/nopy_list.txt can bar every
# program the bash unblock and its writes started. An older tree runs `swarm.sh unblock --startable
# e1`, the bash. diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob;
# its header says what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# unblock_body_bin — the path of the tree's binary, as binary_path finds or builds it. A tree that is a
# git checkout builds its own, as diff_run.sh passes it no SWARMDEV_BIN; one with no .git takes make
# test's. Run in the fixture's build, which keeps the real programs.
# shellcheck disable=SC2016 # the inner bash expands $1
unblock_body_bin() {
  ( [[ ! -e "${TREE}/.git" ]] || unset SWARMDEV_BIN; bash -c 'source "$2" && binary_path "$1"' _ "${TREE}" "$(tree_binary_sh "${TREE}")" )
}

# The body: unblock's walk readies free, stk (stacked on opr, after open_pr's git and gh reads and
# build_exists' show-ref), held-wt (its base read, story_base) and held-gone, says built is not
# stacked, then prints a startable: line for each ready story of e1 with no build (board_ready), with
# its bracket (open_parents, last_event). Its FX_EXPECT is free's ready: line, which only a walk that
# ran prints.
fx_unblock_body() {
  local p
  bw_unblock_board
  p="$(cd "${ROOT}/proj" && pwd -P)"
  FX_EXPECT="ready: free"
  if tree_runs "${TREE}" unblock; then
    FX_ENV=("SWARM_GH_LOG=${p}/.swarm/gh-calls.tsv" "SWARM_GH_VIA=swarm.sh unblock"
      "SWARMDEV_HOME=${TREE}" "SWARMDEV_PROJECT=${p}" "SWARMDEV_BOARD=${p}/docs" "SWARMDEV_BOARD_REL=docs/"
      "SWARMDEV_BOARD_IN_REPO=1" "SWARMDEV_DIE_FILE=" "SWARMDEV_FIELDS_FILE=" "SWARMDEV_CFG_repos_dir=${ROOT}")
    # The gh shim goes first on PATH when the command runs, as swarm.sh puts it there at its start, ahead
    # of diff_run.sh's own shims; exec, so the run is the binary alone.
    # shellcheck disable=SC2016 # the inner bash expands its arguments and PATH
    FX_CMD=(bash -c 'PATH="$1:${PATH}" exec "${@:2}"' _ "${TREE}/bin/gh-shim" "$(unblock_body_bin)" unblock --startable e1)
  else
    bw_cmd unblock --startable e1
  fi
}
