# shellcheck shell=bash
# diff_fixtures_flow_epic_totals.sh — tests/speed_run.sh's fixtures for flow's epic_totals section, now
# internal/sections/flow_epic_totals.go, once bin/lib/flow_epic_totals.py. fx_flow_epic_totals runs it
# through swarm.sh flow over flow_rows_scene.
# speed_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says
# what a fixture sets.
# shellcheck disable=SC2034 # speed_run.sh reads the FX_ settings

# FLOW_EPIC_TOTALS_COLS: the columns epic_totals reads, as an outcomes rows header.
FLOW_EPIC_TOTALS_COLS="date epic pr pr_state merged_at main_merges cost_usd start_to_pr_min pr_to_merge_min"

# A SWARM_ROWS word for FX_ENV: FLOW_EPIC_TOTALS_COLS as its header,
# then each <row> with | between its cells.

# flow's epic_totals section through swarm.sh flow, over flow_rows_scene's builds: the epic named all,
# with omega's retried PR, beside the all row.
fx_flow_epic_totals() {
  flow_rows_scene
  FX_ENV+=(SWARM_FLOW_SECTIONS=epic_totals TZ=UTC)
  FX_CMD=(bash "${TREE}/bin/swarm.sh" flow --since "${FLOW_ROWS_SINCE}" --until "${FLOW_ROWS_UNTIL}")
}
