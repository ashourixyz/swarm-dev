# shellcheck shell=bash
# diff_fixtures_watch.sh — tests/speed_run.sh's fixtures for watch (the binary's watch entry,
# cmd/swarm/watch.go; bash's watch_prs before it): the lines it returns on, its red scan under
# escalate_ladder, its GraphQL list and the REST fallback, a list that fails, its two dies, and TERM,
# HUP and INT during its nap. Each runs
# `swarm.sh watch` on wf_project's board, with its gh stub and a sleep stub first on PATH, and
# SWARM_SLEEP_SCALE set so a nap between polls lasts a fraction of a second (the signal fixtures' 1.2 s).
# A fixture that needs a second poll gives the stub one row file per list read. Both trees must print the
# same lines, exit the same, write the same files (watch-seen, events.tsv, red-heads.tsv) and make the
# same gh calls. The waiting-agents lines are tests/diff_fixtures_watch_waiting.sh's:
# HERDR_ENV is unset here, so no poll reads herdr.
# speed_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says
# what a fixture sets.
# shellcheck disable=SC2034 # speed_run.sh reads the FX_ settings

# WF_H: the PR head every fixture lists, 40 hex digits as GitHub's are.
WF_H=1234567890abcdef1234567890abcdef12345678

# wf_project — the project at ${ROOT}/proj: epic fin (active) with story y (status review, kind code)
# built in repo svc (${ROOT}/repos/svc, origin o/svc); the project itself is no repo. Its stubs:
# ${ROOT}/gh-watch (gh) and ${ROOT}/stub-bin/sleep, which writes ${ROOT}/napping when it starts the nap
# of a 60 s poll scaled by 0.02 (1.200 s), then runs the real sleep. FX_CMD is `watch` with no argument.
#
# gh-watch answers from row files, one line per open PR: `<n> <head> <branch> <mergeable> <check runs>
# <of them running> <conclusion>`. The k-th read of a list, GraphQL's (gql) or REST's (rest), answers
# from ${ROOT}/<list>.<k>, else ${ROOT}/<list>; a missing gql file fails the GraphQL read, and a file
# that says `fail` fails the read with gh's 502. Every PR is last updated in 2099, so its age is 0
# whatever the clock, and GraphQL's budget is 4000 of 5000 until 2099, so no pause stretches. A PR's
# mergeable state and check runs, read by REST, come from the row the last list read gave. A head's
# commit (the red scan's read) is dated 2026-01-01, its check runs carry the row's conclusion, finished
# 45 minutes before the read (so ci_gate age's whole minutes are fixed), and it has no status and no
# workflow. Any other call fails, naming itself on stderr. A GraphQL read with no -q filter (the Go
# watch's, which decodes the reply itself) gets the whole reply.
wf_project() {
  local p="${ROOT}/proj"
  mkdir -p "${p}/.claude/swarm" "${p}/.swarm/state" "${p}/docs/epics" "${p}/docs/stories" "${ROOT}/repos" "${ROOT}/stub-bin"
  echo "repos_dir = ${ROOT}/repos" > "${p}/.claude/swarm/config"
  git init -q "${ROOT}/repos/svc"
  git -C "${ROOT}/repos/svc" remote add origin https://github.com/o/svc
  printf -- '---\nstatus: active\n---\n' > "${p}/docs/epics/fin.md"
  printf -- '---\nstatus: review\nkind: code\nepic: fin\nrepo: svc\n---\n' > "${p}/docs/stories/y.md"
  touch "${p}/.swarm/state/watch-seen"
  printf '#!/bin/sh\nF="%s"\n' "${ROOT}" > "${ROOT}/gh-watch"
  cat >> "${ROOT}/gh-watch" <<'STUB'
q=""; p=""; for a in "$@"; do case "$p" in -q|--jq) q="$a" ;; esac; p="$a"; done
# rows <list> — the row file for this read of <list>, its count kept in $F/n.<list>; the file read last
# is $F/last, for the per-PR reads.
rows() {
  k=$(( $(cat "$F/n.$1" 2>/dev/null || echo 0) + 1 )); echo "$k" > "$F/n.$1"
  r="$F/$1.$k"; [ -e "$r" ] || r="$F/$1"
  [ -e "$r" ] || { echo "stub gh: GraphQL is off" >&2; exit 1; }
  [ "$(cat "$r")" != fail ] || { echo "gh: HTTP 502" >&2; exit 1; }
  cp "$r" "$F/last"; R="$r"
}
case "$1 $2" in
  "repo view") echo "${3#https://github.com/}"; exit 0 ;;
  "api graphql")
    rows gql
    jq -Rn '[inputs | split(" ")] | {data: {rateLimit: {remaining: 4000, limit: 5000, resetAt: "2099-01-01T00:00:00Z"},
      repository: {pullRequests: {totalCount: length, nodes: [.[] | {number: (.[0] | tonumber), headRefOid: .[1],
        headRefName: .[2], updatedAt: "2099-01-01T00:00:00Z", mergeable: .[3], commits: {nodes: [{commit: {oid: .[1],
        statusCheckRollup: {contexts: {totalCount: (.[4] | tonumber), nodes: [range(.[4] | tonumber) as $i
          | {__typename: "CheckRun", status: (if $i < (.[5] | tonumber) then "IN_PROGRESS" else "COMPLETED" end)}]}}}}]}}]}}}}' < "$R" \
      | jq -r "${q:-.}"; exit ;;
