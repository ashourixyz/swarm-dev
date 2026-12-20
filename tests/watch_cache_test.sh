#!/usr/bin/env bash
# watch_cache_test.sh — concurrent swarm.sh watch runs on one repo share each poll's reads through the poll
# cache (the binary's _poll-cache command form, and SWARM_POLL_CACHE on queued_line's ci_gate age): one
# open-PR list read and one check-runs read per head per poll between two watch --epic runs, two of each
# with the cache off; each watch still reads every PR's mergeable state itself; a failed list read is not
# kept, so the other watch reads again, and it is said as before; a head that moves is read fresh; the
# ci_gate age reads of a finished, unqueued head are shared; and a wait-pr and a watch on one head each
# read their own output form and print what they print with the cache off. Watches from two boards share
# the list under one gh login, on the REST path and on the GraphQL path, and share nothing under two logins,
# two hosts or two GH_TOKEN values.
# The watches run in rounds: a sleep stub on PATH logs each watch's nap (its scaled 60 s, NAP) to
# ${FX}/naps and holds the k-th until ${FX}/allowed is above k, then sleeps it (or, with NAP_SKIP set,
# returns at once), so the watches let go together poll together. allow writes ${FX}/allowed by a rename:
# written in place, a stub that read it between the truncate and the write saw it empty, and its `[`
# error went to the watch's stderr, so a check that the watches said nothing failed.
# gh is a stub that logs "<watcher> <args>" to gh.log for every call: the list
# answers prlist.json; watch's filtered check-runs read is "1 1" (pending), or "1 0" with ${FX}/green;
# ci_gate's pages answer one check run, completed now with ${FX}/green; with ${FX}/listfail the first
# list read fails with HTTP 403. The rest answers wait-pr's reads, as tests/wait_pr_cache_test.sh's does.
# It refuses GraphQL unless ${FX}/gql is there, so wait-pr and watch take the REST reads the first cases are
# about and say so once on stderr; what each run printed is read without that line (out). With ${FX}/gql
# it answers the GraphQL list from prlist.json, in graphql_list.json's shape (internal/watch/testdata/reads),
# each head's one check run completed with ${FX}/green; with ${FX}/gqlfail too, each such read fails with
# HTTP 502.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

