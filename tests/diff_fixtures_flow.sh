# shellcheck shell=bash
# diff_fixtures_flow.sh — tests/diff_run.sh's fixtures for swarm.sh flow. Each runs on
# diff_fixtures_cmds.sh's empty project and makes no gh or herdr call, so FX_CALLS names none.
# diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says
# what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# flow's section runner with two Go sections that read only the logs, so neither calls gh. It drops in
# no section of its own: both run by their markers bin/sections/flow/<name>, on the base and the head.
# So once one tree runs them through Python's flow_report.py and the other through the binary's
# _flow-sections, the run checks that the two runners print the same headings, blank lines and exit.
fx_flow_sections() {
  diff_empty_project
  FX_ENV=(SWARM_FLOW_SECTIONS="incidents run_times")
  FX_CMD=(bash "${TREE}/bin/swarm.sh" flow --since 2026-10-01)
}
