# shellcheck shell=bash
# diff_fixtures_outcomes_rows.sh — tests/diff_run.sh's fixture for the row reader behind swarm.sh
# outcomes: the binary's _outcomes-rows entry against bin/lib/outcomes_rows.py, the helper it
# replaces. It runs over outcomes_scene's project (tests/diff_fixtures_outcomes.sh), with the
# arguments and environment outcomes_report (bin/lib/reports.sh) hands the reader. A tree with the
# entry's marker under bin/ported/ runs `swarm.sh _outcomes-rows`; an older tree runs the Python.
# diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says
# what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# OR_MODEL: the escalate role's model the scene's escalate builds ran on, as policy escalate gives it.
OR_MODEL=fable

# outcomes_rows_args <since> — the reader's six arguments over outcomes_scene's project, as
# outcomes_report passes them: agents.tsv, events.tsv, since, the projects folder, the builder roles
# and close's archive.
outcomes_rows_args() {
  local P="${ROOT}/proj"
  printf '%s\n' "${P}/.swarm/agents.tsv" "${P}/.swarm/events.tsv" "$1" "${ROOT}/claude-config/projects" \
    "${OJ_BUILDER_ROLES}" "${P}/.swarm/sessions"
}

# outcomes_rows_of <since> — the rows TREE's reader prints over outcomes_scene's project, run in the
# fixture's build with the environment outcomes_report gives it: the entry on a tree with its marker,
# else the Python.
outcomes_rows_of() {
  local args=() a
  while IFS= read -r a; do args+=("${a}"); done < <(outcomes_rows_args "$1")
  if [[ -f "${TREE}/bin/ported/_outcomes-rows" ]]; then
    (cd "${ROOT}/proj" && dataset_build_env SWARM_ESCALATE_MODEL="${OR_MODEL}" bash "${TREE}/bin/swarm.sh" _outcomes-rows "${args[@]}")
  else
    TZ=UTC SWARM_DASH_NOW="${OUTCOMES_NOW}" SWARM_ESCALATE_MODEL="${OR_MODEL}" python3 "${TREE}/bin/lib/outcomes_rows.py" "${args[@]}"
  fi
}

# fx_outcomes_rows_body — the reader over outcomes_scene from 2026-11-04 on: alpha's row is left out,
# beta's two builds of that day are kept, and every build is paired, so gamma's retry is attempt 2
# and beta's opus build a rung of the sonnet one, which the step-up closes. delta's escalate build
# takes its escalation steps, the cut name's build with no log takes its escalate and drop, gamma's
# first build reads close's .jsonl.gz copy, and the line whose time does not parse goes to no build.
# Its FX_EXPECT is the cut name's escalate build's row, with no session log: no cost or tokens, -
# for pulls, and the escalate and drop times, each <time> as nopy_test.sh reads the kept stdout, where
# diff_run.sh masks a time. No gh call is made.
fx_outcomes_rows_body() {
  local args=() a
  outcomes_scene
  while IFS= read -r a; do args+=("${a}"); done < <(outcomes_rows_args 2026-11-04)
  FX_ENV+=(SWARM_ESCALATE_MODEL="${OR_MODEL}")
  FX_CALLS=()
  FX_EXPECT="$(printf '%s\t' 2026-11-16 "${OUTCOMES_CUT}" escalate fable xhigh '' '' 0 0 0 0 1 - '' '' '' '' '' '' \
    '<time>' '' '' '' '' '<time>' '' '' '')"
  if [[ -f "${TREE}/bin/ported/_outcomes-rows" ]]; then
    FX_CMD=(bash "${TREE}/bin/swarm.sh" _outcomes-rows "${args[@]}")
  else
    FX_CMD=(python3 "${TREE}/bin/lib/outcomes_rows.py" "${args[@]}")
  fi
}
