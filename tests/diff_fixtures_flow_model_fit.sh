# shellcheck shell=bash
# diff_fixtures_flow_model_fit.sh — tests/speed_run.sh's fixtures for flow's model_fit section:
# fx_flow_model_fit runs it through swarm.sh flow over flow_rows_scene. The section is internal/sections/flow_model_fit.go,
# once bin/lib/flow_model_fit.py. speed_run.sh sources this file, and every other
# tests/diff_fixtures_*.sh, by a glob; its header says what a fixture sets.
# shellcheck disable=SC2034 # speed_run.sh reads the FX_ settings

# mf_root_files — a Makefile and a LICENSE at the project's root, so a touches entry that names one
# bare is a file there, in the root area.
mf_root_files() {
  touch "${ROOT}/proj/Makefile" "${ROOT}/proj/LICENSE"
}

# model_fit through swarm.sh flow, over flow_rows_scene's builds, with omega's and psi's stories given
# a risk, an estimate_lines and touches: omega's name a function after a file and a bare Makefile, a
# file at the root; psi's are all under docs/. outcomes_scene puts TZ in FX_ENV, and the window ends
# before OUTCOMES_NOW's day.
fx_flow_model_fit() {
  flow_rows_scene
  mf_root_files
  outcomes_story omega ready "kind: code" "epic: all" "risk: high" "estimate_lines: 150" \
    "touches: [bin/x.sh:f, g, Makefile, LICENSE, docs/a.md]"
  outcomes_story psi ready "kind: code" "epic: all" "risk: low" "estimate_lines: 400" \
    "touches: [docs/b.md, docs/c.md:h]"
  FX_ENV+=(SWARM_FLOW_SECTIONS=model_fit)
  FX_CMD=(bash "${TREE}/bin/swarm.sh" flow --since "${FLOW_ROWS_SINCE}" --until "${FLOW_ROWS_UNTIL}")
}

# MF_COLS: the outcomes columns model_fit reads, in the order a row writes them.
MF_COLS="slug date epic attempts model effort kind risk pr pr_state story_merged merged_at started cost_usd subagent_cost_usd findings_fixed rework"
