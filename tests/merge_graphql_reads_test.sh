#!/usr/bin/env bash
# merge_graphql_reads_test.sh — swarm.sh merge reads its head's check runs, statuses and workflow runs in
# one GraphQL query, as wait-pr's poll does, and prints and decides what the REST reads print and decide
# for the same checks: green, red, pending, no check runs, a red status and a pull_request workflow's run.
# Its wait for green on a head it made by merging the base in polls the same way. A recorded GraphQL
# budget under 2% of its limit, or a query that fails, sends the read to REST, said once on stderr. A
# REST read of the workflows that fails inside the GraphQL read refuses as the REST read's failure does,
# and one that fails on the network is read again by REST. The reply's budget goes to .swarm/gh-rate.
# On merge_fixture.sh, whose gh stub answers the GraphQL query from the same fixtures as the REST reads
# while ${FX}/gq exists, and fails it with a 404 otherwise: each case runs both ways (both).
# shellcheck disable=SC2153,SC2154 # merge_fixture.sh sets URL, rc and the rest
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${tmp}" ] || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
trap 'stop_test_group; chmod -R u+rwx "${ROOT}" 2>/dev/null; rm -rf "${ROOT}"' EXIT
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config"
# shellcheck source=merge_fixture.sh disable=SC1091 # CI lints without -x; shellcheck -x lints it
. "$(dirname "${BASH_SOURCE[0]}")/merge_fixture.sh"
# Merging the base in waits for the new head's CI, whose first read also reads its workflows: 60 s for it.
# shellcheck disable=SC2034 # merge_fixture.sh's merge reads it
MERGE_CI=60

RATE="${P}/.swarm/gh-rate"
FAILED="the GraphQL read of o/r failed (gh: Not Found (HTTP 404)), so polls read it by REST until one succeeds"
# head_reads <sha> — merge's REST reads of <sha>'s checks in gh.log: check runs, statuses, workflow runs.
head_reads() { grep -cE "commits/$1/(check-runs|status)|actions/runs\?head_sha=$1" "${ROOT}/gh.log" || true; }
# gq_reads — the GraphQL reads of a head's checks in gh.log.
gq_reads() { grep -c 'statusCheckRollup' "${ROOT}/gh.log" || true; }
# both <setup> — run merge on ${URL} twice from fresh fixtures that <setup> (a function) finishes: by
# GraphQL (${FX}/gq), then with the GraphQL query failing. GQ and REST hold each run's output and exit,
# REST with the fallback lines taken out; GQ_LOG and REST_LOG each run's gh calls; GQ_EVENTS the GraphQL
# run's events.tsv lines; REST_SAID the fallback lines, one a line.
both() {
  fresh; "$1"; : > "${FX}/gq"; merge "${URL}"
  GQ="$(cat "${ROOT}/out"; echo "exit ${rc}")"; GQ_LOG="$(cat "${ROOT}/gh.log")"; GQ_EVENTS="$(events)"
  fresh; "$1"; merge "${URL}"
  REST="$(grep -vF "${FAILED}" "${ROOT}/out"; echo "exit ${rc}")"; REST_LOG="$(cat "${ROOT}/gh.log")"
  REST_SAID="$(grep -F "${FAILED}" "${ROOT}/out" || true)"
}
# same <name> <setup> <said> — both ways print the same and exit the same, saying <said> (ok: the GraphQL
# run merged, events.tsv's merge s ok); the GraphQL run
# reads ${H1}'s checks in one GraphQL call and none by REST, and says nothing of REST; the REST run reads
# them by REST after its failed GraphQL call, saying so once.
same() {
  both "$2"
  is "$1: GraphQL prints and exits as REST does" "${REST}" "${GQ}"
  if [[ "$3" == ok ]]; then check "$1: merges" grep -qxF "merge s ok" <<< "${GQ_EVENTS}"
  else check "$1: says $3" grep -qF -- "$3" <<< "${GQ}"; fi
  is "$1: by GraphQL, one GraphQL read of the head's checks" 1 "$(grep -c statusCheckRollup <<< "${GQ_LOG}" || true)"
  is "$1: by GraphQL, no REST read of the head's checks" 0 "$(grep -cE "commits/${H1}/(check-runs|status)|actions/runs\?head_sha=${H1}" <<< "${GQ_LOG}" || true)"
  is "$1: by GraphQL, nothing said of REST" 0 "$(grep -c 'read it by REST\|read by REST' <<< "${GQ}" || true)"
  is "$1: with the query failing, said once" "swarm: merge: ${FAILED}" "${REST_SAID}"
  check "$1: with the query failing, the head's check runs read by REST" grep -qF "commits/${H1}/check-runs" <<< "${REST_LOG}"
}

