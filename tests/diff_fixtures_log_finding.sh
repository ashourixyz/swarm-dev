# shellcheck shell=bash
# diff_fixtures_log_finding.sh — tests/speed_run.sh's fixtures for `swarm.sh log-finding [flags] <kind>
# <pr> <text>`, whose Go is cmd/swarm/logfinding.go and internal/logfinding. fx_log_finding compares
# the findings.tsv rows, the events.tsv lines and the output of each outcome, each refusal, the flags in
# either order and a text over 200 characters with a tab
# bw_project (diff_fixtures_board_writers.sh) builds the project.
# speed_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says
# what a fixture sets.
# shellcheck disable=SC2034 # speed_run.sh reads the FX_ settings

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
