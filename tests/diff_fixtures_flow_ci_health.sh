# shellcheck shell=bash
# diff_fixtures_flow_ci_health.sh — tests/diff_run.sh's fixtures for flow's ci_health section:
# fx_flow_ci_health runs it through swarm.sh flow over flow_rows_scene, and fx_flow_ci_health_body runs
# it alone through flow_body over the same project and the same gh answers. diff_run.sh sources this
# file, and every other tests/diff_fixtures_*.sh, by a glob; its header says what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# cih_run <id> <sha> <workflow> <event> <conclusion> <attempt> <created> <started> <updated> — one run
# as gh run list --json prints it, each time a full UTC instant.
cih_run() {
  printf '{"databaseId":%s,"headSha":"%s","workflowName":"%s","event":"%s","status":"completed","conclusion":"%s","attempt":%s,"createdAt":"%s","startedAt":"%s","updatedAt":"%s"}' \
    "$@"
}

# cih_rest <id> <sha> <workflow> <event> <conclusion> <attempt> <created> — the same run as the REST
# runs listing gives it.
cih_rest() {
  printf '{"id":%s,"head_sha":"%s","name":"%s","event":"%s","status":"completed","conclusion":"%s","run_attempt":%s,"created_at":"%s"}' \
    "$@"
}

