# shellcheck shell=bash
# diff_fixtures_flow_model_fit.sh — tests/diff_run.sh's fixtures for flow's model_fit section:
# fx_flow_model_fit runs it through swarm.sh flow over flow_rows_scene, fx_flow_model_fit_body runs it
# alone through flow_body over rows of its own, and fx_flow_model_fit_fails runs it through
# flow_runner over rows with no attempts column. The section is internal/sections/flow_model_fit.go,
# once bin/lib/flow_model_fit.py. diff_run.sh sources this file, and every other
# tests/diff_fixtures_*.sh, by a glob; its header says what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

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

# MF_COLS: the outcomes columns model_fit reads, in the order mf_rows writes them.
MF_COLS="slug date epic attempts model effort kind risk pr pr_state story_merged merged_at started cost_usd subagent_cost_usd findings_fixed rework"

# mf_rows <row>... — SWARM_ROWS: MF_COLS as its header, then each row, its words the cells in
# MF_COLS's order and - an empty cell.
mf_rows() {
  local t=$'\t' rows r i line cells
  rows="${MF_COLS// /${t}}"
  for r in "$@"; do
    read -ra cells <<< "${r}"
    for i in "${!cells[@]}"; do
      [[ "${cells[i]}" != - ]] || cells[i]=""
    done
    printf -v line "%s${t}" "${cells[@]}"
    rows+=$'\n'"${line%"${t}"}"
  done
  printf '%s' "${rows}"
}

# model_fit alone, over outcomes' rows in SWARM_ROWS and the stories in SWARM_STORIES. Cell opus high
# code high <=300 bin/ holds five stories, so it prints its measures:
#   a1  merged on #1 in 120 minutes, $2.00 and $0.50 of subagents, 2 findings, reworked
#   a2  escalated: its retry on fable xhigh comes first in the rows, and the first build (attempts 1)
#       on opus high is the one it counts under; both on #2, which merged
#   a3  an open PR, #3, not merged: in flight, so out of the rate; its build has no cost
#   a4  an empty story_merged, as when outcomes could not ask gh: out of the rate
#   a5  merged on #5, with an escaped finding and an empty rework cell, so rework is unknown
# a6's build is before the window, so it counts nowhere. Cell sonnet medium docs - none root holds b1,
# whose touches name a function (g) after docs/a.md, then Makefile and LICENSE, files at the root, so
# root outnumbers docs/; b2's touches name docs/ files alone. Each prints its count alone. The by_risk
# block holds the same two groups. a1's subagents give the subagents row; b1's 0.00 adds none.
fx_flow_model_fit_body() {
  diff_empty_project
  mf_root_files
  local P="${ROOT}/proj" U=https://github.com/o/r/pull t=$'\t' x='bin/lib/x.py (new), bin/y.sh:f, g, docs/z.md'
  printf '%s\n' "2026-11-05${t}missed${t}${U}/5${t}x${t}escaped${t}escaped" \
    "2026-11-05${t}nit${t}${U}/1${t}x${t}declined${t}codex" > "${P}/.swarm/findings.tsv"
  FX_ENV=(TZ=UTC "SWARM_DASH_NOW=${OUTCOMES_NOW}" "SWARM_ROWS=$(mf_rows \
    "a1 2026-11-02 e1 1 opus high code high ${U}/1 MERGED true 2026-11-02T12:00:00Z 2026-11-02T10:00:00Z 2.00 0.50 2 1" \
    "a2 2026-11-04 e1 2 fable xhigh code high ${U}/2 MERGED true 2026-11-04T16:00:00Z 2026-11-04T09:00:00Z 3.00 0.00 1 0" \
    "a2 2026-11-03 e1 1 opus high code high ${U}/2 MERGED true 2026-11-04T16:00:00Z 2026-11-03T09:00:00Z 1.00 0.00 0 0" \
    "a3 2026-11-06 e1 1 opus high code high ${U}/3 OPEN false - 2026-11-06T09:00:00Z - - 1 -" \
    "a4 2026-11-07 e1 1 opus high code high ${U}/4 - - - 2026-11-07T09:00:00Z 1.00 0.00 0 -" \
    "a5 2026-11-08 e1 1 opus high code high ${U}/5 MERGED true 2026-11-08T10:30:00Z 2026-11-08T09:00:00Z 0.50 0.00 0 -" \
    "a6 2026-10-01 e1 1 opus high code high ${U}/9 MERGED true 2026-10-01T12:00:00Z 2026-10-01T09:00:00Z 9.00 0.00 0 0" \
    "b1 2026-11-10 e2 1 sonnet medium docs - ${U}/6 MERGED true 2026-11-10T12:00:00Z 2026-11-10T10:00:00Z 0.20 0.00 0 0" \
    "b2 2026-11-11 e2 1 sonnet medium docs - - - - - 2026-11-11T10:00:00Z 0.20 - 0 -")" \
    "SWARM_STORIES=a1${t}150${t}${x}
a2${t}150${t}${x}
a3${t}150${t}${x}
a4${t}150${t}${x}
a5${t}150${t}${x}
b1${t}${t}docs/a.md:f, g, Makefile, LICENSE
b2${t}${t}docs/b.md, docs/c.md:h")
  flow_body model_fit "${FLOW_ROWS_SINCE}" "${FLOW_ROWS_UNTIL}"
}

# model_fit through flow's runner over rows with no attempts column, so the section cannot pick a
# story's first build. The Python raised KeyError there, which flow_report.py printed as
# `error: model_fit: 'attempts'` under the heading, with a traceback on stderr; the Go fails through
# its Input's Fail with the same message. Both exit 1.
fx_flow_model_fit_fails() {
  diff_empty_project
  local t=$'\t'
  FX_ENV=(TZ=UTC "SWARM_ROWS=slug${t}date${t}epic${t}model
omega${t}2026-11-12${t}all${t}opus")
  flow_runner model_fit -- "${FLOW_ROWS_SINCE}" "${FLOW_ROWS_UNTIL}"
}
