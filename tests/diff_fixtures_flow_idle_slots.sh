# shellcheck shell=bash
# diff_fixtures_flow_idle_slots.sh — tests/diff_run.sh's fixtures for flow's idle_slots section:
# fx_flow_idle_slots runs it through swarm.sh flow, and fx_flow_idle_slots_body runs it alone through
# flow_body. Both read idle_slots_scene. diff_run.sh sources this file, and every other
# tests/diff_fixtures_*.sh, by a glob; its header says what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# idle_slots_scene — flow_rows_scene's project, with the board idle_slots reads added to it, each
# commit's names and dates pinned by outcomes_git:
#   e3       an active epic whose conductor runs 2026-11-14 08:00-12:00, then closes
#   iota     e3's story, readied by a board commit to its status line at 10:00 that day and never built:
#            it waits to the window's end, idle while e3's conductor runs and under no conductor after
#   lambda   e3's story, draft in its file and ready in its board-state file, so the add commit readies
#            it; it touches the file iota touches, which no running build does, so it waits too
#   kappa    a backlog story, ready from its unblock, held by a board-state file: not waiting
#   mu       a story ready in e4, a draft epic: not waiting
# and a brief for a story the board no longer has, which idle_slots reads as a recorded name.
idle_slots_scene() {
  local P="${ROOT}/proj" st="${ROOT}/proj/.swarm/board-state"
  flow_rows_scene
  mkdir -p "${P}/docs/epics" "${st}/stories" "${P}/.swarm/briefs"
  printf '%s\n' '---' 'status: active' '---' '' '# e3' > "${P}/docs/epics/e3.md"
  printf '%s\n' '---' 'status: draft' '---' '' '# e4' > "${P}/docs/epics/e4.md"
  outcomes_story iota draft "kind: code" "epic: e3" "touches: [bin/a.sh]"
  outcomes_story kappa ready "kind: code"
  outcomes_story mu ready "kind: code" "epic: e4"
  outcomes_git 2026-11-13T08:00:00Z add -A
  outcomes_git 2026-11-13T08:00:00Z commit -qm "Add e3, e4, iota, kappa and mu"
  outcomes_story iota ready "kind: code" "epic: e3" "touches: [bin/a.sh]"
  outcomes_git 2026-11-14T10:00:00Z commit -qam "Ready iota"
  outcomes_story lambda draft "kind: code" "epic: e3" "touches: [bin/a.sh]"
  outcomes_git 2026-11-14T11:00:00Z add -A
  outcomes_git 2026-11-14T11:00:00Z commit -qm "Add lambda"
  printf '%s\n' 'status: ready' > "${st}/stories/lambda"
  printf '%s\n' 'held_by: lead' > "${st}/stories/kappa"
  printf '%s\n' '# alpha' > "${P}/.swarm/briefs/alpha.md"
  outcomes_rows_to "${ROOT}/more-events" \
    "2026-11-14T08:00:00Z|conduct|e3|w:1|ok" \
    "2026-11-14T09:00:00Z|unblock|kappa|w:1|ok" \
    "2026-11-14T12:00:00Z|close|conduct-e3|w:1|ok"
  cat "${ROOT}/more-events" >> "${P}/.swarm/events.tsv"
}

# flow's idle_slots over idle_slots_scene: e3's row with idle minutes, the epics' rows from the builds'
# waits, and the all row. --until is past, so the window ends at its day's end, not now.
fx_flow_idle_slots() {
  idle_slots_scene
  FX_ENV+=(SWARM_FLOW_SECTIONS=idle_slots)
  FX_CMD=(bash "${TREE}/bin/swarm.sh" flow --since "${FLOW_ROWS_SINCE}" --until "${FLOW_ROWS_UNTIL}")
}

# idle_slots_rows — the columns of outcomes' rows that idle_slots reads, as swarm.sh outcomes gives them
# over idle_slots_scene, one line each, with | between the cells: each build's day, slug, epic, start
# (its session log's first line; none for the cut name's escalate build, which has no log) and
# ready_wait_min.
idle_slots_rows() {
  local r
  for r in "date|slug|epic|started|ready_wait_min" \
    "2026-11-02|alpha|e1|2026-11-02T10:00:00Z|1560" \
    "2026-11-04|beta|e1|2026-11-04T09:00:00Z|1380" \
    "2026-11-04|beta|e1|2026-11-04T11:00:00Z|1500" \
    "2026-11-06|gamma|e2|2026-11-06T09:00:00Z|" \
    "2026-11-07|gamma|e2|2026-11-07T09:00:00Z|" \
    "2026-11-08|delta|e2|2026-11-08T09:00:00Z|10140" \
    "2026-11-11|${OUTCOMES_LONG}|e2|2026-11-11T09:00:00Z|14460" \
    "2026-11-16|delta|e2|2026-11-16T09:00:00Z|" \
    "2026-11-16|${OUTCOMES_CUT}|||" \
    "2026-11-12|omega|all|2026-11-12T09:00:00Z|1500" \
    "2026-11-12|omega|all|2026-11-12T10:40:00Z|" \
    "2026-11-13|psi|all|2026-11-13T09:00:00Z|2940"; do
    printf '%s\n' "${r//|/$'\t'}"
  done
}

# The same section alone, over those rows, with no flow runner around it: so it prints what
# fx_flow_idle_slots prints under its heading. Outcomes does not run, so no gh call is made.
fx_flow_idle_slots_body() {
  idle_slots_scene
  FX_CALLS=()
  FX_ENV+=("SWARM_ROWS=$(idle_slots_rows)")
  flow_body idle_slots "${FLOW_ROWS_SINCE}" "${FLOW_ROWS_UNTIL}"
}
