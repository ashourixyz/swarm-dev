#!/usr/bin/env bash
# board-only.sh — CI's gate in the jobs that run it: shellcheck, test-shard and plugin-validate (ci.yml),
# go-checks (go.yml), macos-tests (macos.yml), diff-run (diff-run.yml) and speed (speed.yml). It prints why, and
# writes board_only=true to $GITHUB_OUTPUT when the job's later steps may skip, else board_only=false.
# ci.yml runs the base's copy when the base has one, so a PR is never judged by a gate it changed.
# A pull request is board-only when every path it changes (git diff --no-renames, so a renamed file's
# old path too) is under board/, as merge --board has it, except a board README, which
# tests/board_readme_test.sh checks against templates/. It is fast-path too when the only other path
# is .claude-plugin/plugin.json, changed in nothing but its version (compared as parsed JSON), that
# version is MAJOR.MINOR.PATCH and greater than the base's, the base is main's latest commit and main's
# CI on that commit is green (the swarm binary's `_ci-gate gate`): the code being released has to be
# the code main tested. The binary is found as bin/lib/binary.sh finds it: SWARMDEV_BIN when set, else
# one go build of the checkout's ./cmd/swarm into the runner's temp folder, removed on exit; with
# neither, the PR runs everything. Only this last check starts the binary or go.
# While main's CI on the base still runs, the gate waits for it, a bounded time, and runs everything
# on anything but green. It reads the base's check-run and status counts once: a failed read, or a
# count that is not a whole number or is over GATE_MAX_ITEMS (so a count that grows while CI adds
# jobs stays in one page of 100), runs everything. It then reads `_ci-gate gate` (one page of check
# runs and one of statuses, as `_ci-gate head` reads them) up to GATE_TRIES times, GATE_POLL seconds
# apart, each read under `timeout GATE_READ_SECONDS`, with a KILL KILL_AFTER seconds after its TERM, and stops once
# GATE_TRIES x (GATE_POLL + GATE_READ_SECONDS) seconds have passed. An exit 2 with a verdict line
# waits for the next read. Exit 0, and then a re-read of main's tip, under the same timeout, that
# still equals the base, is the one way to the fast path. Red, any other exit (3, a read error;
# 124, the timeout; 137, the KILL; 2 with no line, as a crash gives), the cap, no timeout program,
# a failed re-read or a moved tip runs everything, naming why.
# GATE_POLL, GATE_TRIES, GATE_READ_SECONDS and GATE_MAX_ITEMS may lower their defaults (a test's);
# any value that is not a whole number from 1 to the default runs everything.
# The bound at the defaults, for the 24 job instances that run the gate (ci.yml's shellcheck, 14
# test-shard and plugin-validate, go-checks, macos-tests, speed, 4 diff-run-shard, diff-run-repeat):
# each makes at most 1 tip read, 2 count reads, 2 x 5 head reads and 1 tip re-read, 14 GITHUB_TOKEN
# reads, so 336 per release PR, of the 1,000 an hour the repo's runs share. That holds while the
# base keeps at most 100 statuses: the count read leaves 20 for those main's CI adds during the wait
# (its commits carry 52 runs and no status). Past 100 check runs, a gate read judges the base by
# GitHub's count of each state, one GraphQL read in place of the other pages and the statuses, so
# it stays at two reads (internal/merge/gate.go). Past its go build, each job
# holds its runner at most 9 reads of 62 s and 4 sleeps of 240 s, 1,518 s or under 26 min, so 24
# runners and 24 x 26 = 624 runner minutes at worst. A full run of a release PR (v0.47.1's and
# v0.47.2's) took 103 to 108 runner minutes and 22 to 24 min; main's push CI took 7 min at the
# median and 24 at most over its last 63 commits, so a wait past about 4 min costs more runner
# minutes than the full run and still ends sooner. The org's Team plan runs 60 jobs at once, so a
# wait holds 24 of them, and main's own jobs queue behind them on a busy board.
# Each gated job's timeout-minutes (speed 45, diff-run 90, the rest 360) holds the 26 min and its run.
# The paths a PR changes are those since the base: where HEAD meets main's latest fetched commit
# (origin/main, which actions/checkout fetches at fetch-depth 0) when that commit holds BASE_SHA, else
# BASE_SHA. The event's base can lag main: GitHub checks out a merge onto main's newer tip, or the
# branch has main merged in, and a diff from the older base counts main's own changes as the PR's.
# A push, an empty diff, a failed diff, a failed read or a change to the gate's own files runs everything.
# Env: GITHUB_EVENT_NAME, BASE_SHA (the event's base SHA), GITHUB_REPOSITORY, GITHUB_OUTPUT, RUNNER_TEMP
# (else TMPDIR), SWARMDEV_BIN and the four GATE_ overrides; gh reads GH_TOKEN.
set -euo pipefail

