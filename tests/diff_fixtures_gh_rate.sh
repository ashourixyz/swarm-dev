# shellcheck shell=bash
# diff_fixtures_gh_rate.sh — tests/speed_run.sh's fixtures for rate_backoff (bin/lib/merge.sh), which runs
# the binary's _rate-backoff (cmd/swarm/rate_backoff.go): wait-pr's pause read from a low REST budget
# and from a low GraphQL one in .swarm/gh-rate, and the body fixture tests/nopy_list.txt names. Each
# wait-pr runs on diff_fixtures_ci_gate.sh's project, whose gh stub writes no reply headers, so the REST
# line stays as the fixture wrote it, and whose GraphQL poll 404s unless the fixture writes ${FX}/gq. A
# spent budget's wait and its said line are gh_rate_backoff_test.sh's, as _ci-gate's own REST read
# waits on a spent budget before wait-pr's pause comes.
# speed_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says
# what a fixture sets.
# shellcheck disable=SC2034,SC2154 # speed_run.sh reads the FX_ settings; merge_fixture.sh sets P, FX, URL and the rest

# GH_RATE_RESET: the budgets' reset, far ahead, so a reading stays live.
GH_RATE_RESET=4102444800

# gh_rate_wait_pr <remaining> — diff_ci_gate_project's project, its REST budget <remaining> of 5000, and
# ${H1}'s check in progress at the first read.
gh_rate_wait_pr() {
  diff_ci_gate_project
  printf '%s 5000 %s\n' "$1" "${GH_RATE_RESET}" > "${P}/.swarm/gh-rate"
  checks "${FX}/${H1}.checks.1" "$(run test in_progress)"
  diff_ci_gate_calls "${H1}"
}

# Under 20% of the budget left (900 of 5000): the pause after the pending read is two polls long, and
# the next read finds the check green; exit 0, with no said line. tests/speed_list.txt times it, as a
# run of rate_backoff through swarm.sh.
fx_rate_backoff() {
  gh_rate_wait_pr 900
  FX_CMD=(bash "${TREE}/bin/swarm.sh" wait-pr --head "${H1}" "${URL}")
}
