# shellcheck shell=bash
# diff_fixtures_intervene.sh — tests/diff_run.sh's fixtures for `swarm.sh intervene <kind> <cause>
# "<one line>"`, whose Go is cmd/swarm/intervene.go and internal/intervene. fx_intervene compares the
# events.tsv lines and the output of each kind and cause, each refusal and an events file that cannot
# be written; fx_intervene_body is the body fixture tests/nopy_test.sh bars programs for. bw_project
# (diff_fixtures_board_writers.sh) builds the project. diff_run.sh sources this file, and every other
# tests/diff_fixtures_*.sh, by a glob; its header says what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# INTERVENE_RUNS: the runs fx_intervene's command makes, $1 the tree's swarm.sh and $2 a project whose
# events.tsv is a folder. The kinds and causes are read from the refusals' lists, so the fixture keeps
# no copy of them: each kind with the first cause, then the first kind with each cause, then the
# refusals (an unknown kind, an unknown cause, the old form with no cause, a blank line, no line) and
# the unwritable log. Each run's exit code is printed after it.
# shellcheck disable=SC2016 # the inner bash expands its own variables
INTERVENE_RUNS='sw() { bash "$1" intervene "${@:2}"; echo "exit $?"; }
kinds="$(bash "$1" intervene nokind x y 2>&1 | sed -n "s/^swarm: intervene: the kind must be one of \(.*\), not .*/\1/p")"
read -r kind _ <<< "${kinds}"
causes="$(bash "$1" intervene "${kind}" nocause y 2>&1 | sed -n "s/^swarm: intervene: the cause must be one of \(.*\), not .*/\1/p")"
read -r cause _ <<< "${causes}"
for k in ${kinds}; do sw "$1" "${k}" "${cause}" "a ${k} line"; done
for c in ${causes}; do sw "$1" "${kind}" "${c}" "a" "${c}" "line"; done
sw "$1" lead-typo "${cause}" "a line"
sw "$1" "${kind}" flaky-tests "a line"
sw "$1" "${kind}" "the old form"
sw "$1" "${kind}" "${cause}" "  "
sw "$1" "${kind}" "${cause}"
cd "$2" || exit 9
sw "$1" "${kind}" "${cause}" "a line"'

fx_intervene() {
  bw_project
  local ro="${ROOT}/ro"
  cp -R "${ROOT}/proj" "${ro}"
  mkdir "${ro}/.swarm/events.tsv"
  FX_CMD=(bash -c "${INTERVENE_RUNS}" _ "${TREE}/bin/swarm.sh" "${ro}")
}

# The body: one incident logged, run without swarm.sh, whose own start runs awk (bin/swarm.sh's
# SWARM_SLEEP_SCALE check). A tree with bin/ported/intervene runs the tree's binary directly with the
# frame set here, which reader_plugin_bin (diff_fixtures_plugin.sh) finds; a tree without it runs bash's
# intervene with agents.sh's append_event and swarm.sh's plugin_version. Either prints the logged: line,
# which FX_EXPECT names whole, as tests/nopy_test.sh matches it.
fx_intervene_body() {
  local p
  bw_project
  p="$(cd "${ROOT}/proj" && pwd -P)"
  FX_EXPECT="logged: lead-hand: a line (cause=other)"
  if [[ ! -f "${TREE}/bin/ported/intervene" ]]; then
    # shellcheck disable=SC2016 # the inner bash expands its arguments
    FX_CMD=(bash -c 'SWARM_HOME="$1"; PROJECT_DIR="$2"; die() { echo "swarm: $*" >&2; exit 1; }
      . "$1/bin/lib/agents.sh" && eval "$(sed -n -e "/^INTERVENE_KINDS=/p" -e "/^INTERVENE_CAUSES=/p" \
        -e "/^plugin_version()/,/^}/p" -e "/^intervene()/,/^}/p" "$1/bin/swarm.sh")" &&
      intervene lead-hand other "a line"' _ "${TREE}" "${p}")
    return 0
  fi
  FX_ENV=("SWARMDEV_HOME=${TREE}" "SWARMDEV_PROJECT=${p}" "SWARMDEV_BOARD=${p}/docs" "SWARMDEV_EVENTS_LOG=${p}/.swarm/events.tsv")
  FX_CMD=("$(reader_plugin_bin)" intervene lead-hand other "a line")
}