BOARD=board/
PLUGIN=.claude-plugin/plugin.json
MAIN=main
ORIGIN_MAIN="refs/remotes/origin/${MAIN}"
GATE_FILES=" scripts/board-only.sh .github/workflows/ci.yml tests/board_only_test.sh "
GATE_BUILD=board-only-swarm   # the binary a build writes, under RUNNER_TEMP (else TMPDIR), with this run's PID
POLL_DEFAULT=240              # seconds between reads of main's CI on the base
TRIES_DEFAULT=5               # reads of main's CI on the base
READ_SECONDS_DEFAULT=60       # seconds each read may take
MAX_ITEMS_DEFAULT=80          # check runs, and statuses, the base may have
HEAD_WAITING=2                # _ci-gate gate's exit while a check still runs, head's (internal/merge/head.go)
TIMED_OUT=124                 # timeout's exit when the read ran past its limit
KILL_AFTER=2                  # seconds timeout waits after its TERM before it sends KILL (exit 137)

# verdict <true|false> <why> — the answer, then stop.
verdict() {
  echo "board-only: $1 ($2)"
  echo "board_only=$1" >> "${GITHUB_OUTPUT:-/dev/null}"
  exit 0
}

# knob <name> <default> — sets <name> to its override, else to <default>. An override that is not a
# whole number from 1 to <default> runs everything: timeout 0 never times out, and no tries read nothing.
knob() {
  local v="${!1-$2}"
  if [[ ! "${v}" =~ ^[1-9][0-9]{0,8}$ ]] || (( v > $2 )); then verdict false "$1 is '${v}', not a whole number from 1 to $2"; fi
  printf -v "$1" %s "${v}"
}

# bounded <command>... — the command under timeout GATE_READ_SECONDS, reading nothing. One that
# ignores the TERM is killed KILL_AFTER seconds later, so no read outlasts its bound.
bounded() { timeout -k "${KILL_AFTER}" "${GATE_READ_SECONDS}" "$@" < /dev/null; }

[[ "${GITHUB_EVENT_NAME:-}" == pull_request ]] || verdict false "a ${GITHUB_EVENT_NAME:-local} run tests everything"
[[ "${BASE_SHA:-}" =~ ^[0-9a-f]{40}$ ]] || verdict false "no base SHA"
base="${BASE_SHA}"
if newer="$(git merge-base "${ORIGIN_MAIN}" HEAD 2>/dev/null)" && [[ "${newer}" != "${BASE_SHA}" ]] \
   && git merge-base --is-ancestor "${BASE_SHA}" "${newer}" 2>/dev/null; then
  base="${newer}"
  echo "board-only: comparing with ${base:0:7}, where HEAD meets ${MAIN}, not the event's older base ${BASE_SHA:0:7}"
fi
paths="$(git diff --name-only --no-renames "${base}...HEAD")" || verdict false "git diff against ${base:0:7} failed"
[[ -n "${paths}" ]] || verdict false "the diff is empty"
release=""
while IFS= read -r p; do
  [[ "${GATE_FILES}" != *" ${p} "* ]] || verdict false "${p} is the gate's own"
  case "${p}" in
    "${BOARD}"README.md|"${BOARD}"*/README.md) verdict false "${p} is a board README, which a test checks" ;;
    "${BOARD}"*) ;;
    "${PLUGIN}") release=1 ;;
    *) verdict false "${p} is outside ${BOARD}" ;;
  esac
done <<< "${paths}"
[[ -n "${release}" ]] || verdict true "every path is under ${BOARD}"

old="$(git show "${base}:${PLUGIN}")" || verdict false "cannot read ${PLUGIN} on the base"
new="$(git show "HEAD:${PLUGIN}")" || verdict false "cannot read ${PLUGIN} on the PR"
why="$(OLD="${old}" NEW="${new}" python3 -c 'import json, os, re
o, n = (json.loads(os.environ[k]) for k in ("OLD", "NEW"))
v, w = n.pop("version", None), o.pop("version", None)
semver = lambda x: tuple(map(int, x.split("."))) if isinstance(x, str) and re.fullmatch(r"\d+\.\d+\.\d+", x) else None
if semver(v) is None:
    print("its version %r is not MAJOR.MINOR.PATCH" % (v,))
