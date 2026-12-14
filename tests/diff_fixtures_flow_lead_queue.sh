# shellcheck shell=bash
# diff_fixtures_flow_lead_queue.sh — tests/diff_run.sh's fixtures for flow's lead_queue section, over
# lead_queue_scene's project. Neither makes a gh or herdr call, so FX_CALLS names none. The section is
# internal/sections/flow_lead_queue.go, once bin/lib/flow_lead_queue.py.
# diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says
# what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# LQ_SINCE and LQ_UNTIL: the window. LQ_UNTIL is long past, so the waits stop at local midnight after it,
# never at the run's now. LQ_TZ is five hours behind UTC in November, so an event late in a UTC day falls
# on the local day before it.
LQ_SINCE=2026-11-10
LQ_UNTIL=2026-11-12
LQ_TZ=America/New_York

# lq_git <args> — git in the project, with a fixed author and date.
lq_git() {
  GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1 GIT_AUTHOR_NAME=t GIT_AUTHOR_EMAIL=t@t \
    GIT_COMMITTER_NAME=t GIT_COMMITTER_EMAIL=t@t GIT_AUTHOR_DATE=2026-11-09T12:00:00Z \
    GIT_COMMITTER_DATE=2026-11-09T12:00:00Z git -C "${ROOT}/proj" "$@"
}

# lq_story <slug> <front matter line>... — a story file on the board.
lq_story() {
  local slug="$1"; shift
  printf '%s\n' '---' "$@" '---' '' "# ${slug}" > "${ROOT}/proj/docs/stories/${slug}.md"
}

# lead_queue_scene — a project with merge = agent and these items, each named by the row it gives:
#   held:alpha        held 14:00Z to its finish at 16:00Z on 11-10: 120 minutes.
#   held:epsilon      held at 03:30Z on 11-11, reset at 04:00Z: 30 minutes, on local day 11-10.
#   beta              a review of a story whose costs: is none, so with merge = agent it never enters.
#   merge:mu          a review of a story whose costs: is a block list naming money: 90 minutes.
#   gamma             a review and finish of a story a commit deleted, whose costs: in git history is none,
#                     so it never enters; a story that cannot be read counts as money.
#   escalated:delta   escalated at 20:00Z on 11-12 with no leaving line, and still escalated through its
#                     board-state file (the story file has no escalated_from), so it is open at local
#                     midnight: 540 minutes.
#   kept:iota         kept, its own close, then a later close that a new build shows dropped it: 60 minutes,
#                     to that later close.
#   no-agent:zeta     its builder closed, a no-agent line, then the lead woken: 40 minutes.
#   no-agent:eta-...  as zeta, with its review agent's close (named by agent_name cut to 20 characters) in
#                     between: 60 minutes with names cut at 32, 30 with them cut at 20.
#   theta             the lead woken while its builder still ran: woken_while_working on 11-11, no item.
lead_queue_scene() {
  local P="${ROOT}/proj" t=$'\t' long=eta-lead-queue-slug
  diff_empty_project
  mkdir -p "${P}/docs/stories" "${P}/docs/epics" "${P}/.swarm/board-state/stories"
  printf '%s\n' 'merge = agent' > "${P}/.claude/swarm/config"
  lq_story alpha "kind: code" "status: ready"
  lq_story beta "kind: code" "status: review" "costs: none"
  lq_story gamma "kind: code" "status: review" "costs: none"
  lq_story mu "kind: code" "status: review" "costs:" "  - money"
  lq_story delta "kind: lead" "status: ready"
  lq_story zeta "kind: code" "status: ready"
  lq_story "${long}" "kind: code" "status: ready"
  lq_story theta "kind: code" "status: in-progress"
  printf '%s\n' 'escalated_from: code' > "${P}/.swarm/board-state/stories/delta"
  lq_git add -A
  lq_git commit -qm "Add the stories"
  lq_git rm -q docs/stories/gamma.md
  lq_git commit -qm "Finish gamma"
  {
    printf '%s\n' "2026-11-10T14:00:00Z${t}held${t}alpha${t}-${t}ok ~~ version=0.42.0" \
      "2026-11-10T16:00:00Z${t}finish${t}alpha${t}-${t}ok" \
      "2026-11-10T18:00:00Z${t}review${t}beta${t}-${t}ok" \
      "2026-11-11T03:30:00Z${t}held${t}epsilon${t}-${t}ok" \
      "2026-11-11T04:00:00Z${t}reset${t}epsilon${t}-${t}ok" \
      "2026-11-11T13:00:00Z${t}review${t}mu${t}-${t}ok" \
      "2026-11-11T14:30:00Z${t}finish${t}mu${t}-${t}ok" \
      "2026-11-11T16:00:00Z${t}review${t}gamma${t}-${t}ok" \
      "2026-11-11T17:00:00Z${t}finish${t}gamma${t}-${t}ok" \
      "2026-11-11T15:00:00Z${t}story${t}theta${t}-${t}ok" \
      "2026-11-11T15:20:00Z${t}lead-woken${t}theta${t}-${t}ok (no-agent)" \
      "2026-11-12T09:00:00Z${t}story${t}zeta${t}-${t}ok" \
      "2026-11-12T10:00:00Z${t}close${t}zeta${t}-${t}ok" \
      "2026-11-12T10:05:00Z${t}no-agent${t}zeta${t}-${t}ok" \
      "2026-11-12T10:40:00Z${t}lead-woken${t}zeta${t}-${t}ok (no-agent)" \
      "2026-11-12T11:00:00Z${t}story${t}${long}${t}-${t}ok" \
      "2026-11-12T11:30:00Z${t}close${t}${long}${t}-${t}ok" \
      "2026-11-12T11:35:00Z${t}no-agent${t}${long}${t}-${t}ok" \
      "2026-11-12T12:00:00Z${t}close${t}review-eta-lead-queu${t}-${t}ok" \
      "2026-11-12T12:30:00Z${t}lead-woken${t}${long}${t}-${t}ok (no-agent)" \
      "2026-11-12T13:00:00Z${t}kept${t}iota${t}-${t}ok" \
      "2026-11-12T13:00:01Z${t}close${t}iota${t}-${t}ok" \
      "2026-11-12T14:00:00Z${t}close${t}iota${t}-${t}ok" \
      "2026-11-12T15:00:00Z${t}story${t}iota${t}-${t}ok" \
      "2026-11-12T20:00:00Z${t}escalated${t}delta${t}-${t}ok"
  } > "${P}/.swarm/events.tsv"
}

