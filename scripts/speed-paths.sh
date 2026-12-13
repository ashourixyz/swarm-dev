#!/usr/bin/env bash
# speed-paths.sh — the speed job's second gate (speed.yml), run after scripts/board-only.sh. It prints
# `code` when the pull request changes a path the speed run times or reads, so the job times it, and
# `none` when it changes none of them, so the job skips its timing and passes. The reason goes to stderr.
# The timed paths: bin/, cmd/, internal/, hooks/, go.mod and go.sum (the code a listed command runs),
# tests/speed_run.sh, tests/speed_list.txt and each tests/diff_fixtures_*.sh file (the run and what it
# times), and the gate's own files, this script and speed.yml.
# The paths a PR changes are found as scripts/board-only.sh finds them: git diff --no-renames since
# where HEAD meets main's latest fetched commit (origin/main) when that commit holds BASE_SHA, else
# since BASE_SHA, with non-ASCII names unquoted. Anything but a pull_request run, no base SHA, a failed
# diff, an empty diff or a name git still quotes prints `code`, so the job runs in full. It always exits 0.
# Env: GITHUB_EVENT_NAME and BASE_SHA (the event's base SHA).
set -euo pipefail

MAIN=main
ORIGIN_MAIN="refs/remotes/origin/${MAIN}"
TIMED_DIRS="bin/ cmd/ internal/ hooks/"
TIMED_FILES=" go.mod go.sum tests/speed_run.sh tests/speed_list.txt scripts/speed-paths.sh .github/workflows/speed.yml "
FIXTURES="tests/diff_fixtures_*.sh"

# verdict <code|none> <why> — the answer, then stop.
verdict() {
  echo "speed-paths: $1 ($2)" >&2
  echo "$1"
  exit 0
}

[[ "${GITHUB_EVENT_NAME:-}" == pull_request ]] || verdict code "a ${GITHUB_EVENT_NAME:-local} run times everything"
[[ "${BASE_SHA:-}" =~ ^[0-9a-f]{40}$ ]] || verdict code "no base SHA"
base="${BASE_SHA}"
if newer="$(git merge-base "${ORIGIN_MAIN}" HEAD 2>/dev/null)" && [[ "${newer}" != "${BASE_SHA}" ]] \
   && git merge-base --is-ancestor "${BASE_SHA}" "${newer}" 2>/dev/null; then
  base="${newer}"
fi
paths="$(git -c core.quotePath=false diff --name-only --no-renames "${base}...HEAD")" || verdict code "git diff against ${base:0:7} failed"
[[ -n "${paths}" ]] || verdict code "the diff is empty"
while IFS= read -r p; do
  # git still quotes a name with a tab, newline, quote or backslash in it; such a path cannot be matched, so it is timed.
  [[ "${p}" != \"* ]] || verdict code "${p} is a quoted name"
  [[ "${TIMED_FILES}" != *" ${p} "* ]] || verdict code "${p} is timed"
  for d in ${TIMED_DIRS}; do
    [[ "${p}" != "${d}"* ]] || verdict code "${p} is under ${d}"
  done
  # shellcheck disable=SC2053 # FIXTURES is a glob, matched as one
  [[ "${p}" != ${FIXTURES} ]] || verdict code "${p} is a speed fixture"
done <<< "${paths}"
verdict none "no changed path is one the speed run times"
