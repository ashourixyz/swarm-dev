# shellcheck shell=bash
# diff_fixtures_flow.sh — tests/diff_run.sh's fixtures for swarm.sh flow. Each runs on
# diff_fixtures_cmds.sh's empty project and makes no gh or herdr call, so FX_CALLS names none.
# diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says
# what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# flow's section runner with two .py sections that read only the logs, so neither calls gh: the same
# output on a tree whose runner also runs Go sections, as SWARM_FLOW_SECTIONS names no Go section.
fx_flow_sections() {
  diff_empty_project
  FX_ENV=(SWARM_FLOW_SECTIONS="incidents run_times")
  FX_CMD=(bash "${TREE}/bin/swarm.sh" flow --since 2026-10-01)
}
