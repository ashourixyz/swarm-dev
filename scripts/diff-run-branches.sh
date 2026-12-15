#!/usr/bin/env bash
# diff-run-branches.sh — the head branches whose allow-list entries the diff-run workflow's
# `tests/diff_run.sh --base` applies, one a line, each passed to it as --branch.
# A pull_request run has the PR's own head branch (HEAD_REF). For a story/<slug> branch it also has
# the branch of each parent up its depends_on and stacked_on chain whose changes the head holds, so a PR stacked
# on an unmerged parent passes on the parent's allowed differences: see stacked_parents.
# A merge_group run has one per PR in the group, since the group's head holds them all: the entries
# of BASE_REF's merge queue, by position, up to and including the one whose head commit is HEAD_SHA,
# each by its PR's head branch (GraphQL's mergeQueue). The read gets QUEUE_TRIES tries,
# QUEUE_WAIT seconds apart, as one gh call can fail on a network hiccup; a queue that cannot be read
# after them, or that has no merge queue, is an error, never an empty list. A merge group whose entry
# the whole queue does not hold has left it (merged, or dropped), so a rerun could never find it: it
# names no branch, with one line on stderr saying so. A push names no branch either.
# Either way, a story/<slug> branch whose allow entry this checkout has is left out, with one line on
# stderr naming the entry and why, when its story's PR has already merged into BASE_SHA: the base's
# output then has the entry's hunks already, and applying them again fails. The queue read can still
# list such a PR, as it did for a group whose base had merged three PRs ahead of it. Either of these
# says the PR has merged:
# - the base holds the entry at the same path with the same bytes;
# - the story has left the board: the base has no board/stories/<slug>.md, though its history once had
#   one. A story the board never held, such as a fix-main build's git-ignored one, has not left it.
# Env: GITHUB_EVENT_NAME, BASE_SHA, HEAD_REF (pull_request), BASE_REF and HEAD_SHA (merge_group),
# GITHUB_REPOSITORY; gh reads GH_TOKEN.
# Exit 0 with the branches printed; 1, with why on stderr, otherwise.
set -euo pipefail

