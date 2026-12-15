#!/usr/bin/env bash
# tag-run-pr.sh — a PR's tag run: the fixtures it added or edited, run against the stage's from tag.
#
#   bash scripts/tag-run-pr.sh <base-tree> <workspace>
#
# <base-tree> is a checkout of the PR's base, and <workspace> the PR's checkout, a git repo that
# holds the tag. Each of scripts/stage-from.txt, scripts/stage-from.sh and scripts/tag-run.sh is the
# base's copy when the base has one, else the workspace's, so a PR is never judged by a tag or a
# pick it changed; a line says which copy each is. stage-from.sh reads the stage and the from tag from
# that stage-from.txt, the tag is checked out by its exact refs/tags/<tag> name, and then
#   bash <tag-run.sh> --stage <n> <tag-tree> <workspace> <base-tree>
# runs, whose diff_run.sh call passes --moved.
#
# Exit 2, naming what failed, on a base-tree that is no directory, a stage-from.txt line that is not
# `<n> v<x>.<y>.<z>` and a tag the workspace cannot check out; else tag-run.sh's exit.
set -euo pipefail

die() { echo "tag-run-pr: $*" >&2; exit 2; }

[[ $# -eq 2 ]] || die "usage: tag-run-pr.sh <base-tree> <workspace>"
BASE="$1" WS="$2"
[[ -d "${BASE}" ]] || die "no base tree ${BASE}: the base step checks the PR's base out there"
[[ -d "${WS}" ]] || die "no workspace ${WS}"

# copy <path> — the base's <path> when it has one, else the workspace's; says which.
copy() {
  if [[ -f "${BASE}/$1" ]]; then
    echo "tag-run-pr: the base's $1" >&2; echo "${BASE}/$1"
  else
    echo "tag-run-pr: the head's $1, as the base has none" >&2; echo "${WS}/$1"
  fi
}
txt="$(copy scripts/stage-from.txt)"
from_sh="$(copy scripts/stage-from.sh)"
tag_run="$(copy scripts/tag-run.sh)"

pair="$(bash "${from_sh}" --file "${txt}")" || die "no stage and from tag in ${txt}"
read -r stage from <<< "${pair}"
TMP="$(mktemp -d)"
trap 'rm -rf "${TMP}"; git -C "${WS}" worktree prune' EXIT
git -C "${WS}" worktree add --quiet --detach "${TMP}/tag" "refs/tags/${from}" \
  || die "the workspace ${WS} cannot check out the tag ${from} (refs/tags/${from}) that ${txt} names"
echo "tag-run-pr: stage ${stage} from ${from}, read from ${txt}, at $(git -C "${TMP}/tag" log -1 --format=%h)" >&2
bash "${tag_run}" --stage "${stage}" "${TMP}/tag" "${WS}" "${BASE}"
