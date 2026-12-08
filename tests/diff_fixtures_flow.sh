# shellcheck shell=bash
# diff_fixtures_flow.sh — tests/diff_run.sh's fixtures for swarm.sh flow. Each runs on
# diff_fixtures_cmds.sh's empty project and makes no gh or herdr call, so FX_CALLS names none.
# diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says
# what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# flow's section runner with two sections that read only the logs, so neither calls gh. Both are ports
# of this epic: once one has a marker bin/sections/flow/<name>, the base runs its .py and the head its Go,
# and the run checks that the two print the same.
fx_flow_sections() {
  diff_empty_project
  FX_ENV=(SWARM_FLOW_SECTIONS="incidents run_times")
  FX_CMD=(bash "${TREE}/bin/swarm.sh" flow --since 2026-10-01)
}