fail() { echo "diff-run-branches: $*" >&2; exit 1; }
# The checkout whose scripts/allow/ tests/diff_run.sh reads: this script's own.
# This repo's board keeps its stories here (board_dir in .claude/swarm/config).
STORIES=board/stories
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd -P)"
QUEUE_TRIES=3                                     # tries at the merge queue read
QUEUE_WAIT="${DIFF_RUN_BRANCHES_QUEUE_WAIT:-5}"   # seconds between them; a test sets 0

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
    try=1
    until json="$(gh api graphql -f query="${query}" -f o="${GITHUB_REPOSITORY%%/*}" -f r="${GITHUB_REPOSITORY#*/}" -f b="${base}")"; do
      (( try < QUEUE_TRIES )) || fail "gh cannot read ${GITHUB_REPOSITORY}'s merge queue on ${base} (${QUEUE_TRIES} tries)"
      echo "diff-run-branches: gh cannot read the merge queue (try ${try} of ${QUEUE_TRIES}); trying again in ${QUEUE_WAIT}s" >&2
      sleep "${QUEUE_WAIT}"; try=$((try + 1))
    done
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
if len(mine) > 1:
    sys.exit("diff-run-branches: %d entries in %s'"'"'s merge queue have head commit %s" % (len(mine), base, head))
if not mine:
    if q["entries"]["pageInfo"]["hasNextPage"]:
        sys.exit("diff-run-branches: no entry in %s'"'"'s merge queue has head commit %s, and the queue has more entries than one read gives" % (base, head))
    sys.stderr.write("diff-run-branches: no entry in %s'"'"'s merge queue has head commit %s: the group has left the queue, so no branch is named\n" % (base, head))
    sys.exit(0)
for n in nodes:
    if n["position"] <= mine[0]["position"]:
        print(n["pullRequest"]["headRefName"])
' "${HEAD_SHA}" "${base}")" || exit 1 ;;
  # A push to main has no PR, and so no branch: the run applies no entry. It reads no base, so it ends here.
  push) exit 0 ;;
  *) fail "a ${GITHUB_EVENT_NAME:-local} run has no PR, so no head branch" ;;
esac

[[ "${BASE_SHA:-}" =~ ^[0-9a-f]{40}$ ]] || fail "a run needs BASE_SHA, the base commit, to leave out the entries it already holds"
base_entries="$(git -C "${ROOT}" ls-tree -r --name-only "${BASE_SHA}" -- scripts/allow/)" \
  || fail "git cannot list scripts/allow/ on the base ${BASE_SHA}"
base_stories="$(git -C "${ROOT}" ls-tree --name-only "${BASE_SHA}" -- "${STORIES}/")" \
  || fail "git cannot list ${STORIES}/ on the base ${BASE_SHA}"

# entry_of <slug> — this checkout's allow entry of story <slug>, scripts/allow/stage-<n>/<slug>.md, or
# nothing when it has none.
entry_of() {
  local f rel
  for f in "${ROOT}"/scripts/allow/stage-*/"$1.md"; do
    rel="${f#"${ROOT}"/}"
    [[ -f "${f}" && "${rel}" =~ ^scripts/allow/stage-[1-9][0-9]*/[^/]+$ ]] && { printf '%s\n' "${rel}"; return 0; }
  done
  return 0
}

# merged_why <slug> <entry> — why story <slug>'s PR has merged into the base, or nothing when it has not.
merged_why() {
  local rc=0 gone
  if grep -qxF -- "$2" <<< "${base_entries}"; then
    # Exit 0: the same bytes; 1: they differ; anything else: an error.
    git -C "${ROOT}" diff --quiet "${BASE_SHA}" -- "$2" || rc=$?
    case "${rc}" in
      0) echo "the base ${BASE_SHA} already holds it with the same bytes"; return 0 ;;
      1) ;;
      *) fail "git cannot compare $2 on the base ${BASE_SHA} with this checkout's" ;;
    esac
  fi
  grep -qxF -- "${STORIES}/$1.md" <<< "${base_stories}" && return 0
  # The commit that last touched the story file: with the file gone, the one that removed it.
  gone="$(git -C "${ROOT}" log -1 --format=%H "${BASE_SHA}" -- "${STORIES}/$1.md")" \
    || fail "git cannot read the history of ${STORIES}/$1.md on the base ${BASE_SHA}"
  [[ -z "${gone}" ]] || echo "story $1 has left the board: the base ${BASE_SHA} has no ${STORIES}/$1.md, which ${gone} removed"
}

# parents_of <slug> — the slugs story <slug>'s depends_on and stacked_on name, one a line: stack_on_clash
# stacks a story through stacked_on with no depends_on line. It reads the base's
# board/stories/<slug>.md, or this checkout's when the base has none (a story PR deletes its own file).
parents_of() {
  local text="" line p
  if grep -qxF -- "${STORIES}/$1.md" <<< "${base_stories}"; then
    text="$(git -C "${ROOT}" show "${BASE_SHA}:${STORIES}/$1.md")" \
      || fail "git cannot read ${STORIES}/$1.md on the base ${BASE_SHA}"
  elif [[ -f "${ROOT}/${STORIES}/$1.md" ]]; then
    text="$(cat "${ROOT}/${STORIES}/$1.md")"
  fi
  # The depends_on and stacked_on lines of the front matter, the lines between the first two "---",
  # each without its comment.
  line="$(awk 'NR == 1 && $0 != "---" { exit } NR > 1 && $0 == "---" { exit } NR > 1 && /^(depends_on|stacked_on):/ { sub(/^[a-z_]+:/, ""); sub(/#.*/, ""); print }' <<< "${text}")"
  line="${line//[][,\"\']/ }"
  for p in ${line}; do
    [[ "${p}" =~ ^[a-z0-9][a-z0-9-]*$ && "${p}" != "$1" ]] && printf '%s\n' "${p}"
  done
  return 0
}

