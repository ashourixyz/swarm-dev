# shellcheck shell=bash
# diff_fixtures_lead_block_write.sh — tests/diff_run.sh's body fixture for lead_block (bin/lib/lifecycle.sh):
# a ready story s1 (kind: docs) handed to the lead with a block naming its two PRs, so the block's write
# to .swarm/escalated/s1 and both front-matter writes (kind: lead, escalated_from: docs) run. The close
# and tell fixtures (diff_fixtures_close.sh, diff_fixtures_tell*.sh) run it through swarm.sh. A tree with
# bin/ported/_lead-block runs the tree's binary directly, with the frame bin/swarm.sh's binary_run hands it,
# never through swarm.sh, whose own start runs awk (bin/swarm.sh's SWARM_SLEEP_SCALE check), so
# tests/nopy_list.txt can bar every program the bash lead_block started. An older tree runs bash's
# lead_block with its libraries sourced, swarm.sh's json helper defined, and binary_run's frame set as
# swarm.sh sets it. The run compares the block and the state file each left, and its output. Its
# FX_EXPECT is the PR count, which only a block that was written prints. reader_plugin_bin
# (diff_fixtures_plugin.sh) finds the tree's binary. diff_run.sh sources this file, and every other
# tests/diff_fixtures_*.sh, by a glob; its header says what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# LEAD_BLOCK_PRS: the two PRs fx_lead_block_write_body's block names, and LEAD_BLOCK_COUNT the count printed.
LEAD_BLOCK_PRS='[{"url":"https://github.com/o/r/pull/1","state":"CLOSED"},{"url":"https://github.com/o/r/pull/2","state":"OPEN"}]'
LEAD_BLOCK_COUNT=2

fx_lead_block_write_body() {
  local p text
  diff_empty_project
  p="$(cd "${ROOT}/proj" && pwd -P)"
  mkdir -p "${p}/docs/stories"
  printf -- '---\nstatus: ready\nkind: docs\n---\n\n# s1\n' > "${p}/docs/stories/s1.md"
  text="**Held (paused).** The builder stopped."$'\n\n'"- Lift the hold: run \`swarm.sh reset s1 <reason>\`."
  FX_EXPECT="${LEAD_BLOCK_COUNT}"
  if [[ ! -f "${TREE}/bin/ported/_lead-block" ]]; then
    # shellcheck disable=SC2016 # the inner bash expands its arguments
    FX_CMD=(bash -c 'SWARM_HOME="$1" PROJECT_DIR="$2" BOARD="$2/docs" CONFIG_KEYS="" BOARD_IN_REPO=0 DIE_FILE="" DIE_LEVEL=-1
      CALL_LINE="close s1 paused"
      export SWARMDEV_BIN="$3"; die() { echo "swarm: $*" >&2; exit 1; }; board_rel() { :; }
      json() { python3 -c "import json,os,sys; d=json.load(sys.stdin); e=os.environ; print($1)"; }
      . "$1/bin/lib/binary.sh" && . "$1/bin/lib/board.sh" && . "$1/bin/lib/agents.sh" && . "$1/bin/lib/lifecycle.sh" \
        && lead_block s1 "$4" "$5"' _ "${TREE}" "${p}" "$(reader_plugin_bin)" "${text}" "${LEAD_BLOCK_PRS}")
    return 0
  fi
  FX_ENV=("SWARMDEV_HOME=${TREE}" "SWARMDEV_PROJECT=${p}" "SWARMDEV_BOARD=${p}/docs" "SWARMDEV_DIE_FILE=" "SWARMDEV_FIELDS_FILE="
    "SWARM_CALL_LINE=close s1 paused")
  FX_CMD=("$(reader_plugin_bin)" _lead-block s1 "${text}" "${LEAD_BLOCK_PRS}")
}
