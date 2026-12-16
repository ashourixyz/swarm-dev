# shellcheck shell=bash
# diff_fixtures_log_finding.sh — tests/diff_run.sh's fixtures for `swarm.sh log-finding [flags] <kind>
# <pr> <text>`, whose Go is cmd/swarm/logfinding.go and internal/logfinding. fx_log_finding compares
# the findings.tsv rows, the events.tsv lines and the output of each outcome, each refusal, the flags in
# either order and a text over 200 characters with a tab; fx_log_finding_body is the body fixture
# tests/nopy_test.sh bars programs for. bw_project (diff_fixtures_board_writers.sh) builds the project.
# diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says
# what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# LOG_FINDING_RUNS: the runs fx_log_finding's command makes, $1 the tree's swarm.sh. Each run's exit
# code is printed after it.
# shellcheck disable=SC2016 # the inner bash expands its own variables
LOG_FINDING_RUNS='sw() { bash "$1" log-finding "${@:2}"; echo "exit $?"; }
long="$(printf "x%.0s" {1..250})"
sw "$1" k o/r#1 a fixed finding
sw "$1" --filed k https://github.com/o/r/pull/2/files a filed one
sw "$1" --reviewer escaped k o/r#3 an escaped defect
for r in out-of-scope nit wrong deferred; do sw "$1" --declined "${r}" --reviewer codex k o/r#4 "a ${r} one"; done
sw "$1" --reviewer lead --round 2 --declined nit --because "the builder says so" k o/r#5 flags in one order
sw "$1" --because "the builder says so" --declined nit --round 2 --reviewer lead k o/r#5 flags in another
sw "$1" --round 0 k o/r#6 "$(printf "a\ttab and %s" "${long}")"
sw "$1" --declined wrong --because "$(printf "b\tc\n%s" "${long}")" k o/r#7 a long because
sw "$1" k o/r#8
sw "$1" k o/r#8 "   "
sw "$1"
sw "$1" --declined nit --reviewer escaped k o/r#9 t
sw "$1" --declined --reviewer codex k o/r#9 t
sw "$1" --declined maybe k o/r#9 t
sw "$1" --round x k o/r#9 t
sw "$1" --because why k o/r#9 t
sw "$1" --declined nit --because "  " k o/r#9 t
sw "$1" --reviewer bot k o/r#9 t
sw "$1" --reviewer "" k o/r#9 t
sw "$1" "Vacuous Test" o/r#9 t
sw "$1" "${long:0:40}" o/r#9 t
sw "$1" k "#12" t
sw "$1" k https://github.com/o/r/pull/1x2 t'

fx_log_finding() {
  bw_project
  FX_CMD=(bash -c "${LOG_FINDING_RUNS}" _ "${TREE}/bin/swarm.sh")
}

# The body: one finding logged, run without swarm.sh, whose own start runs awk (bin/swarm.sh's
# SWARM_SLEEP_SCALE check). A tree with bin/ported/log-finding runs the tree's binary directly with the
# frame set here, which reader_plugin_bin (diff_fixtures_plugin.sh) finds; a tree without it runs bash's
# finding_flags and record_finding with swarm.sh's kind rule. Either prints the recorded: line, which
# FX_EXPECT names whole, as tests/nopy_test.sh matches it.
fx_log_finding_body() {
  local p
  bw_project
  p="$(cd "${ROOT}/proj" && pwd -P)"
  FX_EXPECT="recorded vacuous-test (declined)"
  if [[ ! -f "${TREE}/bin/ported/log-finding" ]]; then
    # shellcheck disable=SC2016 # the inner bash expands its arguments
    FX_CMD=(bash -c 'SWARM_HOME="$1"; PROJECT_DIR="$2"; die() { echo "swarm: $*" >&2; exit 1; }
      . "$1/bin/lib/reports.sh" && eval "$(sed -n -e "/^FINDING_KIND_RE=/p" -e "/^FINDING_KIND_MAX=/p" "$1/bin/swarm.sh")" &&
      finding_flags --declined nit --reviewer codex && record_finding vacuous-test o/r#1 "a line" "${FINDING_OUTCOME}" "${FINDING_REVIEWER}"' _ "${TREE}" "${p}")
    return 0
  fi
  FX_ENV=("SWARMDEV_HOME=${TREE}" "SWARMDEV_PROJECT=${p}" "SWARMDEV_BOARD=${p}/docs"
    "SWARMDEV_FINDINGS_LOG=${p}/.swarm/findings.tsv" "SWARMDEV_FINDING_REVIEWERS=codex lead"
    "SWARMDEV_FINDING_KIND_RE=^[a-z0-9]+(-[a-z0-9]+)*\$" "SWARMDEV_FINDING_KIND_MAX=32")
  FX_CMD=("$(reader_plugin_bin)" log-finding --declined nit --reviewer codex vacuous-test o/r#1 a line)
}