elif semver(w) is None or semver(v) <= semver(w):
    print("its version %s is not greater than the base'"'"'s %r" % (v, w))
elif json.dumps(o, sort_keys=True) != json.dumps(n, sort_keys=True):
    print("it changes more than its version")' 2>/dev/null)" || why="it is not a JSON object"
[[ -z "${why}" ]] || verdict false "${PLUGIN}: ${why}"
knob GATE_POLL "${POLL_DEFAULT}"
knob GATE_TRIES "${TRIES_DEFAULT}"
knob GATE_READ_SECONDS "${READ_SECONDS_DEFAULT}"
knob GATE_MAX_ITEMS "${MAX_ITEMS_DEFAULT}"
command -v timeout > /dev/null 2>&1 || verdict false "no timeout program on PATH to bound each read of ${MAIN}'s CI with"
tip="$(bounded gh api "repos/${GITHUB_REPOSITORY:-}/commits/${MAIN}" --jq .sha)" || verdict false "gh cannot read ${MAIN}'s latest commit"
[[ "${tip}" == "${base}" ]] || verdict false "the base ${base:0:7} is not ${MAIN}'s latest commit ${tip:0:7}"
if [[ -n "${SWARMDEV_BIN+set}" ]]; then
  bin="${SWARMDEV_BIN}"
  [[ -f "${bin}" && -x "${bin}" ]] || verdict false "SWARMDEV_BIN names '${bin}', which is not an executable file, so ${MAIN}'s CI cannot be read"
  [[ "${bin}" == */* ]] || bin="./${bin}"
else
  command -v go > /dev/null 2>&1 || verdict false "no swarm binary to read ${MAIN}'s CI with: SWARMDEV_BIN is unset and go is not on PATH"
  root="$(git rev-parse --show-toplevel)" || verdict false "cannot find the checkout to build the swarm binary in"
  bin="${RUNNER_TEMP:-${TMPDIR:-/tmp}}/${GATE_BUILD}.$$"
  trap 'rm -f "${bin}"' EXIT
  (cd "${root}" && go build -o "${bin}" ./cmd/swarm) >&2 \
    || verdict false "go build ./cmd/swarm failed in ${root}, so there is no swarm binary to read ${MAIN}'s CI with"
fi
for kind in check-runs status; do
  n="$(bounded gh api "repos/${GITHUB_REPOSITORY:-}/commits/${base}/${kind}?per_page=1" --jq .total_count)" \
    || verdict false "gh cannot count the ${kind} items on ${base:0:7}"
  [[ "${n}" =~ ^(0|[1-9][0-9]{0,8})$ ]] || verdict false "the ${kind} count on ${base:0:7}, '${n}', is not a whole number"
  (( n <= GATE_MAX_ITEMS )) || verdict false "${base:0:7} has ${n} ${kind} items, over GATE_MAX_ITEMS (${GATE_MAX_ITEMS})"
done
# Every arm but exit 0's, and every test after the case, ends in a verdict false or reads again, so
# the break is the one way out of the loop.
why="" tries=0 start="${SECONDS}" budget=$(( GATE_TRIES * (GATE_POLL + GATE_READ_SECONDS) ))
while :; do
  (( SECONDS - start < budget )) || verdict false "${MAIN}'s CI on ${base:0:7} still runs after the ${budget} s cap on the wait: ${why}"
  tries=$((tries + 1)) code=0
  why="$(bounded "${bin}" _ci-gate gate "${GITHUB_REPOSITORY:-}" "${base}")" || code=$?
  case "${code}" in
    0) break ;;
    "${HEAD_WAITING}") [[ -n "${why}" ]] || verdict false "_ci-gate gate exited ${code} with no verdict line, as a crash does" ;;
    1) verdict false "${MAIN}'s CI on ${base:0:7} is red: ${why}" ;;
    "${TIMED_OUT}") verdict false "_ci-gate gate took over ${GATE_READ_SECONDS} s to read ${MAIN}'s CI on ${base:0:7} (exit ${code}, the timeout)" ;;
    *) verdict false "_ci-gate gate exited ${code} reading ${MAIN}'s CI on ${base:0:7}: ${why}" ;;
  esac
  (( tries < GATE_TRIES )) || verdict false "${MAIN}'s CI on ${base:0:7} still runs after ${tries} reads ${GATE_POLL} s apart, the cap: ${why}"
  echo "board-only: ${MAIN}'s CI on ${base:0:7} still runs (${why}); read ${tries} of ${GATE_TRIES}, the next in ${GATE_POLL} s"
  sleep "${GATE_POLL}" || verdict false "sleep ${GATE_POLL} failed"
done
tip="$(bounded gh api "repos/${GITHUB_REPOSITORY:-}/commits/${MAIN}" --jq .sha)" \
  || verdict false "gh cannot read ${MAIN}'s latest commit again once its CI on ${base:0:7} was green"
[[ "${tip}" == "${base}" ]] || verdict false "${MAIN} moved from ${base:0:7} to ${tip:0:7} while its CI ran"
verdict true "a version-only release on ${MAIN}'s latest, green commit"
