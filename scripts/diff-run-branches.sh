#!/usr/bin/env bash
# diff-run-branches.sh — the head branches whose allow-list entries the diff-run workflow's
# `tests/diff_run.sh --base` applies, one a line, each passed to it as --branch.
# A pull_request run has one: the PR's own head branch (HEAD_REF).
# A merge_group run has one per PR in the group, since the group's head holds them all: the entries
# of BASE_REF's merge queue, by position, up to and including the one whose head commit is HEAD_SHA,
# each by its PR's head branch (GraphQL's mergeQueue). A merge group whose entry is not in the queue,
# or a queue that cannot be read, is an error, never an empty list.
# Either way, a story/<slug> branch is left out, with a line on stderr, when BASE_SHA's tree already
# holds that story's allow entry at the path this checkout has it, with the same bytes: the story's
# PR has merged into the base, so the base's output already has its hunks, and applying them again
# fails. The queue read can still list a PR the base holds, as it did for a group whose base had
# merged three PRs ahead of it.
# Env: GITHUB_EVENT_NAME, BASE_SHA, HEAD_REF (pull_request), BASE_REF and HEAD_SHA (merge_group),
# GITHUB_REPOSITORY; gh reads GH_TOKEN.
# Exit 0 with the branches printed; 1, with why on stderr, otherwise.
set -euo pipefail

fail() { echo "diff-run-branches: $*" >&2; exit 1; }
# The checkout whose scripts/allow/ tests/diff_run.sh reads: this script's own.
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd -P)"

case "${GITHUB_EVENT_NAME:-}" in
  pull_request)
    [[ -n "${HEAD_REF:-}" ]] || fail "a pull_request run needs HEAD_REF, the PR's head branch"
    branches="${HEAD_REF}" ;;
  merge_group)
    [[ "${HEAD_SHA:-}" =~ ^[0-9a-f]{40}$ ]] || fail "a merge_group run needs HEAD_SHA, the group's head commit"
    [[ "${GITHUB_REPOSITORY:-}" == */* ]] || fail "a merge_group run needs GITHUB_REPOSITORY as <owner>/<repo>"
    base="${BASE_REF#refs/heads/}"
    [[ -n "${base}" ]] || fail "a merge_group run needs BASE_REF, the queue's branch"
    # shellcheck disable=SC2016 # GraphQL's variables
    query='query($o: String!, $r: String!, $b: String!) { repository(owner: $o, name: $r) {
      mergeQueue(branch: $b) { entries(first: 100) { pageInfo { hasNextPage }
        nodes { position headCommit { oid } pullRequest { number headRefName } } } } } }'
    json="$(gh api graphql -f query="${query}" -f o="${GITHUB_REPOSITORY%%/*}" -f r="${GITHUB_REPOSITORY#*/}" -f b="${base}")" \
      || fail "gh cannot read ${GITHUB_REPOSITORY}'s merge queue on ${base}"
    branches="$(JSON="${json}" python3 -c '
import json, os, sys
head, base = sys.argv[1], sys.argv[2]
try:
    q = json.loads(os.environ["JSON"])["data"]["repository"]["mergeQueue"]
except (ValueError, KeyError, TypeError):
    sys.exit("diff-run-branches: the merge queue read is no GraphQL answer")
if q is None:
    sys.exit("diff-run-branches: %s has no merge queue" % base)
nodes = sorted(q["entries"]["nodes"], key=lambda n: n["position"])
mine = [n for n in nodes if (n.get("headCommit") or {}).get("oid") == head]
if len(mine) != 1:
    more = ", and the queue has more entries than one read gives" if q["entries"]["pageInfo"]["hasNextPage"] else ""
    sys.exit("diff-run-branches: no entry in %s'"'"'s merge queue has head commit %s%s" % (base, head, more))
for n in nodes:
    if n["position"] <= mine[0]["position"]:
        print(n["pullRequest"]["headRefName"])
' "${HEAD_SHA}" "${base}")" || exit 1 ;;
  *) fail "a ${GITHUB_EVENT_NAME:-local} run has no PR, so no head branch" ;;
esac

[[ "${BASE_SHA:-}" =~ ^[0-9a-f]{40}$ ]] || fail "a run needs BASE_SHA, the base commit, to leave out the entries it already holds"
base_entries="$(git -C "${ROOT}" ls-tree -r --name-only "${BASE_SHA}" -- scripts/allow/)" \
  || fail "git cannot list scripts/allow/ on the base ${BASE_SHA}"
while IFS= read -r b; do
  [[ -n "${b}" ]] || continue
  held=""
  if [[ "${b}" =~ ^story/([a-z0-9][a-z0-9-]*)$ ]]; then
    slug="${BASH_REMATCH[1]}"
    while IFS= read -r p; do
      rest="${p#scripts/allow/stage-}"
      [[ "${rest}" =~ ^[1-9][0-9]*/([^/]+)\.md$ && "${BASH_REMATCH[1]}" == "${slug}" ]] || continue
      # Exit 0: the same bytes; 1: they differ or this checkout lacks the file; anything else: an error.
      rc=0; git -C "${ROOT}" diff --quiet "${BASE_SHA}" -- "${p}" || rc=$?
      case "${rc}" in
        0) held="${p}" ;;
        1) ;;
        *) fail "git cannot compare ${p} on the base ${BASE_SHA} with this checkout's" ;;
      esac
    done <<< "${base_entries}"
  fi
  if [[ -n "${held}" ]]; then
    echo "diff-run-branches: ${b} left out: the base ${BASE_SHA} already holds its entry ${held} as this checkout has it, so its PR has merged" >&2
  else
    printf '%s\n' "${b}"
  fi
done <<< "${branches}"
