# shellcheck shell=bash
# diff_fixtures_flow_epic_totals.sh — tests/diff_run.sh's fixtures for flow's epic_totals section, now
# internal/sections/flow_epic_totals.go, once bin/lib/flow_epic_totals.py. fx_flow_epic_totals runs it
# through swarm.sh flow over flow_rows_scene; the body fixtures run it alone through flow_body over
# rows written here; fx_flow_epic_totals_fails runs it through flow_runner over rows it fails on.
# diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says
# what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# FLOW_EPIC_TOTALS_COLS: the columns epic_totals reads, as an outcomes rows header.
FLOW_EPIC_TOTALS_COLS="date epic pr pr_state merged_at main_merges cost_usd start_to_pr_min pr_to_merge_min"

# flow_epic_totals_rows <row>... — a SWARM_ROWS word for FX_ENV: FLOW_EPIC_TOTALS_COLS as its header,
# then each <row> with | between its cells.
flow_epic_totals_rows() {
  local t=$'\t' text r
  text="${FLOW_EPIC_TOTALS_COLS// /${t}}"
  for r in "$@"; do text+=$'\n'"${r//|/${t}}"; done
  printf 'SWARM_ROWS=%s' "${text}"
}

# flow's epic_totals section through swarm.sh flow, over flow_rows_scene's builds: the epic named all,
# with omega's retried PR, beside the all row.
fx_flow_epic_totals() {
  flow_rows_scene
  FX_ENV+=(SWARM_FLOW_SECTIONS=epic_totals TZ=UTC)
  FX_CMD=(bash "${TREE}/bin/swarm.sh" flow --since "${FLOW_ROWS_SINCE}" --until "${FLOW_ROWS_UNTIL}")
}

# epic_totals alone through flow_body, over flow_rows_scene's project and rows that hold, in the window:
#   zeta    listed before alpha, so the epics print in name order. A retried PR: two builds of #1, the
#           second's pr written o/R#1 (one key) and its pr_to_merge_min the one counted. A 'nan' cost,
#           a cost of ' 1.25 ' that float() reads, and an empty start_to_pr_min skipped.
#   alpha   an open PR #2 with main_merges 0, out of the share; #3, not MERGED but with merged_at, and
#           main_merges 2; #4 merged with main_merges unreadable, out of merged_prs; an empty cost and a
#           cost of -0.0.
#   all     an epic named all, whose row and the all row share a name and differ in what they count.
#   (none)  a build with no epic, counted only in the all row, and with no pr.
# A build dated before the window and one after it count nowhere. It makes no gh call.
fx_flow_epic_totals_body() {
  flow_rows_scene
  FX_CALLS=()
  FX_ENV+=(TZ=UTC "$(flow_epic_totals_rows \
    "2026-11-02|zeta|https://github.com/o/r/pull/1|OPEN||0|nan|10|5" \
    "2026-11-03|zeta|o/R#1|MERGED|2026-11-03T12:00:00Z|1| 1.25 ||40" \
    "2026-11-04|alpha|https://github.com/o/r/pull/2|OPEN||0|0.50|7|" \
    "2026-11-05|alpha|https://github.com/o/r/pull/3|CLOSED|2026-11-05T10:00:00Z|2||12|30" \
    "2026-11-06|alpha|https://github.com/o/r/pull/4|MERGED|2026-11-06T10:00:00Z|x|-0.0|3|20" \
    "2026-11-07|all|https://github.com/o/r/pull/5|MERGED|2026-11-07T10:00:00Z|0|2.10|15|-0" \
    "2026-11-08||||||0.40|6|" \
    "2026-10-31|alpha|https://github.com/o/r/pull/6|MERGED|2026-10-31T10:00:00Z|1|9.00|9|9" \
    "2026-11-20|zeta|https://github.com/o/r/pull/7|MERGED|2026-11-20T10:00:00Z|1|9.00|9|9")")
  flow_body epic_totals "${FLOW_ROWS_SINCE}" "${FLOW_ROWS_UNTIL}"
}

# epic_totals alone through flow_body with --epic naming an epic that has no rows in the window: that
# row alone, its counts 0 and its share empty.
fx_flow_epic_totals_none() {
  flow_rows_scene
  FX_CALLS=()
  FX_ENV+=(TZ=UTC "$(flow_epic_totals_rows \
    "2026-11-02|zeta|https://github.com/o/r/pull/1|MERGED|2026-11-02T10:00:00Z|1|1.00|10|5" \
    "2026-10-31|nobody|https://github.com/o/r/pull/2|MERGED|2026-10-31T10:00:00Z|1|1.00|10|5")")
  flow_body epic_totals "${FLOW_ROWS_SINCE}" "${FLOW_ROWS_UNTIL}" nobody
}

# epic_totals alone through flow_runner, over rows with every column but cost_usd and one row in the
# window. The Python raised a KeyError there; the Go fails through Fail with its text. So on both trees
# stdout holds `## epic_totals`, the header line and `error: epic_totals: 'cost_usd'`, and the exit is
# 1; only the base prints Python's traceback on stderr.
fx_flow_epic_totals_fails() {
  local cols="${FLOW_EPIC_TOTALS_COLS}"
  diff_empty_project
  FLOW_EPIC_TOTALS_COLS="${cols/ cost_usd/}"
  FX_ENV=(TZ=UTC "$(flow_epic_totals_rows "2026-11-02|zeta|https://github.com/o/r/pull/1|MERGED|2026-11-02T10:00:00Z|1|10|5")")
  FLOW_EPIC_TOTALS_COLS="${cols}"
  flow_runner epic_totals -- "${FLOW_ROWS_SINCE}" "${FLOW_ROWS_UNTIL}"
}
