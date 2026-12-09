# shellcheck shell=bash
# diff_fixtures_flow_time_in_state.sh — tests/diff_run.sh's fixtures for flow's time_in_state section:
# fx_flow_time_in_state runs it through swarm.sh flow, and fx_flow_time_in_state_body runs it alone
# through flow_body. diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a
# glob; its header says what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# time_in_state through swarm.sh flow, over flow_rows_scene's builds: a retried PR, an epic named all
# beside the all row, and phases that tie. outcomes_scene puts TZ in FX_ENV, and the window ends
# before OUTCOMES_NOW's day.
fx_flow_time_in_state() {
  flow_rows_scene
  FX_ENV+=(SWARM_FLOW_SECTIONS=time_in_state)
  FX_CMD=(bash "${TREE}/bin/swarm.sh" flow --since "${FLOW_ROWS_SINCE}" --until "${FLOW_ROWS_UNTIL}")
}

# time_in_state alone, over outcomes' rows in SWARM_ROWS. omega's #11 is a retried PR: its retry, on
# a PR URL that names the same PR another way, has a held_min, a ready_wait_min and phases of its own,
# none of which count, as only omega's first build does. omega and psi are in an epic named all, whose
# building and ci sum the same (a tie), so its row differs from the all row, which also holds beta's
# kappa. gamma has a ready wait and no PR, so it gets a row with waits alone. mu's build is before the
# window, so it counts nowhere, and nu's has no epic, so only the all row counts it.
fx_flow_time_in_state_body() {
  diff_empty_project
  local t=$'\t' rows r i line cells
  rows="date${t}slug${t}epic${t}pr${t}started${t}building_min${t}ci_min${t}review_wait_min${t}fixing_min${t}merge_wait_min${t}held_min${t}ready_wait_min${t}green_to_review_min"
  for r in \
    "2026-11-12 omega all https://github.com/o/r/pull/11 2026-11-12T09:00:00Z 60 30 10 5 5 - 20 7" \
    "2026-11-12 omega all https://github.com/O/R/pull/11/ 2026-11-12T10:40:00Z 10 10 10 10 10 40 99 8" \
    "2026-11-13 psi all https://github.com/o/r/pull/12 2026-11-13T09:00:00Z 30 60 10 5 5 - 3 -" \
    "2026-11-14 kappa beta https://github.com/o/r/pull/13 2026-11-14T09:00:00Z 1 2 3 4 5 30 - 4" \
    "2026-11-15 lambda gamma - 2026-11-15T09:00:00Z - - - - - 9 11 -" \
    "2026-10-01 mu beta https://github.com/o/r/pull/14 2026-10-01T09:00:00Z 100 0 0 0 0 5 5 5" \
    "2026-11-16 nu - https://github.com/o/r/pull/15 2026-11-16T09:00:00Z 3 3 3 3 3 - 1 2"; do
    # Each word is a cell, and - an empty one.
    read -ra cells <<< "${r}"
    for i in "${!cells[@]}"; do
      [[ "${cells[i]}" != - ]] || cells[i]=""
    done
    printf -v line "%s${t}" "${cells[@]}"
    rows+=$'\n'"${line%"${t}"}"
  done
  FX_ENV=("SWARM_ROWS=${rows}")
  flow_body time_in_state "${FLOW_ROWS_SINCE}" "${FLOW_ROWS_UNTIL}"
}