esac
case "$2 $3" in
  "--paginate repos/o/svc/pulls?"*)
    rows rest
    jq -Rn '[inputs | split(" ") | {number: (.[0] | tonumber), head: {ref: .[2], sha: .[1]}, updated_at: "2099-01-01T00:00:00Z"}]' < "$R" | jq -r "$q"; exit ;;
  "--paginate repos/o/svc/commits/"*/check-runs*)
    sha="${3#repos/o/svc/commits/}"; sha="${sha%%/*}"; t=$(($(date +%s) - 2700)); f=+%Y-%m-%dT%H:%M:%SZ
    at="$(date -u -d "@${t}" "${f}" 2>/dev/null || date -u -r "${t}" "${f}")"
    awk -v h="$sha" -v at="$at" '$2 == h { printf "{\"total_count\":1,\"check_runs\":[{\"id\":1,\"name\":\"test\",\"status\":\"completed\",\"conclusion\":\"%s\",\"html_url\":\"https://github.com/o/svc/runs/1\",\"completed_at\":\"%s\"}]}\n", $7, at }' "$F/last"; exit ;;
  "--paginate repos/o/svc/commits/"*/status*) echo '{"total_count":0,"statuses":[]}'; exit ;;
esac
case "$2" in
  repos/o/svc/pulls/*) awk -v n="${2##*/}" '$1 == n { print $4 }' "$F/last" ;;
  repos/o/svc/commits/*/check-runs*) sha="${2#repos/o/svc/commits/}"; awk -v h="${sha%%/*}" '$2 == h { print $5, $6 }' "$F/last" ;;
  repos/o/svc/commits/*) echo 2026-01-01T00:00:00Z ;;
  *) echo "stub gh: unexpected $*" >&2; exit 1 ;;
esac
STUB
  # shellcheck disable=SC2016 # the stub's own $1 and $@
  printf '#!/bin/sh\n[ "$1" != 1.200 ] || : > "%s/napping"\nexec /bin/sleep "$@"\n' "${ROOT}" > "${ROOT}/stub-bin/sleep"
  chmod +x "${ROOT}/gh-watch" "${ROOT}/stub-bin/sleep"
  FX_CWD="${p}"; FX_GH="${ROOT}/gh-watch"
  # A scaled poll under 2 s leaves the poll cache off, so no kept read's time stamp differs.
  FX_ENV=("PATH=${ROOT}/stub-bin:${PATH}" SWARM_SLEEP_SCALE=0.002)
  FX_CMD=(bash "${TREE}/bin/swarm.sh" watch)
}

# wf_rows <file> <row>... — write <row>s, one a line, to ${ROOT}/<file>; with no row, an empty list.
wf_rows() { local f="${ROOT}/$1"; shift; : > "${f}"; [[ $# -eq 0 ]] || printf '%s\n' "$@" > "${f}"; }

# wf_calls <call>... — FX_CALLS, each a call's start as the calls stream logs it. Each backslash is
# doubled because speed_run.sh hands each FX_CALLS value to awk -v.
wf_calls() { FX_CALLS=("$@"); }
WF_GQL='gh api graphql'
WF_REST='gh api --paginate repos/o/svc/pulls\\?state=open\\&per_page=100\\&sort=updated\\&direction=desc'

# The bare watch, on the GraphQL list: PR #2's checks finished on its head, so `o/svc #2 story/y checks
# finished on 1234567`, watch-seen's done line, and exit 0, with no REST read.
fx_watch_finished() {
  wf_project
  wf_rows gql "2 ${WF_H} story/y MERGEABLE 1 0 success"
  wf_calls "${WF_GQL}"
}
