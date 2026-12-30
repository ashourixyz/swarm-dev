# shellcheck shell=bash
# diff_fixtures_flow_runner.sh — tests/speed_run.sh's flow_runner, which runs flow's section runner over
# hand-written inputs. A runner fixture keeps the runner's
# `## <name>` lines and its exit, so a section that raises prints `error: <name>: <message>` and exits 1
# on both trees: flow_body drops the runner, and swarm.sh flow rebuilds its rows through outcomes, so
# neither reaches a section's failure from a rows file a fixture writes. speed_run.sh sources this file,
# and every other tests/diff_fixtures_*.sh, by a glob; its header says what a fixture sets.
# shellcheck disable=SC2034 # speed_run.sh reads the FX_ settings

# FLOW_RUNNER_PROBE: the section name flow_runner hands flow_body to take its command apart. No marker
# can have it, so flow_body always gives its Python form, whose shape flow_runner checks.
FLOW_RUNNER_PROBE='<flow_runner>'

# flow_runner [<name>...] [-- <since> <until> <epic>] — set FX_CMD to run flow's section runner over
# the project ${ROOT}/proj (build it first), with flow_sections' 12 context arguments, then the names
# (none runs every section). It takes the 12 arguments, and FX_ENV, from flow_body
# (diff_fixtures_flow_body.sh), so the two never drift: the window and epic after `--` go to flow_body
# as they are, each list in FX_ENV is empty and a word the fixture set in FX_ENV before the call comes
# after the defaults, so it wins. It adds SWARM_SECTION_BIN, the tree's swarm.sh, so the Python
# runner's run_go starts a Go section as `swarm.sh _section flow <name> <the 12 arguments>`, the form
# flow_body runs a marked section in. On a tree with bin/lib/flow_report.py, an older one such as a PR's
# base from before flow moved onto _flow-sections or the release tag a stage's exit run diffs from, it
# runs `python3 bin/lib/flow_report.py`, with bin/gh-shim first on PATH and SWARM_GH_LOG set, as
# flow_body does; on one without, `swarm.sh _flow-sections`, the runner flow runs. It fails the
# fixture when flow_body's command is not the shape it reads, so a change there is red here, not a
# quiet drift.
flow_runner() {
  local names=() n cmd args
  while [[ $# -gt 0 && "$1" != -- ]]; do names+=("$1"); shift; done
  [[ $# -eq 0 ]] || shift
  FX_ENV=("SWARM_SECTION_BIN=${TREE}/bin/swarm.sh" ${FX_ENV[@]+"${FX_ENV[@]}"})
  flow_body "${FLOW_RUNNER_PROBE}" "$@"
  cmd=("${FX_CMD[@]}")
  n=${#cmd[@]}
  if [[ "${n}" -ne 20 || "${cmd[6]}" != "${TREE}/bin/lib/flow_report.py" || "${cmd[19]}" != "${FLOW_RUNNER_PROBE}" ]]; then
    echo "flow_runner: flow_body's command is not (bash -c <script> flow_body <shim> <gh log> <flow_report.py> <12 arguments> <name>); read its new shape here" >&2
    return 1
  fi
  args=("${cmd[@]:7:12}")
  if [[ -e "${TREE}/bin/lib/flow_report.py" ]]; then
    # shellcheck disable=SC2016 # the inner shell expands its own arguments
    FX_CMD=(bash -c 'PATH="$1:${PATH}" SWARM_GH_LOG="$2" exec python3 "${@:3}"' flow_runner
      "${cmd[4]}" "${cmd[5]}" "${TREE}/bin/lib/flow_report.py" "${args[@]}" ${names[@]+"${names[@]}"})
  else
    FX_CMD=(bash "${TREE}/bin/swarm.sh" _flow-sections "${args[@]}" ${names[@]+"${names[@]}"})
  fi
}
