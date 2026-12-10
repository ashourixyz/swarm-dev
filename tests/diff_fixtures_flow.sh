# shellcheck shell=bash
# diff_fixtures_flow.sh — tests/diff_run.sh's fixtures for swarm.sh flow. Each runs on
# diff_fixtures_cmds.sh's empty project and makes no gh or herdr call, so FX_CALLS names none.
# diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says
# what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# flow's section runner with two Go sections that read only the logs, so neither calls gh. It drops in
# no section of its own: both run by their markers bin/sections/flow/<name>, on the base and the head.
# So against a base whose flow still runs Python's bin/lib/flow_report.py, the run checks that it and
# the binary's _flow-sections print the same headings, blank lines and exit.
fx_flow_sections() {
  diff_empty_project
  FX_ENV=(SWARM_FLOW_SECTIONS="incidents run_times")
  FX_CMD=(bash "${TREE}/bin/swarm.sh" flow --since 2026-10-01)
}

# flow's whole section runner, given no names, so every section with a marker runs, over cih_scene's
# project: flow_rows_scene's builds, with ci_health's own gh calls answered. SWARM_ROWS is swarm.sh
# outcomes' rows over the scene, run in the build as flow runs it (SWARM_REWORK_SINCE the window's
# start), its recurring block dropped, and the gh cache folder is as that run left it. FX_GH answers
# every section's calls: outcomes', ci_health's, and any other one with the error gh gives with no
# network. Through flow_runner, a base with bin/lib/flow_report.py runs the Python runner over the Go
# sections, and a head without it runs `swarm.sh _flow-sections`, so tests/nopy_list.txt's
# flow_sections_body line shows that flow's sections start no python3.
fx_flow_sections_body() {
  local P rows
  cih_scene
  P="$(cd "${ROOT}/proj" && pwd -P)"
  mkdir -p "${ROOT}/rows-bin"
  ln -s "${ROOT}/bin/gh-rows" "${ROOT}/rows-bin/gh"
  rows="$(cd "${P}" && dataset_build_env env "PATH=${ROOT}/rows-bin:${PATH}" "SWARM_REWORK_SINCE=${FLOW_ROWS_SINCE}" \
    bash "${TREE}/bin/swarm.sh" outcomes)"
  rows="$(sed '/^$/,$d' <<< "${rows}")"
  FX_CALLS=()
  cih_calls
  FX_ENV+=("SWARM_ROWS=${rows}")
  flow_runner -- "${FLOW_ROWS_SINCE}" "${FLOW_ROWS_UNTIL}"
}
