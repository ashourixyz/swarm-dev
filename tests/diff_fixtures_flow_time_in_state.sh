# shellcheck shell=bash
# diff_fixtures_flow_time_in_state.sh — tests/speed_run.sh's fixtures for flow's time_in_state section:
# fx_flow_time_in_state runs it through swarm.sh flow. speed_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a
# glob; its header says what a fixture sets.
# shellcheck disable=SC2034 # speed_run.sh reads the FX_ settings

# time_in_state through swarm.sh flow, over flow_rows_scene's builds: a retried PR, an epic named all
# beside the all row, and phases that tie. outcomes_scene puts TZ in FX_ENV, and the window ends
# before OUTCOMES_NOW's day.
fx_flow_time_in_state() {
  flow_rows_scene
  FX_ENV+=(SWARM_FLOW_SECTIONS=time_in_state)
  FX_CMD=(bash "${TREE}/bin/swarm.sh" flow --since "${FLOW_ROWS_SINCE}" --until "${FLOW_ROWS_UNTIL}")
}
