#!/usr/bin/env bash
# gh_graphql_polls_test.sh — wait-pr and watch poll by one GraphQL query each, so their polls spend
# GitHub's GraphQL budget, not REST's. A wait-pr poll reads the PR's head fields and its head's checks in
# one GraphQL call, and prints what the REST reads print for the same checks: green, red, pending, a
# conflict, and a pull_request workflow's run. Its first judged poll also reads the PR's workflow files
# once, by REST, as before; every poll after it is that one call. A watch poll reads each repo's open-PR
# list, their mergeable states and their check runs in one GraphQL call. A GraphQL read that fails, or a
# recorded GraphQL budget under 2% of its limit, sends the poll to the REST reads, said once on stderr.
# The reply's budget (rateLimit) is the `graphql` line of .swarm/gh-rate, beside the REST line the gh
# shim writes, each writer keeping the other's line. The pause after a GraphQL poll follows GraphQL's
# budget, as gh_rate_backoff_test.sh's follow REST's: twice the interval under 20%, four times under 10%.
# A spent REST budget does not slow a GraphQL poll.
# gh is a stub: it logs each call to gh.log (a GraphQL call as `api graphql`) and answers both paths from
# the same files. The PR is ${URL}, head ${H}, on story/s1 into main, one file changed, no workflow file
# unless a case writes ${FX}/wf. The nth poll's check runs are ${FX}/runs.<n>.json, else ${FX}/runs.json
# (REST's shape, a JSON array); a poll is GraphQL's call or REST's check-runs read, whichever it makes.
# Statuses are ${FX}/statuses.json, workflow runs ${FX}/wruns.<n>.json, else ${FX}/wruns.json; the
# mergeable state ${FX}/mergeable (else MERGEABLE). GraphQL's reply carries rateLimit from ${FX}/gq.rate
# (`<remaining> <limit> <reset epoch>`, else 4000 of 5000 an hour ahead); with ${FX}/gq.fail the GraphQL
# call fails, with ${FX}/gq.body it fails printing an error body on stdout after its stderr line, with ${FX}/gq.notice it prints a notice on stderr first, with ${FX}/gq.empty it exits 0 printing nothing, and with ${FX}/gq.spent it and pr view (gh's
# GraphQL head read) fail on a spent GraphQL budget. ${FX}/gq.oid is the last commit's oid in that reply (else ${H}), ${FX}/gq.ctx its count of
# checks (else as many as it lists), ${FX}/gq.prs the count of open PRs (else 1), so a case can make a reply
# that cannot stand in for REST's reads. With ${FX}/rate, a REST read with -i prints that budget's headers
# first, as gh -i does.
# sleep is a stub: it logs each pause to ${FX}/sleeps and returns at once; with ${FX}/stop it sends its
# caller a TERM, which ends the loop, on the pause that file names.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"
unset SWARM_GH_VIA SWARM_GH_CALLER SWARM_GH_LOG SWARM_AGENT SWARM_GH_ETAG SWARM_GH_RATE WAIT_PR_FRESH

SWARM="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)/bin/swarm.sh"
tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${tmp}" ] || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
trap 'stop_test_group; rm -rf "${ROOT}"' EXIT
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config"
P="${ROOT}/proj"; FX="${ROOT}/fx"; LOG="${ROOT}/gh.log"; RATE="${P}/.swarm/gh-rate"
URL=https://github.com/o/svc/pull/3
H=1111111111111111111111111111111111111111
LIMIT=5000
mkdir -p "${P}/.claude/swarm" "${P}/docs/stories" "${ROOT}/bin" "${FX}"; : > "${P}/.claude/swarm/config"
git -C "${P}" init -q && git -C "${P}" remote add origin https://github.com/o/svc

