# shellcheck shell=bash
# diff_fixtures_flow_rows.sh — tests/diff_run.sh's flow_rows_scene, the project a flow section's
# fixture runs on when its section reads outcomes' rows, and fx_flow_rows_scene, which runs one such
# section over it. swarm.sh flow builds its rows from agents.tsv's builders and calls gh through
# outcomes_report, so a flow fixture over a project with no builders runs those sections over no rows.
# diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says
# what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# FLOW_ROWS_SINCE and FLOW_ROWS_UNTIL: the window a fixture here passes to flow. It holds every build
# outcomes_scene and flow_rows_scene write, and ends before OUTCOMES_NOW's day, so no row depends on
# today.
FLOW_ROWS_SINCE=2026-11-01
FLOW_ROWS_UNTIL=2026-11-19

# flow_rows_scene [<stub>] — outcomes_scene's project, with what the rows sections read added to it:
# two stories in an epic named all, so its epic row and the all row share a name and differ in what
# they count. omega is a retried PR: two builds whose session logs both name #11, so a section that
# counts each PR once must take its first build. omega's #11 and psi's #12 have phases that tie: #11
# builds 60 minutes and runs CI 30, #12 builds 30 and runs CI 60, so the all epic's building and ci
# sum the same. Both are github.com PRs dated in the window.
# FX_GH answers outcomes' gh calls: omega's and psi's pr list itself, the rest through outcomes_scene's
# stub. Any other call goes to <stub>, the one a section's fixture names for its own calls; a call
# neither answers fails as gh does with no network. FX_CALLS names outcomes' calls; a section's fixture
# adds its own.
flow_rows_scene() {
  local P="${ROOT}/proj" S="${ROOT}/claude-config/projects/p" stub="${1:-}"
  outcomes_scene
  outcomes_story omega ready "kind: code" "epic: all"
  outcomes_story psi ready "kind: code" "epic: all"
  outcomes_git 2026-11-11T08:00:00Z add -A
  outcomes_git 2026-11-11T08:00:00Z commit -qm "Ready omega and psi"
  outcomes_session "${S}/so1.jsonl" omega 2026-11-12T09:00:00Z m-so1 claude-opus-5-5 30000 3000 "${OUTCOMES_PR}/11"
  outcomes_session "${S}/so2.jsonl" omega 2026-11-12T10:40:00Z m-so2 claude-opus-5-5 10000 1000 "${OUTCOMES_PR}/11"
  outcomes_session "${S}/sp.jsonl" psi 2026-11-13T09:00:00Z m-sp claude-opus-5-5 30000 3000 "${OUTCOMES_PR}/12"
  printf '%s\n' "2026-11-12"$'\t'"code"$'\t'"omega"$'\t'"claude"$'\t'"opus"$'\t'"high"$'\t'"so1" \
    "2026-11-12"$'\t'"code"$'\t'"omega"$'\t'"claude"$'\t'"opus"$'\t'"high"$'\t'"so2" \
    "2026-11-13"$'\t'"code"$'\t'"psi"$'\t'"claude"$'\t'"opus"$'\t'"high"$'\t'"sp" >> "${P}/.swarm/agents.tsv"

  # gh's answers, as outcomes_scene's stub gives them: url, state, mergedAt, createdAt, main_merges,
  # checks, commits, closedAt and checks still running.
  # shellcheck disable=SC2016 # the stub's own shell expands $1 to $4
  {
    printf '%s\n' '#!/bin/sh' 'case "$1 $2 $3 $4" in'
    printf "  'pr list --head story/omega') printf '%s/11\\\\tMERGED\\\\t2026-11-12T11:00:00Z\\\\t2026-11-12T10:00:00Z\\\\t0\\\\t2026-11-12T10:00:00Z/2026-11-12T10:30:00Z/SUCCESS\\\\t2026-11-12T09:55:00Z\\\\t2026-11-12T11:00:00Z\\\\t0\\\\n'; exit 0 ;;\n" "${OUTCOMES_PR}"
    printf "  'pr list --head story/psi') printf '%s/12\\\\tMERGED\\\\t2026-11-13T11:00:00Z\\\\t2026-11-13T09:30:00Z\\\\t0\\\\t2026-11-13T09:30:00Z/2026-11-13T10:30:00Z/SUCCESS\\\\t2026-11-13T09:25:00Z\\\\t2026-11-13T11:00:00Z\\\\t0\\\\n'; exit 0 ;;\n" "${OUTCOMES_PR}"
    printf "  'pr list --head '*|'pr list -R o/r') exec '%s' \"\$@\" ;;\n" "${ROOT}/bin/gh"
    printf '%s\n' 'esac'
    [[ -z "${stub}" ]] || printf "exec '%s' \"\$@\"\n" "${stub}"
    printf '%s\n' "echo 'error connecting to api.github.com' >&2" \
      "echo 'check your internet connection or https://githubstatus.com' >&2" 'exit 1'
  } > "${ROOT}/bin/gh-rows"
  chmod +x "${ROOT}/bin/gh-rows"
  FX_GH="${ROOT}/bin/gh-rows"
  FX_CALLS+=("gh pr list --head story/omega" "gh pr list --head story/psi")
}

# flow's time_in_state over flow_rows_scene: an epic row named all and the all row, each with PRs.
fx_flow_rows_scene() {
  flow_rows_scene
  FX_ENV+=(SWARM_FLOW_SECTIONS=time_in_state)
  FX_CMD=(bash "${TREE}/bin/swarm.sh" flow --since "${FLOW_ROWS_SINCE}" --until "${FLOW_ROWS_UNTIL}")
}