# cih_jobs <run id>-<attempt> <name> <started> <completed> [<name> <started> <completed>]... — that
# attempt's jobs listing, one page, slurped.
cih_jobs() {
  local id="$1" out="" sep=""; shift
  while [[ $# -gt 0 ]]; do
    out+="${sep}{\"name\":\"$1\",\"run_attempt\":${id##*-},\"started_at\":\"$2\",\"completed_at\":\"$3\"}"; sep=,; shift 3
  done
  printf '[{"jobs":[%s]}]\n' "${out}" > "${ROOT}/cih/jobs-${id}"
}

# cih_pr <n> <branch> <merged at> <sha>... — PR n's REST answers: the merged PR and its commits.
cih_pr() {
  local n="$1" b="$2" at="$3" c="" s; shift 3
  for s in "$@"; do c+="${c:+,}{\"sha\":\"${s}\"}"; done
  printf '{"head":{"ref":"%s"},"base":{"ref":"main"},"state":"closed","merged_at":"%s","updated_at":"%s"}\n' "${b}" "${at}" "${at}" > "${ROOT}/cih/pull-${n}"
  printf '[[%s]]\n' "${c}" > "${ROOT}/cih/commits-${n}"
}

# cih_scene — flow_rows_scene's project, with ${ROOT}/bin/gh-cih answering ci_health's own gh calls, as
# cmd/swarm/moved_reports_ci_test.go's stub does, from files under ${ROOT}/cih. The window's seven PRs (outcomes'
# #1 to #5, and #11 and #12) each have a branch, commits and completed runs:
#   #1 alpha   CI rerun to green on c1a: its first attempt failed, a flake
#   #2 beta    CI red then green on c2a, a flake; then green on c2b, its newest head
#   #3 gamma   CI green, and zizmor cancelled then rerun to green, which is neither red nor a flake
#   #4 delta   CI red, and never green
#   #5, #11 and #12 green
# So the health row is 7 PRs, 8 heads, a median of 25.0 minutes, 0.43 red runs per PR and 2 flakes,
# and the trend row is o/r's 7 PRs with none the window before. The runs listing of the window holds
# the same runs, and the failed logs of the two flaky attempts name tests/foo_test.sh in both and
# tests/bar_test.sh (a TIMEOUT) in #2's, so foo_test.sh's flaky test row counts 2 runs.
cih_scene() {
  local G="${ROOT}/cih" L="${OUTCOMES_LONG}"
  mkdir -p "${G}"
  flow_rows_scene "${ROOT}/bin/gh-cih"
  cih_pr 1 story/alpha 2026-11-02T15:00:00Z c1a
  cih_pr 2 story/beta 2026-11-05T10:00:00Z c2a c2b
  cih_pr 3 story/gamma 2026-11-07T12:00:00Z c3a
  cih_pr 4 story/delta 2026-11-08T15:00:00Z c4a
  cih_pr 5 "story/${L}" 2026-11-17T10:00:00Z c5a
  cih_pr 11 story/omega 2026-11-12T11:00:00Z c11a
  cih_pr 12 story/psi 2026-11-13T11:00:00Z c12a
  echo "[$(cih_run 101 c1a CI pull_request success 2 2026-11-02T12:05:00Z 2026-11-02T12:20:00Z 2026-11-02T12:35:00Z)]" > "${G}/runs-alpha"
  echo '{"conclusion":"failure"}' > "${G}/attempt-101-1"
  echo "[$(cih_run 203 c2b CI pull_request success 1 2026-11-04T13:00:00Z 2026-11-04T13:00:00Z 2026-11-04T13:12:00Z),
    $(cih_run 202 c2a CI pull_request success 1 2026-11-04T12:20:00Z 2026-11-04T12:20:00Z 2026-11-04T12:30:00Z),
    $(cih_run 201 c2a CI pull_request failure 1 2026-11-04T12:05:00Z 2026-11-04T12:05:00Z 2026-11-04T12:15:00Z)]" > "${G}/runs-beta"
  echo "[$(cih_run 301 c3a CI pull_request success 1 2026-11-07T10:05:00Z 2026-11-07T10:05:00Z 2026-11-07T10:20:00Z),
    $(cih_run 302 c3a zizmor pull_request success 2 2026-11-07T10:05:00Z 2026-11-07T10:08:00Z 2026-11-07T10:09:00Z)]" > "${G}/runs-gamma"
  echo '{"conclusion":"cancelled"}' > "${G}/attempt-302-1"
  echo "[$(cih_run 401 c4a CI pull_request failure 1 2026-11-08T11:05:00Z 2026-11-08T11:05:00Z 2026-11-08T11:30:00Z)]" > "${G}/runs-delta"
  echo "[$(cih_run 501 c5a CI pull_request success 1 2026-11-11T10:05:00Z 2026-11-11T10:05:00Z 2026-11-11T10:12:00Z)]" > "${G}/runs-${L}"
  echo "[$(cih_run 1101 c11a CI pull_request success 1 2026-11-12T10:00:00Z 2026-11-12T10:00:00Z 2026-11-12T10:30:00Z)]" > "${G}/runs-omega"
  echo "[$(cih_run 1201 c12a CI pull_request success 1 2026-11-13T09:30:00Z 2026-11-13T09:30:00Z 2026-11-13T10:30:00Z)]" > "${G}/runs-psi"
  cih_jobs 101-2 test 2026-11-02T12:20:00Z 2026-11-02T12:33:00Z lint 2026-11-02T12:20:00Z 2026-11-02T12:25:00Z
  cih_jobs 203-1 test 2026-11-04T13:00:00Z 2026-11-04T13:10:00Z build 2026-11-04T13:00:00Z 2026-11-04T13:03:00Z
  cih_jobs 301-1 test 2026-11-07T10:06:00Z 2026-11-07T10:18:00Z lint 2026-11-07T10:06:00Z 2026-11-07T10:09:00Z
  cih_jobs 401-1 test 2026-11-08T11:06:00Z 2026-11-08T11:28:00Z
  cih_jobs 501-1 test 2026-11-11T10:05:00Z 2026-11-11T10:11:00Z
  cih_jobs 1101-1 test 2026-11-12T10:01:00Z 2026-11-12T10:25:00Z lint 2026-11-12T10:01:00Z 2026-11-12T10:04:00Z
  cih_jobs 1201-1 test 2026-11-13T09:31:00Z 2026-11-13T10:20:00Z
  echo "[{\"total_count\":10,\"workflow_runs\":[$(cih_rest 101 c1a CI pull_request success 2 2026-11-02T12:05:00Z),
    $(cih_rest 201 c2a CI pull_request failure 1 2026-11-04T12:05:00Z),$(cih_rest 202 c2a CI pull_request success 1 2026-11-04T12:20:00Z),
    $(cih_rest 203 c2b CI pull_request success 1 2026-11-04T13:00:00Z),$(cih_rest 301 c3a CI pull_request success 1 2026-11-07T10:05:00Z),
    $(cih_rest 302 c3a zizmor pull_request success 2 2026-11-07T10:05:00Z),$(cih_rest 401 c4a CI pull_request failure 1 2026-11-08T11:05:00Z),
    $(cih_rest 501 c5a CI pull_request success 1 2026-11-11T10:05:00Z),$(cih_rest 1101 c11a CI pull_request success 1 2026-11-12T10:00:00Z),
    $(cih_rest 1201 c12a CI pull_request success 1 2026-11-13T09:30:00Z)]}]" > "${G}/window"
  printf '%s\t%s\t%s\n' test 'Run tests' '2026-11-02T12:15:00.0000000Z FAIL tests/foo_test.sh 12s' > "${G}/log-101-1"
  printf '%s\t%s\t%s\n' test 'Run tests' '2026-11-04T12:12:00.0000000Z FAIL tests/foo_test.sh 30s' \
    test 'Run tests' '2026-11-04T12:14:00.0000000Z TIMEOUT tests/bar_test.sh after 600s' > "${G}/log-201-1"

  # ci_health's calls, as cmd/swarm/moved_reports_ci_test.go's stub matches them; gh-rows hands each one here.
  { echo '#!/bin/sh'; echo "G='${G}'"; cat <<'CIH_STUB'; } > "${ROOT}/bin/gh-cih"