SWARM="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)/bin/swarm.sh"
REAL_SLEEP="$(command -v sleep)"
tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${tmp}" ] || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
PIDS=()
# The watches left running when the file ends early are killed, then the temp dir goes.
cleanup() { [[ ${#PIDS[@]} -eq 0 ]] || kill "${PIDS[@]}" 2>/dev/null || true; stop_test_group; rm -rf "${ROOT}"; }
trap cleanup EXIT
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config"
P="${ROOT}/proj"; FX="${ROOT}/fx"; CACHE="${P}/.swarm/poll-cache"; SEEN="${P}/.swarm/state/watch-seen"
A1=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa; A2=cccccccccccccccccccccccccccccccccccccccc
B1=bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb
# The sleep scale with the cache on: a 12 s poll, a max age of 11 s. Two watches let go together share a
# read only when the second takes it within the max age, and a waiter on the other's lock waits no longer,
# so a slow runner (each gh stub call a few process starts) needs room; a poll stays a second over the max
# age, so no poll takes the last poll's entry. At 0.05 (a 2 s max age) a busy machine read the list 5 times
# in 3 polls.
ON=0.2
OFF=0.02   # with it off: a 1.2 s poll, a max age of 0
# Epic e's stories a and b, built in the project, whose origin is o/svc.
mkdir -p "${P}/.claude/swarm" "${P}/docs/epics" "${P}/docs/stories" "${ROOT}/bin"; : > "${P}/.claude/swarm/config"
git -C "${P}" init -q && git -C "${P}" remote add origin https://github.com/o/svc
printf -- '---\nstatus: active\n---\n' > "${P}/docs/epics/e.md"
printf -- '---\nstatus: ready\nkind: code\nepic: e\n---\n' > "${P}/docs/stories/a.md"
printf -- '---\nstatus: ready\nkind: code\nepic: e\n---\n' > "${P}/docs/stories/b.md"

printf '#!/usr/bin/env bash\nFX="%s"; LOG="%s"\n' "${FX}" "${ROOT}/gh.log" > "${ROOT}/bin/gh"
cat >> "${ROOT}/bin/gh" <<'STUB'
echo "${WATCHER:--} $*" >> "${LOG}"
a="$*"; q=""; p=""
for x in "$@"; do [ "${p}" != -q ] || q="${x}"; p="${x}"; done
now="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
case "${a}" in
  "repo view"*) echo o/svc ;;
  "pr view"*) echo "$(cat "${FX}/head") MERGEABLE main OPEN 1" ;;
  "api --paginate repos/o/svc/pulls?"*)
    if [ -e "${FX}/listfail" ] && mkdir "${FX}/listfailed" 2>/dev/null; then
      echo '{"message":"Forbidden"}'; echo "gh: Forbidden (HTTP 403)" >&2; exit 1
    fi
    jq -r "${q}" "${FX}/prlist.json" ;;
  "api graphql "*)
    [ -e "${FX}/gql" ] || { echo "stub: unexpected gh $*" >&2; exit 1; }
    [ ! -e "${FX}/gqlfail" ] || { echo "gh: Bad Gateway (HTTP 502)" >&2; exit 1; }
    if [ -e "${FX}/green" ]; then st=COMPLETED; else st=IN_PROGRESS; fi
    jq -c --arg st "${st}" '{data: {rateLimit: {remaining: 4990, limit: 5000, resetAt: "2099-01-01T00:00:00Z"},
      repository: {pullRequests: {totalCount: length, nodes: [.[] | {number, headRefOid: .head.sha,
      headRefName: .head.ref, updatedAt: .updated_at, mergeable: "MERGEABLE", commits: {nodes: [{commit: {oid: .head.sha,
      statusCheckRollup: {contexts: {totalCount: 1, nodes: [{__typename: "CheckRun", status: $st}]}}}}]}}]}}}}' \
      "${FX}/prlist.json" ;;
  "api repos/o/svc/pulls/"*) echo MERGEABLE ;;
  "api repos/o/svc/commits/"*/check-runs*) if [ -e "${FX}/green" ]; then echo '1 0'; else echo '1 1'; fi ;;
  *check-runs*)
    if [ -e "${FX}/green" ]; then s=completed c='"success"'; else s=in_progress c=null; fi
    printf '{"total_count":1,"check_runs":[{"name":"test","status":"%s","conclusion":%s,"completed_at":"%s"}]}\n' "${s}" "${c}" "${now}" ;;
  */status*) echo '{"total_count":0,"statuses":[]}' ;;
  *actions/runs*) sha="${a#*head_sha=}"; sha="${sha%%&*}"
    printf '{"total_count":1,"workflow_runs":[{"id":1,"path":".github/workflows/ci.yml","event":"pull_request","head_sha":"%s","status":"completed","conclusion":"success"}]}\n' "${sha}" ;;
  *actions/workflows*) echo '{"total_count":0,"workflows":[]}' ;;
  *commits/refs/pull/1/merge*) echo "gh: Not Found (HTTP 404)" >&2; exit 1 ;;
  *"contents/.github/workflows?ref="*) echo '[{"type":"file","name":"ci.yml","path":".github/workflows/ci.yml"}]' ;;
  *contents/.github/workflows/ci.yml*) printf 'name: ci\non: pull_request\njobs: {}\n' ;;
  *compare/main...*) echo '{"files":[{"filename":"bin/swarm.sh","status":"modified"}]}' ;;
  *) echo "stub: unexpected gh $*" >&2; exit 1 ;;
esac
STUB
printf '#!/bin/sh\nFX="%s"; REAL="%s"\n' "${FX}" "${REAL_SLEEP}" > "${ROOT}/bin/sleep"
cat >> "${ROOT}/bin/sleep" <<'STUB'
if [ -n "${WATCHER:-}" ] && [ "$1" = "${NAP:-}" ]; then
  echo "${WATCHER}" >> "${FX}/naps"
  k=$(grep -cx "${WATCHER}" "${FX}/naps")
  while [ "${k}" -ge "$(cat "${FX}/allowed")" ]; do
    kill -0 "${PPID}" 2>/dev/null || exit 0
    "${REAL}" 0.05
  done
  [ -z "${NAP_SKIP:-}" ] || exit 0
fi
exec "${REAL}" "$@"
STUB
chmod +x "${ROOT}/bin/gh" "${ROOT}/bin/sleep"

