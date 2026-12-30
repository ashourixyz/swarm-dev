# shellcheck shell=bash
# diff_fixtures_intervene.sh — tests/speed_run.sh's fixtures for `swarm.sh intervene <kind> <cause>
# "<one line>"`, whose Go is cmd/swarm/intervene.go and internal/intervene. fx_intervene compares the
# events.tsv lines and the output of each kind and cause, each refusal and an events file that cannot
# be written. bw_project
# (diff_fixtures_board_writers.sh) builds the project. speed_run.sh sources this file, and every other
# tests/diff_fixtures_*.sh, by a glob; its header says what a fixture sets.
# shellcheck disable=SC2034 # speed_run.sh reads the FX_ settings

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