case "$*" in
"api repos/o/r/pulls/"*) cat "$G/pull-${2##*/}" ;;
"api --paginate --slurp repos/o/r/pulls/"*"/commits?per_page=100") cat "$G/commits-$(echo "$4" | cut -d/ -f5)" ;;
"run list -R o/r --branch story/"*) cat "$G/runs-${6#story/}" ;;
"api repos/o/r/actions/runs/"*"/attempts/"*) cat "$G/attempt-$(echo "$2" | cut -d/ -f6,8 | tr / -)" ;;
"api --paginate --slurp repos/o/r/actions/runs/"*"/attempts/"*"/jobs?per_page=100") cat "$G/jobs-$(echo "$4" | cut -d/ -f6,8 | tr / -)" ;;
"api --paginate --slurp repos/o/r/actions/runs?created=2026-11-01..2026-11-19&per_page=100") cat "$G/window" ;;
"run view "*" -R o/r --attempt "*" --log-failed") cat "$G/log-$3-$7" ;;
*) echo 'error connecting to api.github.com' >&2; exit 1 ;;
esac
CIH_STUB
  chmod +x "${ROOT}/bin/gh-cih"
  FX_ENV+=("SWARM_GH_CACHE=${ROOT}/proj/.swarm/gh-cache")
}

# cih_calls — FX_CALLS's ci_health calls, after what the fixture already names: a PR's read, its
# branch's runs, its newest head's jobs, and the flaky attempts' failed logs.
cih_calls() {
  FX_CALLS+=("gh api repos/o/r/pulls/11" "gh run list -R o/r --branch story/omega"
    "gh api --paginate --slurp repos/o/r/actions/runs/1101/attempts/1/jobs\\\\?per_page=100"
    "gh run view 101 -R o/r --attempt 1 --log-failed" "gh run view 201 -R o/r --attempt 1 --log-failed")
}

# flow's ci_health over cih_scene: the health row, o/r's trend row and the flaky test rows.
fx_flow_ci_health() {
  cih_scene
  cih_calls
  FX_ENV+=(SWARM_FLOW_SECTIONS=ci_health)
  FX_CMD=(bash "${TREE}/bin/swarm.sh" flow --since "${FLOW_ROWS_SINCE}" --until "${FLOW_ROWS_UNTIL}")
}

# ci_health alone, over the same project and gh answers, with the rows flow builds for it in
# SWARM_ROWS: each PR on the day of its build. It runs no outcomes, so it makes no pr list call.
fx_flow_ci_health_body() {
  local t=$'\t' u="${OUTCOMES_PR}"
  cih_scene
  FX_CALLS=()
  cih_calls
  FX_ENV+=("SWARM_ROWS=date${t}epic${t}pr
2026-11-02${t}e1${t}${u}/1
2026-11-04${t}e1${t}${u}/2
2026-11-07${t}e2${t}${u}/3
2026-11-16${t}e2${t}${u}/4
2026-11-16${t}e2${t}${u}/5
2026-11-12${t}all${t}${u}/11
2026-11-13${t}all${t}${u}/12")
  flow_body ci_health "${FLOW_ROWS_SINCE}" "${FLOW_ROWS_UNTIL}"
}