# --- each verdict, by GraphQL and by REST, from the same fixtures ---
green() { :; }
same "a green head" green ok
red() { checks "${FX}/${H1}.checks" "$(run test completed failure)" "$(run lint completed success)"; }
same "a red head" red "merge: the head 1111111 is not green: test (failure) https://github.com/o/r/runs/test"
pending() { checks "${FX}/${H1}.checks" "$(run test in_progress)" "$(run lint completed success)"; }
same "a pending head" pending "merge: the head 1111111 is not green: test (in_progress)"
none() { checks "${FX}/${H1}.checks"; }
same "a head with no check runs" none "merge: the head 1111111 is not green: no check runs"
red_status() { statuses "${FX}/${H1}.status" '{"context":"ci/ext","state":"failure","target_url":"https://ci.example/1"}'; }
same "a head with a red commit status" red_status "merge: the head 1111111 is not green: ci/ext (failure) https://ci.example/1"
# A workflow every pull_request into main runs (pr.yml), whose run comes from the head's check suites.
pr_wf() {
  echo '[{"name":"pr.yml","path":".github/workflows/pr.yml","type":"file"}]' > "${FX}/workflows.${H1}"
  printf 'name: pr\non:\n  pull_request:\n    branches: [main]\n' > "${FX}/wf.pr.yml"
}
pr_run() {
  printf '{"id":1,"name":"pr","path":".github/workflows/pr.yml","event":"pull_request","head_sha":"%s","status":"%s","conclusion":%s,"html_url":"u"}' \
    "${H1}" "$1" "$2"
}
wf_running() { pr_wf; wfruns "${FX}/${H1}.runs" "$(pr_run in_progress null)"; }
same "a head whose pull_request workflow is still running" wf_running "merge: the head 1111111 is not green: .github/workflows/pr.yml (in_progress)"
wf_none() { pr_wf; wfruns "${FX}/${H1}.runs"; }
same "a head with no run of a pull_request workflow" wf_none "merge: the head 1111111 is not green: .github/workflows/pr.yml (no run on 1111111)"
wf_green() { pr_wf; wfruns "${FX}/${H1}.runs" "$(pr_run completed '"success"')"; }
same "a head whose pull_request workflow ran green" wf_green ok

# --- the reply's budget goes to .swarm/gh-rate, after the REST line, which stays ---
reset=$(($(date +%s) + 3600))
fresh; : > "${FX}/gq"; echo "1234 5000 ${reset}" > "${FX}/gq.rate"; echo "4500 5000 77" > "${RATE}"; merge "${URL}"
is "merge by GraphQL records the reply's budget after REST's line" "4500 5000 77
graphql 1234 5000 ${reset}" "$(cat "${RATE}" 2>/dev/null)"

# --- a recorded GraphQL budget under 2% of its limit: REST's reads, said once, the same merge ---
fresh; : > "${FX}/gq"; echo "graphql 50 5000 ${reset}" > "${RATE}"; merge "${URL}"
is "under 2% of the GraphQL budget: merges as by GraphQL" 0 "${rc}"
is "under 2% of the GraphQL budget: no GraphQL read of the head's checks" 0 "$(gq_reads)"
is "under 2% of the GraphQL budget: the head's checks read by REST" 2 "$(head_reads "${H1}")"
is "under 2% of the GraphQL budget: said once" 1 "$(grep -cF "swarm: merge: GitHub's GraphQL budget is nearly spent (50 of 5000 points left), so polls read by REST until it resets at" "${ROOT}/out" || true)"
# One whose reset has passed is an earlier hour's: merge reads by GraphQL.
fresh; : > "${FX}/gq"; echo "graphql 50 5000 $(($(date +%s) - 60))" > "${RATE}"; merge "${URL}"
is "a nearly spent GraphQL budget whose reset has passed leaves merge on GraphQL" "0 1 0" "${rc} $(gq_reads) $(head_reads "${H1}")"