fails=0
check() { local name="$1"; shift; if "$@"; then echo "ok   ${name}"; else echo "FAIL ${name}"; fails=$((fails + 1)); fi; }
is() { if [[ "$3" == "$2" ]]; then echo "ok   $1"; else echo "FAIL $1: want '$2', got '$3'"; fails=$((fails + 1)); fi; }
# allow <k> — let each watch's sleep stub past its <k-1>-th nap, by a rename, so no stub reads it half written.
allow() { echo "$1" > "${FX}/allowed.tmp" && mv -f "${FX}/allowed.tmp" "${FX}/allowed"; }
# out <name>... — what those runs printed (${ROOT}/out.<name>), without the line that says they read by REST.
out() { local w; for w in "$@"; do no_rest_note < "${ROOT}/out.${w}"; done; }
# said_nothing <watcher>... — true when no named watch printed anything; else prints what each said.
said_nothing() {
  local w rc=0 said
  for w in "$@"; do
    said="$(out "${w}")"
    [[ -n "${said}" ]] || continue
    rc=1; out "${w}" | sed "s/^/  watch ${w} said: /"
  done
  return "${rc}"
}

# prlist <sha of #1> — the open PRs: #1 story/a at <sha>, #2 story/b at B1.
prlist() {
  local now; now="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
  printf '[{"number":1,"head":{"ref":"story/a","sha":"%s"},"updated_at":"%s"},{"number":2,"head":{"ref":"story/b","sha":"%s"},"updated_at":"%s"}]\n' \
    "$1" "${now}" "${B1}" "${now}" > "${FX}/prlist.json"
}
# fresh [seen line]... — a cold start: no cache, no logs, both PRs at their first heads, pending, already
# said opened, and each <seen line> in watch-seen; no nap let go.
fresh() {
  rm -rf "${FX}" "${CACHE}" "${P}/.swarm/state"; mkdir -p "${FX}" "${P}/.swarm/state"; : > "${ROOT}/gh.log"
  : > "${FX}/naps"; allow 1; echo "${A1}" > "${FX}/head"; prlist "${A1}"
  printf 'opened o/svc#1\nopened o/svc#2\n' > "${SEEN}"
  [[ $# -eq 0 ]] || printf '%s\n' "$@" >> "${SEEN}"
}
# calls <ERE> [watcher] — the gh calls in gh.log whose args start with <ERE> (of <watcher> alone, if named).
calls() { grep -cE "^${2:-[^ ]+} $1" "${ROOT}/gh.log" || true; }
LIST='api --paginate repos/o/svc/pulls[?]state=open'
merge_reads() { calls "api repos/o/svc/pulls/$1 " "${2:-}"; }   # watch_mergeable's reads of PR <n>
runs_q() { calls "api repos/o/svc/commits/$1/check-runs" "${2:-}"; }   # watch's filtered check-runs reads
runs_p() { calls "api --paginate repos/o/svc/commits/$1/check-runs" "${2:-}"; }   # ci_gate's
status_p() { calls "api --paginate repos/o/svc/commits/$1/status" "${2:-}"; }
naps() { grep -cx "$1" "${FX}/naps" || true; }
# await <seconds> <command>... — runs <command> every 0.1 s until it succeeds; fails after <seconds>.
await() {
  local end=$((SECONDS + $1)); shift
  until "$@"; do (( SECONDS < end )) || return 1; sleep 0.1; done
}
both_napped() { [[ $(naps a) -ge $1 && $(naps b) -ge $1 ]]; }
# watch <watcher> <scale> [-u VAR]... [VAR=value]... [arg]... — swarm.sh watch [arg]... in the background as
# <watcher>, at sleep scale <scale>, from project ${WPROJ} (${P} when unset), with each -u VAR unset and each
# VAR set, and no gh token variable, so gh's login is hosts.yml's; its output in ${ROOT}/out.<watcher>, its
# pid in LAST.
watch() {
  local w="$1" scale="$2" nap envs=() unsets=(); shift 2
  while [[ "${1:-}" == -u ]]; do unsets+=(-u "$2"); shift 2; done
  while [[ "${1:-}" == [A-Z]*=* ]]; do envs+=("$1"); shift; done
  nap="$(awk -v k="${scale}" 'BEGIN { printf "%.3f", 60 * k }')"
  (cd "${WPROJ:-${P}}" && exec env -u HERDR_ENV -u SWARM_PROJECT -u GH_TOKEN -u GITHUB_TOKEN -u GH_ENTERPRISE_TOKEN \
    -u GITHUB_ENTERPRISE_TOKEN ${unsets[@]+"${unsets[@]}"} PATH="${ROOT}/bin:${PATH}" WATCHER="${w}" NAP="${nap}" \
    SWARM_SLEEP_SCALE="${scale}" ${envs[@]+"${envs[@]}"} bash "${SWARM}" watch "$@" > "${ROOT}/out.${w}" 2>&1) &
  LAST=$!; PIDS+=("${LAST}")
}
# pair <scale> — watch --epic e as a and b, at <scale>, both held at their first nap.
pair() {
  watch a "$1" --epic e; pa=${LAST}; watch b "$1" --epic e; pb=${LAST}
  await 60 both_napped 1 || echo "warning: the watches did not finish their first poll in 60 s"
}
# round <n> — lets both watches poll until their <n>-th nap.
round() { allow "$1"; await 60 both_napped "$1" || echo "warning: the watches did not reach nap $1 in 60 s"; }
# stop_pair — ends both watches.
stop_pair() { kill "${pa}" "${pb}" 2>/dev/null || true; wait "${pa}" "${pb}" 2>/dev/null || true; }
# snap — the counts so far: the list, each first head's filtered check runs, each PR's mergeable reads.
snap() { echo "$(calls "${LIST}") $(runs_q "${A1}") $(runs_q "${B1}") $(merge_reads 1) $(merge_reads 2)"; }
# since <counter> <before> — <counter>'s counts (snap's or ages') less <before>'s.
since() {
  local b n i out=""
  read -r -a b <<< "$2"; read -r -a n <<< "$("$1")"
  for i in "${!n[@]}"; do out="${out:+${out} }$((n[i] - b[i]))"; done
  echo "${out}"
}
# ages — the ci_gate reads so far: A1's check runs and status, B1's check runs and status.
ages() { echo "$(runs_p "${A1}") $(status_p "${A1}") $(runs_p "${B1}") $(status_p "${B1}")"; }

# --- Two watch --epic runs, both PRs pending, let go together for three polls after the first: with the
# cache on, one list read and one check-runs read per head per poll between them; each reads both PRs'
# mergeable state itself, every poll. With the cache off, two of each.
fresh; pair "${ON}"; before="$(snap)"
round 2; round 3; round 4
is "cache on: per poll, one list and one check-runs read per head between them; each reads both mergeables" \
  "3 3 3 6 6" "$(since snap "${before}")"
is "cache on: watch_mergeable reads pulls/1 itself on every poll (a, b: polls a, b)" "$(naps a) $(naps b)" \
  "$(merge_reads 1 a) $(merge_reads 1 b)"
check "cache on: the list's and the check runs' reads are kept" test -n "$(grep -l "pulls?state=open" "${CACHE}"/*.json 2>/dev/null)"
check "cache on: no mergeable read is kept" test -z "$(grep -l '"repos/o/svc/pulls/[12]"' "${CACHE}"/*.json 2>/dev/null)"
check "cache on: neither watch said anything" said_nothing a b
stop_pair

fresh; pair "${OFF}"; before="$(snap)"
round 2; round 3; round 4
is "cache off: per poll, two of each" "6 6 6 6 6" "$(since snap "${before}")"
check "cache off: nothing is kept" test ! -e "${CACHE}"
stop_pair

# --- The first list read fails (HTTP 403): it is not kept, so the other watch reads the list again, and
# the failure is said as before, once.
fresh; touch "${FX}/listfail"; pair "${ON}"
is "failed list: two list reads, the failed one and the other watch's own" 2 "$(calls "${LIST}")"
is "failed list: 'gh cannot list' is said once, gh's error last" 1 \
  "$(out a b | grep -cx "swarm: watch: gh cannot list o/svc's open PRs: gh: Forbidden (HTTP 403)" || true)"
check "failed list: the failure is not kept" test -z "$(grep -l Forbidden "${CACHE}"/*.json 2>/dev/null)"
stop_pair

# --- #1's head moves from A1 to A2 between polls of one watch (scale 0.5: a max age of 29 s, its nap
# skipped once let go), while its first poll's entry for A1's check runs (pending) is still fresh: its
# next poll reads A2's from GitHub (green) and says them finished. The list's entry is dropped, as it
# would be past the max age, so that poll lists A2.
fresh; allow 1; watch c 0.5 NAP_SKIP=1 --epic e; pc=${LAST}
c_napped() { [[ $(naps c) -ge 1 ]]; }
await 60 c_napped || echo "warning: the watch did not finish its first poll in 60 s"
is "moved head: the first poll reads A1's check runs from GitHub" 1 "$(runs_q "${A1}")"
check "moved head: A1's pending check runs are kept" test -n "$(grep -l "commits/${A1}/check-runs" "${CACHE}"/*.json 2>/dev/null)"
while IFS= read -r f; do rm -f "${f}"; done < <(grep -l 'pulls?state=open' "${CACHE}"/*.json 2>/dev/null || true)
prlist "${A2}"; touch "${FX}/green"; allow 2
c_done() { ! kill -0 "${pc}" 2>/dev/null || [[ $(naps c) -ge 2 ]]; }
await 60 c_done || echo "warning: the watch neither returned nor reached its second nap in 60 s"
kill "${pc}" 2>/dev/null || true; wait "${pc}" 2>/dev/null || true
is "moved head: the next poll reads A2's check runs from GitHub" 1 "$(runs_q "${A2}")"
is "moved head: and says A2's checks finished" "o/svc #1 story/a checks finished on ${A2:0:7}" "$(out c)"

# --- Both heads finished and reported (done), green under queue_minutes, so not queued: each poll's
# queued_line runs ci_gate age on each, whose check-runs and status reads the watches share; with the
# cache off each reads its own.
fresh "done ${A1}" "done ${B1}"; touch "${FX}/green"; pair "${ON}"
before="$(ages)"
round 2; round 3
is "ci_gate age, cache on: one check-runs and one status read per head per poll between them" "2 2 2 2" "$(since ages "${before}")"
check "ci_gate age, cache on: neither watch said anything" said_nothing a b
stop_pair
fresh "done ${A1}" "done ${B1}"; touch "${FX}/green"; pair "${OFF}"
before="$(ages)"
round 2; round 3
is "ci_gate age, cache off: two of each per head per poll" "4 4 4 4" "$(since ages "${before}")"
stop_pair

# --- A wait-pr and a watch on #1's head A1, green: each reads its own output form of the check runs
# (wait-pr ci_gate's raw pages, watch's filtered line) while the other's is kept, and prints what it
# prints with the cache off. The watch runs at scale 0.5 (a max age of 29 s), the wait-pr polls every 20 s
# (19 s), so each would take the other's entry if the key were the path alone.
# waitpr <retry> — swarm.sh wait-pr --head A1 on #1, polling every 20 s and retrying after <retry> s (1: the
# cache off); its output in ${ROOT}/out.w, its exit in rc.
waitpr() {
  rc=0
  (cd "${P}" && exec env -u HERDR_ENV -u SWARM_PROJECT PATH="${ROOT}/bin:${PATH}" WATCHER=w SWARM_MERGE_POLL=20 \
    SWARM_WAIT_PR_RETRY="$1" SWARM_MERGE_CI_SECONDS=120 bash "${SWARM}" wait-pr --head "${A1}" \
    https://github.com/o/svc/pull/1 > "${ROOT}/out.w" 2>&1) || rc=$?
}
# watch1 <scale> — one watch --epic e as c until it returns; its output in ${ROOT}/out.c, its exit in rc.
watch1() { watch c "$1" --epic e; rc=0; wait "${LAST}" || rc=$?; }
fresh; touch "${FX}/green"; allow 9
watch1 "${OFF}"; off_c="${rc}|$(out c)"
waitpr 1; off_w="${rc}|$(out w)"
is "wait-pr and watch, cache off: watch says #1's checks finished" "0|o/svc #1 story/a checks finished on ${A1:0:7}" "${off_c}"
check "wait-pr and watch, cache off: wait-pr ends green" grep -q '^green:' "${ROOT}/out.w"
# The watch first: its filtered read is kept, and wait-pr then reads the raw pages from GitHub.
fresh; touch "${FX}/green"; allow 9
watch1 0.5; on_c="${rc}|$(out c)"; : > "${ROOT}/gh.log"
waitpr 20
is "watch then wait-pr, cache on: wait-pr prints what it prints with the cache off" "${off_w}" "${rc}|$(out w)"
is "watch then wait-pr, cache on: wait-pr read the raw check runs from GitHub" 1 "$(runs_p "${A1}" w)"
is "watch then wait-pr, cache on: the watch printed what it prints with the cache off" "${off_c}" "${on_c}"
# wait-pr first: its raw pages are kept, and the watch then reads its filtered line from GitHub.
fresh; touch "${FX}/green"; allow 9
waitpr 20; : > "${ROOT}/gh.log"
watch1 0.5
is "wait-pr then watch, cache on: the watch prints what it prints with the cache off" "${off_c}" "${rc}|$(out c)"
is "wait-pr then watch, cache on: the watch read its filtered check runs from GitHub" 1 "$(runs_q "${A1}" c)"

# --- Two boards: watch --epic e as a from ${P} and as b from ${P2}, a copy of it whose origin is o/svc too,
# under SWARM_SHARED_CACHE in the root. Under one gh host, login and config folder they share the list
# through the machine-wide folder, one read per poll between them; each keeps its check runs in its own
# project's poll cache, two reads per head per poll. Two logins, or two hosts, share nothing.
P2="${ROOT}/proj2"; SHARED="${ROOT}/shared"; GHA="${ROOT}/gh-a"; GHB="${ROOT}/gh-b"
cp -R "${P}" "${P2}"; rm -rf "${P2}/.swarm"
# hosts <dir> <login> [host] — a gh config folder <dir> whose hosts.yml names <login> for github.com, and
# for [host] too when named, each with a token beside it, as gh writes them.
hosts() {
  mkdir -p "$1"
  { printf 'github.com:\n    oauth_token: gho_kept\n    user: %s\n' "$2"
    [[ -z "${3:-}" ]] || printf '%s:\n    oauth_token: gho_kept\n    user: %s\n' "$3" "$2"; } > "$1/hosts.yml.tmp"
  mv -f "$1/hosts.yml.tmp" "$1/hosts.yml"
}
# fresh2 — fresh, for both projects, with no machine-wide folder.
fresh2() {
  fresh; rm -rf "${SHARED}" "${P2}/.swarm"; mkdir -p "${P2}/.swarm/state"; cp "${SEEN}" "${P2}/.swarm/state/watch-seen"
}
# boards <a's VAR=value>... -- <b's VAR=value>... — watch --epic e as a from ${P} and as b from ${P2}, at
# ${ON}, each with its VARs and SWARM_SHARED_CACHE=${SHARED}, both held at their first nap.
boards() {
  local ea=() eb=()
  while [[ "$1" != -- ]]; do ea+=("$1"); shift; done; shift; eb=("$@")
  WPROJ="${P}" watch a "${ON}" SWARM_SHARED_CACHE="${SHARED}" "${ea[@]}" --epic e; pa=${LAST}
  WPROJ="${P2}" watch b "${ON}" SWARM_SHARED_CACHE="${SHARED}" "${eb[@]}" --epic e; pb=${LAST}
  await 60 both_napped 1 || echo "warning: the watches did not finish their first poll in 60 s"
}
# lists_in <dir> — how many poll-cache entries in <dir> hold the open-PR list.
lists_in() { grep -l 'pulls?state=open' "$1"/*.json 2>/dev/null | wc -l | tr -d ' '; }

fresh2; hosts "${GHA}" tester; boards GH_CONFIG_DIR="${GHA}" -- GH_CONFIG_DIR="${GHA}"; before="$(snap)"
round 2; round 3; round 4
is "two boards, one login: one list read per poll between them; check runs read per project" \
  "3 6 6 6 6" "$(since snap "${before}")"
tester_dir="$(ls -d "${SHARED}"/github.com/tester-* 2>/dev/null || true)"
check "two boards, one login: the list is kept in the login's machine-wide folder" test "$(lists_in "${tester_dir:-/nonexistent}")" -ge 1
check "two boards, one login: no list is kept in either project" test "$(lists_in "${CACHE}")$(lists_in "${P2}/.swarm/poll-cache")" = 00
# The login switches to other between polls: the next poll reads the list into other's folder.
hosts "${GHA}" other; before="$(snap)"; round 5
is "login switched: the next poll reads the list once between them" 1 "$(since snap "${before}" | cut -d' ' -f1)"
other_dir="$(ls -d "${SHARED}"/github.com/other-* 2>/dev/null || true)"
check "login switched: the list is kept in other's folder" test "$(lists_in "${other_dir:-/nonexistent}")" -ge 1
stop_pair

fresh2; hosts "${GHA}" tester; hosts "${GHB}" other; boards GH_CONFIG_DIR="${GHA}" -- GH_CONFIG_DIR="${GHB}"
before="$(snap)"; round 2; round 3; round 4
is "two boards, two logins: one list read per watch per poll" 6 "$(since snap "${before}" | cut -d' ' -f1)"
stop_pair

# One config folder, one login, both hosts: only the host tells the two watches apart.
fresh2; hosts "${GHA}" tester ghe.example
boards GH_CONFIG_DIR="${GHA}" -- GH_CONFIG_DIR="${GHA}" GH_HOST=ghe.example
before="$(snap)"; round 2; round 3; round 4
is "two boards, two hosts: one list read per watch per poll" 6 "$(since snap "${before}" | cut -d' ' -f1)"
check "two boards, two hosts: the ghe.example watch keeps its list under its host" \
  test "$(lists_in "$(ls -d "${SHARED}"/ghe.example/tester-* 2>/dev/null || echo /nonexistent)")" -ge 1
stop_pair

# --- One watch, SWARM_SHARED_CACHE unset and HOME a temp dir: its list is kept under
# $HOME/.swarm/poll-cache/github.com/. Left empty, as tests/test_helpers.sh leaves it, nothing appears under
# HOME and the list is kept in the project's poll cache.
H="${ROOT}/home"
# home_watch <-u VAR | VAR=value> — one watch --epic e as c at ${ON}, HOME at ${H}, gh's config ${GHA}, the
# given variable unset or set, held at its first nap.
home_watch() {
  rm -rf "${H}"; mkdir -p "${H}"; fresh; hosts "${GHA}" tester
  watch c "${ON}" "$@" HOME="${H}" GH_CONFIG_DIR="${GHA}" --epic e; pc=${LAST}
  await 60 c_napped || echo "warning: the watch did not finish its first poll in 60 s"
  kill "${pc}" 2>/dev/null || true; wait "${pc}" 2>/dev/null || true
}
home_watch -u SWARM_SHARED_CACHE
check "shared cache unset: the list is kept under \$HOME/.swarm/poll-cache/github.com/" \
  test "$(lists_in "$(ls -d "${H}"/.swarm/poll-cache/github.com/tester-* 2>/dev/null || echo /nonexistent)")" -ge 1
check "shared cache unset: no list is kept in the project" test "$(lists_in "${CACHE}")" = 0
home_watch SWARM_SHARED_CACHE=
is "shared cache empty: nothing appears under HOME" "" "$(ls -A "${H}")"
check "shared cache empty: the list is kept in the project's poll cache" test "$(lists_in "${CACHE}")" -ge 1

# --- The GraphQL path (${FX}/gql): each poll reads the GraphQL list and no REST list. Under one gh host,
# login and config folder two boards share the reply through the login's machine-wide folder, one read per
# poll between them, and each keeps its budget in its own .swarm/gh-rate. Two logins, two hosts, or two
# GH_TOKEN values on one board share nothing, and the tokens' watches keep nothing.
GQL='api graphql '
gql() { echo "$(calls "${GQL}") $(calls "${LIST}")"; }   # the GraphQL list's reads, then the REST list's
gql_in() { grep -l '"graphql"' "$1"/*.json 2>/dev/null | wc -l | tr -d ' '; }   # kept GraphQL replies in <dir>
said() { cat "${ROOT}/out.$1"; }   # all a watch printed, its REST note too
# both_kept_budget — true when each project's gh-rate holds the reply's GraphQL budget.
both_kept_budget() { grep -q "graphql 4990 5000 " "${P}/.swarm/gh-rate" && grep -q "graphql 4990 5000 " "${P2}/.swarm/gh-rate"; }
# kept_nothing — true when neither the project's poll cache nor the machine-wide root holds anything of GraphQL's.
kept_nothing() { [[ "$(gql_in "${CACHE}")" == 0 && ! -e "${SHARED}" ]]; }

fresh2; touch "${FX}/gql"; hosts "${GHA}" tester; boards GH_CONFIG_DIR="${GHA}" -- GH_CONFIG_DIR="${GHA}"
before="$(gql)"; round 2; round 3; round 4
is "graphql, two boards, one login: one GraphQL list read per poll between them, no REST list" "3 0" "$(since gql "${before}")"
tester_dir="$(ls -d "${SHARED}"/github.com/tester-* 2>/dev/null || true)"
check "graphql, two boards, one login: the reply is kept in the login's machine-wide folder" \
  test "$(gql_in "${tester_dir:-/nonexistent}")" -ge 1
check "graphql, two boards, one login: each project keeps the budget in its own gh-rate" \
  both_kept_budget
is "graphql, two boards, one login: neither watch said anything" "" "$(said a; said b)"
stop_pair

fresh2; touch "${FX}/gql"; hosts "${GHA}" tester; hosts "${GHB}" other; boards GH_CONFIG_DIR="${GHA}" -- GH_CONFIG_DIR="${GHB}"
before="$(gql)"; round 2; round 3; round 4
is "graphql, two boards, two logins: one GraphQL list read per watch per poll" "6 0" "$(since gql "${before}")"
stop_pair

fresh2; touch "${FX}/gql"; hosts "${GHA}" tester ghe.example
boards GH_CONFIG_DIR="${GHA}" -- GH_CONFIG_DIR="${GHA}" GH_HOST=ghe.example
before="$(gql)"; round 2; round 3; round 4
is "graphql, two boards, two hosts: one GraphQL list read per watch per poll" "6 0" "$(since gql "${before}")"
stop_pair

# Two watches of one board under one config folder, each with its own GH_TOKEN: the login cannot be told.
fresh2; touch "${FX}/gql"; hosts "${GHA}" tester
WPROJ="${P}" watch a "${ON}" SWARM_SHARED_CACHE="${SHARED}" GH_CONFIG_DIR="${GHA}" GH_TOKEN=gho_a --epic e; pa=${LAST}
WPROJ="${P}" watch b "${ON}" SWARM_SHARED_CACHE="${SHARED}" GH_CONFIG_DIR="${GHA}" GH_TOKEN=gho_b --epic e; pb=${LAST}
await 60 both_napped 1 || echo "warning: the watches did not finish their first poll in 60 s"
before="$(gql)"; round 2; round 3; round 4
is "graphql, one board, two GH_TOKENs: one GraphQL list read per watch per poll" "6 0" "$(since gql "${before}")"
check "graphql, one board, two GH_TOKENs: nothing is kept for either" \
  kept_nothing
stop_pair

# A failed GraphQL read (HTTP 502) is not kept: the other watch reads again, every poll, and each says its
# REST fallback once.
fresh2; touch "${FX}/gql" "${FX}/gqlfail"; hosts "${GHA}" tester; boards GH_CONFIG_DIR="${GHA}" -- GH_CONFIG_DIR="${GHA}"
round 2; round 3
is "graphql failed: two GraphQL list reads per poll, neither kept" "6 0" \
  "$(calls "${GQL}") $(gql_in "$(ls -d "${SHARED}"/github.com/tester-* 2>/dev/null || echo /nonexistent)")"
fallback="swarm: watch: the GraphQL read of o/svc failed (gh: Bad Gateway (HTTP 502)), so polls read it by REST until one succeeds"
is "graphql failed: each watch says its REST fallback once" "1 1" \
  "$(said a | grep -cxF "${fallback}" || true) $(said b | grep -cxF "${fallback}" || true)"
stop_pair

# #1's head moves from A1 to A2, green, after one watch's first poll kept the reply: its next poll, a nap
# (12 s) past the max age (11 s), reads the list again and says A2's checks finished.
fresh2; touch "${FX}/gql"; hosts "${GHA}" tester
WPROJ="${P}" watch c "${ON}" SWARM_SHARED_CACHE="${SHARED}" GH_CONFIG_DIR="${GHA}" --epic e; pc=${LAST}
await 60 c_napped || echo "warning: the watch did not finish its first poll in 60 s"
check "graphql moved head: the first poll's reply is kept" \
  test "$(gql_in "$(ls -d "${SHARED}"/github.com/tester-* 2>/dev/null || echo /nonexistent)")" -ge 1
prlist "${A2}"; touch "${FX}/green"; allow 2
await 60 c_done || echo "warning: the watch neither returned nor reached its second nap in 60 s"
kill "${pc}" 2>/dev/null || true; wait "${pc}" 2>/dev/null || true
is "graphql moved head: two GraphQL list reads, one per poll" "2 0" "$(gql)"
check "graphql moved head: the next poll says A2's checks finished" \
  grep -qx "o/svc #1 story/a checks finished on ${A2:0:7}" "${ROOT}/out.c"

if [[ ${fails} -eq 0 ]]; then echo "all watch poll-cache tests passed"; else echo "${fails} watch poll-cache test(s) failed"; exit 1; fi