printf '#!/usr/bin/env bash\nFX="%s"; LOG="%s"; H="%s"\n' "${FX}" "${LOG}" "${H}" > "${ROOT}/bin/gh"
cat >> "${ROOT}/bin/gh" <<'STUB'
q="" prev="" inc="" path=""
for a in "$@"; do
  [[ "${prev}" != -q && "${prev}" != --jq ]] || q="${a}"
  case "${a}" in -i) inc=1 ;; repos/*) path="${a}" ;; esac
  prev="${a}"
done
if [[ "$1 $2" == "api graphql" ]]; then echo "api graphql" >> "${LOG}"; else echo "$*" >> "${LOG}"; fi
# nth <key> — this read's number for <key>, counted in ${FX}/<key>.n.
nth() { n=$(( $(cat "${FX}/$1.n" 2>/dev/null || echo 0) + 1 )); echo "${n}" > "${FX}/$1.n"; }
# pick <name> — ${FX}/<name>.<n>.json for the nth poll, else ${FX}/<name>.json, else [].
pick() { if [ -e "${FX}/$1.${n}.json" ]; then cat "${FX}/$1.${n}.json"; else cat "${FX}/$1.json" 2>/dev/null || echo '[]'; fi; }
merge="$(cat "${FX}/mergeable" 2>/dev/null || echo MERGEABLE)"
case "$1 $2" in
  "repo view") echo o/svc; exit 0 ;;
  "pr view") [ ! -e "${FX}/gq.spent" ] || { echo "GraphQL: API rate limit exceeded for user ID 1." >&2; exit 1; }
              echo "${H} ${merge} main OPEN 1 story/s1"; exit 0 ;;
  "api graphql")
    [ ! -e "${FX}/gq.spent" ] || { echo "GraphQL: API rate limit exceeded for user ID 1." >&2; exit 1; }
    [ ! -e "${FX}/gq.fail" ] || { echo "gh: GraphQL: Something went wrong" >&2; exit 1; }
    [ ! -e "${FX}/gq.body" ] || { echo "gh: Something went wrong (HTTP 502)" >&2; echo '{"message":"Something went wrong"}'; exit 1; }
    [ ! -e "${FX}/gq.empty" ] || exit 0
    [ ! -e "${FX}/gq.notice" ] || echo "A new release of gh is available: 2.102.0" >&2
    nth checks; left=4000 limit=5000 reset=$(($(date +%s) + 3600)); [ ! -e "${FX}/gq.rate" ] || read -r left limit reset < "${FX}/gq.rate"
    body="$(jq -n --argjson r "$(pick runs)" --argjson s "$(cat "${FX}/statuses.json" 2>/dev/null || echo '[]')" \
      --argjson w "$(pick wruns)" --arg h "${H}" --arg m "${merge}" --argjson rl "[${left},${limit},${reset}]" \
      --arg co "$(cat "${FX}/gq.oid" 2>/dev/null || echo "${H}")" --arg tc "$(cat "${FX}/gq.ctx" 2>/dev/null)" \
      --argjson prs "$(cat "${FX}/gq.prs" 2>/dev/null || echo 1)" '
      def up: if . == null then null else ascii_upcase end;
      {oid: $co, statusCheckRollup: {contexts: {totalCount: (if $tc == "" then (($r + $s) | length) else ($tc | tonumber) end), nodes:
        ([$r[] | {__typename: "CheckRun", databaseId: .id, name, status: (.status | up), conclusion: (.conclusion | up), permalink: .html_url}]
         + [$s[] | {__typename: "StatusContext", context, state: (.state | up), targetUrl: .target_url}])}},
       checkSuites: {totalCount: ($w | length), nodes: [$w[] | {status: (.status | up), conclusion: (.conclusion | up),
         workflowRun: {databaseId: .id, event, url: .html_url, file: {path}}}]}} as $c
      | {data: {rateLimit: {remaining: $rl[0], limit: $rl[1], resetAt: ($rl[2] | todate)}, repository: {
          pullRequest: {headRefOid: $h, mergeable: $m, baseRefName: "main", state: "OPEN", changedFiles: 1,
            headRefName: "story/s1", commits: {nodes: [{commit: $c}]}},
          object: $c,
          pullRequests: {totalCount: $prs, nodes: [{number: 3, headRefOid: $h, headRefName: "story/s1",
            updatedAt: "2026-01-01T00:00:00Z", mergeable: $m, commits: {nodes: [{commit: $c}]}}]}}}}')" ;;
  *)
    case "${path}" in
      */check-runs*) nth checks; body="$(jq -c '{total_count: length, check_runs: .}' <<< "$(pick runs)")" ;;
      */status*) body="$(jq -c '{total_count: length, statuses: .}' "${FX}/statuses.json" 2>/dev/null || echo '{"total_count":0,"statuses":[]}')" ;;
      */actions/runs*) body="$(jq -c '{total_count: length, workflow_runs: .}' <<< "$(n="$(cat "${FX}/checks.n")"; pick wruns)")" ;;
      */actions/workflows*) body='{"total_count":0,"workflows":[]}' ;;
      */pulls\?state=open*) body="[{\"number\":3,\"head\":{\"sha\":\"${H}\",\"ref\":\"story/s1\"},\"updated_at\":\"2026-01-01T00:00:00Z\"}]" ;;
      */pulls/3) case "${merge}" in MERGEABLE) m=true ;; CONFLICTING) m=false ;; *) m=null ;; esac
        body="{\"number\":3,\"state\":\"open\",\"merged\":false,\"mergeable\":${m},\"changed_files\":1,\"head\":{\"sha\":\"${H}\",\"ref\":\"story/s1\"},\"base\":{\"ref\":\"main\"}}" ;;
      */compare/*) body='{"files":[{"filename":"a.txt","status":"modified"}]}' ;;
      */contents/.github/workflows\?*)
        [ -e "${FX}/wf" ] || { echo "gh: Not Found (HTTP 404)" >&2; exit 1; }
        body='[{"type":"file","name":"ci.yml","path":".github/workflows/ci.yml"}]' ;;
      */contents/.github/workflows/ci.yml*) body="$(cat "${FX}/wf")" ;;
      *) echo "gh: Not Found (HTTP 404)" >&2; exit 1 ;;
    esac ;;