# --- a REST read of the workflows that fails inside the GraphQL read ---
# An HTTP error refuses at once, as the REST read's does, naming it; no REST read of the checks follows.
fresh; : > "${FX}/gq"; pr_wf; : > "${FX}/workflows.${H1}.1.fail"; merge "${URL}"
refused "a workflows read that fails by HTTP inside the GraphQL read" "is not green: error gh api repos/o/r/contents/.github/workflows?ref=${H1}: gh: HTTP 502"
is "a workflows read that fails by HTTP: no REST read of the head's checks" 0 "$(head_reads "${H1}")"
# One on the network is read again by REST, which finds the workflow's run and goes green.
fresh; : > "${FX}/gq"; pr_wf; wfruns "${FX}/${H1}.runs" "$(pr_run completed '"success"')"
echo "gh: Get https://api.github.com/x: dial tcp: i/o timeout" > "${FX}/workflows.${H1}.1.fail"; merge "${URL}"
is "a workflows read that fails on the network inside the GraphQL read: read again by REST, merged" 0 "${rc}"
check "that REST read reads the head's check runs" grep -qF "commits/${H1}/check-runs" "${ROOT}/gh.log"

# --- merge's wait for green on a head it made by merging the base in polls by GraphQL ---
H3=3333333333333333333333333333333333333333; B=bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb
PRX='{"filename":"bin/pr.sh","status":"modified","sha":"p1"}'
# moved — main gained bin/x.sh after ${H1}'s CI ran, and GitHub's merge of main into the PR's branch makes
# ${H3} (as merge_base_update_wait_test.sh's moves): pending on its first read, then green.
moved() {
  local x='{"filename":"bin/x.sh","status":"modified","sha":"bbbbbbb"}'
  echo "{\"ahead_by\":1,\"files\":[${x}]}" > "${FX}/behind.${H1}"
  echo "${H3}" > "${FX}/update-head.${H1}"; echo '{"message":"Updating pull request branch."}' > "${FX}/update"
  printf '{"committer":{"login":"web-flow"},"commit":{"verification":{"verified":true}},"parents":[{"sha":"%s"},{"sha":"%s"}]}\n' "${H1}" "${B}" > "${FX}/commit.${H3}"
  echo "{\"files\":[${x}]}" > "${FX}/compare.${H1}...${H3}"; echo "{\"files\":[${x}]}" > "${FX}/compare.${H1}...${B}"
  echo "{\"files\":[${PRX}]}" > "${FX}/compare.${B}...${H1}"
  printf '{"commit":{"sha":"%s"}}\n' "${B}" > "${FX}/basehead"
  checks "${FX}/${H3}.checks" "$(run test completed success)"; statuses "${FX}/${H3}.status"
  checks "${FX}/${H3}.checks.1" "$(run test in_progress)"
}
both moved
is "a moved base: by GraphQL merges the new head, printing what REST prints" "${REST}" "${GQ}"
check "a moved base: merged at the new head" grep -qxF "pr merge 7 --repo o/r --squash --match-head-commit ${H3}" <<< "${GQ_LOG}"
is "a moved base: by GraphQL, no REST read of the new head's checks" 0 "$(grep -cE "commits/${H3}/(check-runs|status)" <<< "${GQ_LOG}" || true)"
is "a moved base: by GraphQL, the head and each of the new head's two polls read in one GraphQL call each" 3 "$(grep -c statusCheckRollup <<< "${GQ_LOG}" || true)"
is "a moved base: with the query failing, merge and its wait each say so once" "swarm: merge: ${FAILED}
swarm: wait-pr: ${FAILED}" "${REST_SAID}"

finish "merge GraphQL reads"