# swarm.sh flow with lead_queue alone over the scene, agent names cut at swarm.sh's 32.
fx_flow_lead_queue() {
  lead_queue_scene
  FX_ENV=(SWARM_FLOW_SECTIONS=lead_queue "TZ=${LQ_TZ}")
  FX_CMD=(bash "${TREE}/bin/swarm.sh" flow --since "${LQ_SINCE}" --until "${LQ_UNTIL}")
}

# lead_queue alone through flow_body over the same scene, agent names cut at 20.
fx_flow_lead_queue_body() {
  lead_queue_scene
  FX_ENV=("TZ=${LQ_TZ}" SWARM_AGENT_NAME_MAX=20)
  flow_body lead_queue "${LQ_SINCE}" "${LQ_UNTIL}"
}

# lead_queue alone over the scene with merge_costs = on, so mu's review, of a story whose costs: names
# money, no longer waits; and a review and finish of omega, a story no file or commit has, which still
# waits: 60 minutes, as merge_costs never lifts a story it cannot read.
fx_flow_lead_queue_costs_on() {
  local t=$'\t'
  lead_queue_scene
  printf '%s\n' 'merge_costs = on' >> "${ROOT}/proj/.claude/swarm/config"
  printf '%s\n' "2026-11-12T16:00:00Z${t}review${t}omega${t}-${t}ok" \
    "2026-11-12T17:00:00Z${t}finish${t}omega${t}-${t}ok" >> "${ROOT}/proj/.swarm/events.tsv"
  FX_ENV=(SWARM_FLOW_SECTIONS=lead_queue "TZ=${LQ_TZ}")
  FX_CMD=(bash "${TREE}/bin/swarm.sh" flow --since "${LQ_SINCE}" --until "${LQ_UNTIL}")
}