esac
if [[ -n "${inc}" && -e "${FX}/rate" ]]; then
  read -r left limit reset < "${FX}/rate"
  printf 'HTTP/2.0 200 OK\r\nEtag: W/"%s"\r\n' "${RANDOM}"
  printf 'X-Ratelimit-Limit: %s\r\nX-Ratelimit-Remaining: %s\r\nX-Ratelimit-Reset: %s\r\nX-Ratelimit-Resource: core\r\n\r\n' "${limit}" "${left}" "${reset}"
fi
if [[ -n "${q}" ]]; then jq -r "${q}" <<< "${body}"; else printf '%s\n' "${body}"; fi
STUB
printf '#!/bin/sh\nFX="%s"\n' "${FX}" > "${ROOT}/bin/sleep"
cat >> "${ROOT}/bin/sleep" <<'STUB'
echo "$*" >> "${FX}/sleeps"
[ ! -e "${FX}/stop" ] || [ "$(wc -l < "${FX}/sleeps")" -lt "$(cat "${FX}/stop")" ] || kill -TERM "${PPID}"
exit 0
STUB
chmod +x "${ROOT}/bin/gh" "${ROOT}/bin/sleep"

fails=0
is() { if [[ "$3" == "$2" ]]; then echo "ok   $1"; else echo "FAIL $1: want '$2', got '$3'"; fails=$((fails + 1)); fi; }
now() { date +%s; }
# run_ <name> <state> — one check run of that name, as REST gives it: in_progress, or completed with <state>.
run_() {
  local c=null s=completed
  if [[ "$2" == in_progress ]]; then s=in_progress; else c="\"$2\""; fi
  printf '{"id":%s,"name":"%s","status":"%s","conclusion":%s,"html_url":"https://github.com/o/svc/actions/runs/9/job/%s"}' \
    "${ID:-1}" "$1" "${s}" "${c}" "${ID:-1}"
}
# runs <file> <run>... — the poll's check runs.
runs() { local f="$1" IFS=,; shift; printf '[%s]\n' "$*" > "${FX}/${f}"; }
# fresh — nothing logged, no budget file, no kept ETags or state; test and lint green, no status.
fresh() {
  rm -rf "${FX:?}"/* "${P}/.swarm"; mkdir -p "${P}/.swarm"; : > "${LOG}"
  runs runs.json "$(ID=2 run_ test success)" "$(ID=1 run_ lint success)"
}
# swarm [VAR=value]... <command>... — swarm.sh <command> in the project, the stubs first on PATH (a minute
# at most); its stdout, stderr and exit in ${FX}/out, ${FX}/err and ${FX}/rc.
swarm() {
  local envs=() rc=0
  while [[ "$1" == [A-Z]*=* ]]; do envs+=("$1"); shift; done
  (cd "${P}" && env -u HERDR_ENV -u SWARM_PROJECT PATH="${ROOT}/bin:${PATH}" SWARM_SLEEP_SCALE=0.01 \
    SWARM_MERGE_POLL=7 SWARM_WAIT_PR_RETRY=1 ${envs[@]+"${envs[@]}"} timeout 60 bash "${SWARM}" "$@" > "${FX}/out" 2> "${FX}/err") || rc=$?
  echo "${rc}" > "${FX}/rc"
}
# both <command>... — run it by GraphQL, then with the GraphQL call failing (the REST reads), from the
# same files; GQ and REST hold each run's stdout and exit, GQ_ERR and REST_ERR its stderr, GQ_LOG the
# GraphQL run's gh calls.
both() {
  local keep="${ROOT}/keep"
  rm -rf "${keep}"; cp -R "${FX}" "${keep}"
  swarm "$@"; GQ="$(cat "${FX}/out"; echo "exit $(cat "${FX}/rc")")"; GQ_ERR="$(cat "${FX}/err")"; GQ_LOG="$(cat "${LOG}")"
  rm -rf "${FX}" "${P}/.swarm"; cp -R "${keep}" "${FX}"; mkdir -p "${P}/.swarm"; : > "${LOG}"; : > "${FX}/gq.fail"
  swarm "$@"; REST="$(cat "${FX}/out"; echo "exit $(cat "${FX}/rc")")"; REST_ERR="$(cat "${FX}/err")"
}
sleeps() { paste -sd' ' "${FX}/sleeps" 2>/dev/null || true; }
said() { grep -cF -- "$1" "${FX}/err" || true; }
# rest_calls — the gh calls in gh.log that are not GraphQL's, nor watch's one resolve of its repo.
rest_calls() { grep -v -e '^api graphql$' -e '^repo view' "${LOG}" || true; }
FAILED="swarm: wait-pr: the GraphQL read of o/svc failed (gh: GraphQL: Something went wrong), so polls read it by REST until one succeeds"
ONCE="api repos/o/svc/commits/refs/pull/3/merge -i
api repos/o/svc/contents/.github/workflows?ref=${H} -i"

# --- wait-pr: each state prints by GraphQL what it prints by REST, in one GraphQL call a poll ---
fresh; both wait-pr "${URL}"
is "wait-pr green: GraphQL prints what REST prints" "${REST}" "${GQ}"
is "wait-pr green: exits 0 with each check" "head ${H}
green:
  test (success)
  lint (success)
exit 0" "${GQ}"
is "wait-pr green: one GraphQL call, then only the one-off reads of the PR's workflows" "api graphql
${ONCE}" "${GQ_LOG}"
is "wait-pr green by GraphQL says nothing on stderr" "" "${GQ_ERR}"
is "wait-pr with the GraphQL call failing says so once on stderr" "${FAILED}" "${REST_ERR}"

fresh; runs runs.1.json "$(ID=2 run_ test in_progress)" "$(ID=1 run_ lint success)"; both wait-pr "${URL}"
is "wait-pr pending, then green: GraphQL prints what REST prints" "${REST}" "${GQ}"
is "wait-pr pending, then green: says what it waits on" 1 "$(grep -cxF 'pending: test (in_progress)' <<< "${GQ}")"
is "a wait-pr poll after the first makes one GraphQL call and no REST call" "api graphql
${ONCE}
api graphql" "${GQ_LOG}"
is "wait-pr's REST reads, two polls with the GraphQL call failing, say so once" "${FAILED}" "${REST_ERR}"

fresh; runs runs.json "$(ID=2 run_ test failure)" "$(ID=1 run_ lint success)"; both wait-pr "${URL}"
is "wait-pr red: GraphQL prints what REST prints" "${REST}" "${GQ}"
is "wait-pr red: exits 1 naming the red check and its URL" "head ${H}
red: test (failure) https://github.com/o/svc/actions/runs/9/job/2
exit 1" "${GQ}"
is "wait-pr red: one GraphQL call and no REST call" "api graphql" "${GQ_LOG}"

fresh; echo CONFLICTING > "${FX}/mergeable"; both wait-pr "${URL}"
is "wait-pr on a conflict: GraphQL prints and exits as REST does" "${REST}" "${GQ}"
is "wait-pr on a conflict: GraphQL says on stderr what REST says" "${REST_ERR#"${FAILED}"$'\n'}" "${GQ_ERR}"
is "wait-pr on a conflict: exits 2 naming the base" "swarm: wait-pr: conflicts with main: merge origin/main in, then push" "${GQ_ERR}"
is "wait-pr on a conflict: one GraphQL call and no REST call" "api graphql" "${GQ_LOG}"

# A pull_request workflow's run comes from the head's check suites: pending while it runs, then green.
fresh; printf 'name: ci\non: pull_request\njobs: {}\n' > "${FX}/wf"
echo '[{"id":5,"path":".github/workflows/ci.yml","event":"pull_request","head_sha":"'"${H}"'","status":"in_progress","conclusion":null}]' > "${FX}/wruns.1.json"
echo '[{"id":5,"path":".github/workflows/ci.yml","event":"pull_request","head_sha":"'"${H}"'","status":"completed","conclusion":"success"}]' > "${FX}/wruns.json"
both wait-pr "${URL}"
is "wait-pr on a pull_request workflow's run: GraphQL prints what REST prints" "${REST}" "${GQ}"
is "wait-pr waits on that workflow's run from the head's check suites" 1 "$(grep -cxF 'pending: .github/workflows/ci.yml (in_progress)' <<< "${GQ}")"
fresh; printf 'name: ci\non: pull_request\njobs: {}\n' > "${FX}/wf"
echo '[{"id":5,"path":".github/workflows/ci.yml","event":"pull_request","head_sha":"'"${H}"'","status":"completed","conclusion":"failure","html_url":"https://github.com/o/svc/actions/runs/5"}]' > "${FX}/wruns.json"
both wait-pr "${URL}"
is "wait-pr on a red pull_request workflow's run: GraphQL prints what REST prints" "${REST}" "${GQ}"
is "wait-pr on a red pull_request workflow's run names its URL" 1 "$(grep -cxF 'red: .github/workflows/ci.yml (failure) https://github.com/o/svc/actions/runs/5' <<< "${GQ}")"

# --- a recorded GraphQL budget under 2% sends wait-pr's polls to REST, said once, the head read too ---
fresh; reset=$(($(now) + 3600)); runs runs.1.json "$(ID=2 run_ test in_progress)" "$(ID=1 run_ lint success)"
echo "graphql $((LIMIT / 100)) ${LIMIT} ${reset}" > "${RATE}"; : > "${FX}/gq.spent"; swarm wait-pr "${URL}"
is "wait-pr under 2% of the GraphQL budget makes no GraphQL call" 0 "$(grep -c -e '^api graphql$' -e '^pr view' "${LOG}" || true)"
is "wait-pr under 2% of the GraphQL budget reads the head by REST" 1 "$(grep -c '^api repos/o/svc/pulls/3 ' "${LOG}" || true)"
is "wait-pr under 2% of the GraphQL budget reads by REST, to green" 0 "$(cat "${FX}/rc")"
is "wait-pr under 2% of the GraphQL budget says so once" 1 "$(said "GitHub's GraphQL budget is nearly spent ($((LIMIT / 100)) of ${LIMIT} points left), so polls read by REST")"
# With no budget recorded, a GraphQL read that hits a rate limit sends the head read to REST as well.
fresh; : > "${FX}/gq.spent"; swarm wait-pr "${URL}"
is "wait-pr whose GraphQL read hits a rate limit goes green by REST" 0 "$(cat "${FX}/rc")"
is "wait-pr whose GraphQL read hits a rate limit makes no GraphQL head read" 0 "$(grep -c '^pr view' "${LOG}" || true)"
is "wait-pr whose GraphQL read hits a rate limit says so once" "swarm: wait-pr: the GraphQL read of o/svc failed (GraphQL: API rate limit exceeded for user ID 1.), so polls read it by REST until one succeeds" "$(cat "${FX}/err")"
fresh; echo "graphql $((LIMIT / 100)) ${LIMIT} $(($(now) - 60))" > "${RATE}"; swarm wait-pr "${URL}"
is "a nearly spent GraphQL budget whose reset has passed leaves wait-pr on GraphQL" 1 "$(grep -c '^api graphql$' "${LOG}" || true)"

# --- the reply's budget is recorded, keeping REST's line, and the shim keeps GraphQL's ---
fresh; reset=$(($(now) + 3600)); echo "1234 ${LIMIT} ${reset}" > "${FX}/gq.rate"; swarm wait-pr "${URL}"
is "a GraphQL poll records its reply's budget in .swarm/gh-rate" "graphql 1234 ${LIMIT} ${reset}" "$(cat "${RATE}" 2>/dev/null)"
fresh; echo "4500 ${LIMIT} 77" > "${RATE}"; echo "1234 ${LIMIT} ${reset}" > "${FX}/gq.rate"; swarm wait-pr "${URL}"
is "the GraphQL line goes after the REST line, which stays" "4500 ${LIMIT} 77
graphql 1234 ${LIMIT} ${reset}" "$(cat "${RATE}" 2>/dev/null)"
fresh; echo "graphql 1234 ${LIMIT} ${reset}" > "${RATE}"; echo "4500 ${LIMIT} ${reset}" > "${FX}/rate"; : > "${FX}/gq.fail"; swarm wait-pr "${URL}"
is "the shim's REST line goes first, and the GraphQL line stays" "4500 ${LIMIT} ${reset}
graphql 1234 ${LIMIT} ${reset}" "$(cat "${RATE}" 2>/dev/null)"

# A reply that came back but cannot stand in for REST's reads (past one page) still spent points: its
# budget is kept, and the poll reads by REST.
fresh; echo 101 > "${FX}/gq.ctx"; echo "1234 ${LIMIT} ${reset}" > "${FX}/gq.rate"; swarm wait-pr "${URL}"
is "a wait-pr reply with more checks than one page is read by REST" 1 "$(grep -c 'check-runs' "${LOG}" || true)"
is "a wait-pr reply with more checks than one page still records its budget" "graphql 1234 ${LIMIT} ${reset}" "$(cat "${RATE}" 2>/dev/null)"
fresh; echo 101 > "${FX}/gq.prs"; echo "1234 ${LIMIT} ${reset}" > "${FX}/gq.rate"; runs runs.json "$(ID=2 run_ test in_progress)"; echo 1 > "${FX}/stop"; swarm watch
is "a watch reply with more open PRs than one page is read by REST" 1 "$(grep -c 'pulls?state=open' "${LOG}" || true)"
is "a watch reply with more open PRs than one page still records its budget" "graphql 1234 ${LIMIT} ${reset}" "$(cat "${RATE}" 2>/dev/null)"
# Its points count toward the pause: at 5% of GraphQL's budget, four times the interval, REST's healthy.
fresh; echo 101 > "${FX}/gq.ctx"; echo "$((LIMIT * 5 / 100)) ${LIMIT} $(($(now) + 3600))" > "${FX}/gq.rate"
runs runs.json "$(ID=2 run_ test in_progress)"; echo 1 > "${FX}/stop"; swarm wait-pr "${URL}"
is "a wait-pr reply past one page, at 5% of GraphQL's budget, pauses four times its poll" 28 "$(sleeps)"
fresh; echo 101 > "${FX}/gq.prs"; echo "$((LIMIT * 5 / 100)) ${LIMIT} $(($(now) + 3600))" > "${FX}/gq.rate"
runs runs.json "$(ID=2 run_ test in_progress)"; echo 1 > "${FX}/stop"; swarm watch
is "a watch reply past one page, at 5% of GraphQL's budget, pauses four times its interval" "2.400" "$(sleeps)"

# --- the pause after a GraphQL poll follows GraphQL's budget, not REST's ---
pending() { runs runs.json "$(ID=2 run_ test in_progress)"; echo 1 > "${FX}/stop"; }
fresh; pending; echo "$((LIMIT * 15 / 100)) ${LIMIT} $(($(now) + 3600))" > "${FX}/gq.rate"; swarm wait-pr "${URL}"
is "wait-pr at 15% of the GraphQL budget pauses twice its poll" 14 "$(sleeps)"
fresh; pending; echo "$((LIMIT * 5 / 100)) ${LIMIT} $(($(now) + 3600))" > "${FX}/gq.rate"; swarm wait-pr "${URL}"
is "wait-pr at 5% of the GraphQL budget pauses four times its poll" 28 "$(sleeps)"
fresh; pending; echo "$((LIMIT / 100)) ${LIMIT} $(($(now) + 3600))" > "${RATE}"; swarm wait-pr "${URL}"
is "wait-pr by GraphQL with REST's budget at 1% pauses its poll" 7 "$(sleeps)"
is "wait-pr by GraphQL with REST's budget at 1% waits for no reset" 0 "$(said 'waiting for GitHub')"
# A pass whose poll judged nothing (GitHub still computing the mergeable state, the reply's last commit not
# its head) reads the checks by REST, and its pause goes by REST's budget.
fresh; pending; echo UNKNOWN > "${FX}/mergeable"; echo 2222222222222222222222222222222222222222 > "${FX}/gq.oid"
echo "$((LIMIT * 15 / 100)) ${LIMIT} $(($(now) + 3600))" > "${RATE}"; swarm wait-pr "${URL}"
is "wait-pr's REST check read in a GraphQL pass pauses by REST's budget at 15%: twice its poll" 14 "$(sleeps)"
fresh; pending; echo UNKNOWN > "${FX}/mergeable"; echo 2222222222222222222222222222222222222222 > "${FX}/gq.oid"
echo "$((LIMIT * 5 / 100)) ${LIMIT} $(($(now) + 3600))" > "${FX}/gq.rate"; swarm wait-pr "${URL}"
is "that pass also spent GraphQL's budget: at 5% of it, four times its poll" 28 "$(sleeps)"

# --- watch: one GraphQL call a poll, the same lines as REST's reads ---
fresh; runs runs.json "$(ID=2 run_ test in_progress)"; echo 1 > "${FX}/stop"; swarm watch
is "one watch poll makes one GraphQL call for the open PRs and their checks, and no REST call" "" "$(rest_calls)"
is "one watch poll makes one GraphQL call" 1 "$(grep -c '^api graphql$' "${LOG}" || true)"
fresh; runs runs.json "$(ID=2 run_ test in_progress)"; echo 1 > "${FX}/stop"; : > "${FX}/gq.notice"; swarm watch
is "a notice gh prints on stderr beside a good watch answer leaves the poll on GraphQL" "" "$(rest_calls)"
fresh; runs runs.json "$(ID=2 run_ test in_progress)"; echo 1 > "${FX}/stop"; : > "${FX}/gq.fail"; swarm watch
is "watch with the GraphQL call failing reads by REST" 3 "$(rest_calls | grep -c .)"
is "watch with the GraphQL call failing says so once" "swarm: watch: the GraphQL read of o/svc failed (gh: GraphQL: Something went wrong), so polls read it by REST until one succeeds" "$(cat "${FX}/err")"
# An answer that is not the query's (empty, exit 0) is no list of no PRs: watch reads by REST and sees the PR.
# The reason a failed read gives is gh's own error from stderr, never a line of what it printed on stdout.
fresh; runs runs.json "$(ID=2 run_ test in_progress)"; echo 1 > "${FX}/stop"; : > "${FX}/gq.body"; swarm watch
is "a failed watch read names gh's error, not its answer" "swarm: watch: the GraphQL read of o/svc failed (gh: Something went wrong (HTTP 502)), so polls read it by REST until one succeeds" "$(cat "${FX}/err")"
fresh; : > "${FX}/gq.empty"; echo 1 > "${FX}/stop"; swarm watch
is "watch on an empty GraphQL answer reads by REST and says the checks finished" "o/svc #3 story/s1 checks finished on ${H:0:7}" "$(cat "${FX}/out")"
is "watch on an empty GraphQL answer says so once" "swarm: watch: the GraphQL read of o/svc failed (an unreadable GraphQL answer), so polls read it by REST until one succeeds" "$(cat "${FX}/err")"
fresh; both watch
is "watch on finished checks: GraphQL prints what REST prints" "${REST}" "${GQ}"
is "watch on finished checks says so" "o/svc #3 story/s1 checks finished on ${H:0:7}
exit 0" "${GQ}"
fresh; echo CONFLICTING > "${FX}/mergeable"; both watch
is "watch on a conflict: GraphQL prints what REST prints" "${REST}" "${GQ}"
is "watch on a conflict says so" "o/svc #3 story/s1 CONFLICTS with its base
exit 0" "${GQ}"
fresh; runs runs.json "$(ID=2 run_ test in_progress)"; echo 1 > "${FX}/stop"
echo "graphql $((LIMIT / 100)) ${LIMIT} $(($(now) + 3600))" > "${RATE}"; swarm watch
is "watch under 2% of the GraphQL budget makes no GraphQL call" 0 "$(grep -c '^api graphql$' "${LOG}" || true)"
is "watch under 2% of the GraphQL budget says so once" 1 "$(said "GitHub's GraphQL budget is nearly spent")"
fresh; runs runs.json "$(ID=2 run_ test in_progress)"; echo 1 > "${FX}/stop"
echo "$((LIMIT * 15 / 100)) ${LIMIT} $(($(now) + 3600))" > "${FX}/gq.rate"; swarm watch
is "watch at 15% of the GraphQL budget pauses twice its interval" "1.200" "$(sleeps)"
fresh; runs runs.json "$(ID=2 run_ test in_progress)"; echo 1 > "${FX}/stop"
echo "$((LIMIT / 100)) ${LIMIT} $(($(now) + 3600))" > "${RATE}"; swarm watch
is "watch by GraphQL with REST's budget at 1% pauses its interval" "0.600" "$(sleeps)"
# A PR whose GraphQL row has no check run counts (its last commit not its head) is read by REST, and the
# poll's pause goes by REST's budget.
fresh; runs runs.json "$(ID=2 run_ test in_progress)"; echo 1 > "${FX}/stop"; echo 2222222222222222222222222222222222222222 > "${FX}/gq.oid"
echo "$((LIMIT * 15 / 100)) ${LIMIT} $(($(now) + 3600))" > "${RATE}"; swarm watch
is "watch reads a PR's check runs by REST where its GraphQL row has no counts" 1 "$(grep -c 'check-runs' "${LOG}" || true)"
is "that REST read makes watch's pause go by REST's budget at 15%: twice its interval" "1.200" "$(sleeps)"
fresh; runs runs.json "$(ID=2 run_ test in_progress)"; echo 1 > "${FX}/stop"; echo 2222222222222222222222222222222222222222 > "${FX}/gq.oid"
echo "$((LIMIT * 5 / 100)) ${LIMIT} $(($(now) + 3600))" > "${FX}/gq.rate"; swarm watch
is "a watch poll that read by both budgets pauses by GraphQL's at 5%: four times its interval" "2.400" "$(sleeps)"

if [[ ${fails} -gt 0 ]]; then echo "${fails} failed"; exit 1; fi
echo "all passed"