# with_child <child> <slugs> — each line of <slugs>, then a space and <child>.
with_child() {
  local l
  while IFS= read -r l; do [[ -z "${l}" ]] || printf '%s %s\n' "${l}" "$1"; done <<< "$2"
}

# stacked_parents <slug> — the branch of each parent of story <slug> whose changes the head holds, one
# a line. A parent is a story its depends_on or stacked_on names, or one a parent's names, and so on up
# the chain, each read once: a child stacked on p, itself stacked on g, holds g's changes too. A parent
# is printed when this checkout has its allow entry and HEAD contains its branch's head on origin. A
# parent's PR that has merged is left out by the loop below, as any story's is. Each parent gets one
# line on stderr saying what was done with it.
stacked_parents() {
  local todo seen=" $1 " p child tip rc deps
  # The parents still to read, a line each: the parent's slug, then the story that depends on it.
  todo="$(parents_of "$1")" || exit 1
  todo="$(with_child "$1" "${todo}")"
  while [[ -n "${todo}" ]]; do
    p="${todo%%$'\n'*}"
    if [[ "${todo}" == *$'\n'* ]]; then todo="${todo#*$'\n'}"; else todo=""; fi
    child="${p#* }" p="${p%% *}"
    [[ -n "${p}" && "${seen}" != *" ${p} "* ]] || continue
    seen+="${p} "
    deps="$(parents_of "${p}")" || exit 1
    [[ -z "${deps}" ]] || todo+=$'\n'"$(with_child "${p}" "${deps}")"
    if [[ -z "$(entry_of "${p}")" ]]; then
      echo "diff-run-branches: leaves out parent story/${p}: this checkout has no allow entry for it" >&2; continue
    fi
    if ! tip="$(git -C "${ROOT}" rev-parse --verify -q "refs/remotes/origin/story/${p}^{commit}")"; then
      echo "diff-run-branches: leaves out parent story/${p}: origin has no such branch" >&2; continue
    fi
    rc=0; git -C "${ROOT}" merge-base --is-ancestor "${tip}" HEAD || rc=$?
    case "${rc}" in
      0) echo "diff-run-branches: adds parent story/${p}: story ${child} depends on it, and HEAD holds its head ${tip}" >&2
         printf 'story/%s\n' "${p}" ;;
      1) echo "diff-run-branches: leaves out parent story/${p}: HEAD does not hold its head ${tip}" >&2 ;;
      *) fail "git cannot tell whether HEAD holds story/${p}'s head ${tip}" ;;
    esac
  done
}

# A stacked PR's head holds its unmerged parents' changes as well as its own, so their entries apply.
if [[ "${GITHUB_EVENT_NAME}" == pull_request && "${HEAD_REF}" =~ ^story/([a-z0-9][a-z0-9-]*)$ ]]; then
  parents="$(stacked_parents "${BASH_REMATCH[1]}")" || exit 1
  [[ -z "${parents}" ]] || branches+=$'\n'"${parents}"
fi

while IFS= read -r b; do
  [[ -n "${b}" ]] || continue
  why="" entry=""
  if [[ "${b}" =~ ^story/([a-z0-9][a-z0-9-]*)$ ]]; then
    slug="${BASH_REMATCH[1]}"
    entry="$(entry_of "${slug}")"
    # With no entry there is nothing to skip: tests/diff_run.sh names the story as having none.
    if [[ -n "${entry}" ]]; then why="$(merged_why "${slug}" "${entry}")" || exit 1; fi
  fi
  if [[ -n "${why}" ]]; then
    echo "diff-run-branches: skips ${entry} (${b}): ${why}, so its PR has merged" >&2
  else
    printf '%s\n' "${b}"
  fi
done <<< "${branches}"
