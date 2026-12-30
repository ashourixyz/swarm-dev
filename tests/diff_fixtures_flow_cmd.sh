# shellcheck shell=bash
# diff_fixtures_flow_cmd.sh — tests/speed_run.sh's fixtures for the rules of swarm.sh flow itself
# (internal/flow's Report, once bin/lib/reports.sh's flow_report), not of any one section: its flags
# and dates, a project with no agents.tsv, the lead's session read from herdr, and --no-cache.
# speed_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says
# what a fixture sets.
# shellcheck disable=SC2034 # speed_run.sh reads the FX_ settings

# FLOW_ARGS_RUNS: what the bad-flag runs are, one flow call for each bad flag, each with its output and
# exit. Each dies with flow's usage line before any section runs. Three pass the flag's YYYY-MM-DD
# shape and fail only the date check: 2026-02-30 is no day, 9999-12-31 has no day after it, and
# 2026-13-01 has no month 13. Then an --epic that is not a slug, a --since with no value, and a flag
# flow does not know.
# shellcheck disable=SC2016 # the inner bash expands $1 and $args
FLOW_ARGS_RUNS='
for args in "--since 2026-02-30" "--until 9999-12-31" "--since 2026-13-01" "--epic Bad_Epic" "--since" "--bogus"; do
  echo "== flow ${args}"
  # shellcheck disable=SC2086 # one flag or value per word
  bash "$1" flow ${args} 2>&1
  echo "exit=$?"
done
exit 0
'

# flow's bad flags and dates, on the empty project. None reaches a section, so none calls gh or
# herdr, and FX_CALLS names none. SWARM_FLOW_SECTIONS names one section that reads only the logs, so
# a tree that lets a bad date through runs that one and no gh call.

# flow_lead_scene <agent list> — flow_rows_scene's project, run from the herdr pane w:9, whose
# herdr agent list herdr's stub prints as <agent list>. s-pane is a session log in the window that no
# agents.tsv line names, so the cost section counts it as lead only when flow passes it as the lead's
# session. FX_CALLS gains herdr's agent list, the one herdr call flow makes, beside outcomes' gh calls.
flow_lead_scene() {
  flow_rows_scene
  mkdir -p "${ROOT}/claude-config/projects/p"
  printf '%s\n' '{"type":"user","timestamp":"2026-11-12T02:00:00Z"}' \
    '{"message":{"id":"m-pane","model":"claude-opus-5-5","usage":{"input_tokens":90000,"cache_creation_input_tokens":2000,"cache_read_input_tokens":40000,"output_tokens":9000}}}' \
    > "${ROOT}/claude-config/projects/p/s-pane.jsonl"
  printf '%s\n' '#!/bin/sh' "printf '%s\\n' '$1'" > "${ROOT}/bin/herdr"
  chmod +x "${ROOT}/bin/herdr"
  FX_HERDR="${ROOT}/bin/herdr"
  FX_CALLS+=("herdr agent list")
  FX_ENV+=(TZ=UTC SWARM_FLOW_SECTIONS=cost HERDR_ENV=1 HERDR_PANE_ID=w:9)
  FX_CMD=(bash "${TREE}/bin/swarm.sh" flow --since "${FLOW_ROWS_SINCE}" --until "${FLOW_ROWS_UNTIL}")
}

# The cost section from pane w:9, whose agent list names its session s-pane, beside another pane's:
# cost's lead row counts s-pane.
fx_flow_lead() {
  flow_lead_scene '{"result":{"agents":[{"pane_id":"w:1","agent_session":{"value":"so1"}},{"pane_id":"w:9","agent_session":{"value":"s-pane"}}]}}'
}
